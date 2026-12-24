package hqworkspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/coldstore"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// CompactionPolicy bounds hot history inside workspace/records.json while
// preserving active work and archiving cold audit records into monthly shards
// under workspace/archives/.
type CompactionPolicy struct {
	HotChangesMax               int
	HotChangesMin               int
	HotChangesMaxAgeSec         int64
	HotReconciliationsMax       int
	HotReconciliationsMaxAgeSec int64
	MinProtectedAgeSec          int64
}

// DefaultCompactionPolicy keeps 7 days (bounded by count caps) in records.json
// and protects all records touched in the last 24 hours plus every active item.
func DefaultCompactionPolicy() CompactionPolicy {
	return CompactionPolicy{
		HotChangesMax:               2000,
		HotChangesMin:               500,
		HotChangesMaxAgeSec:         7 * 86400,
		HotReconciliationsMax:       1000,
		HotReconciliationsMaxAgeSec: 7 * 86400,
		MinProtectedAgeSec:          24 * 3600,
	}
}

func normalizeCompactionPolicy(p CompactionPolicy) CompactionPolicy {
	def := DefaultCompactionPolicy()
	if p.HotChangesMax <= 0 {
		p.HotChangesMax = def.HotChangesMax
	}
	if p.HotChangesMin < 0 {
		p.HotChangesMin = 0
	}
	if p.HotChangesMin > p.HotChangesMax {
		p.HotChangesMin = p.HotChangesMax
	}
	if p.HotChangesMaxAgeSec <= 0 {
		p.HotChangesMaxAgeSec = def.HotChangesMaxAgeSec
	}
	if p.HotReconciliationsMax <= 0 {
		p.HotReconciliationsMax = def.HotReconciliationsMax
	}
	if p.HotReconciliationsMaxAgeSec <= 0 {
		p.HotReconciliationsMaxAgeSec = def.HotReconciliationsMaxAgeSec
	}
	if p.MinProtectedAgeSec < 0 {
		p.MinProtectedAgeSec = 0
	}
	return p
}

// ArchiveTotals records cumulative counts written to workspace/archives/.
type ArchiveTotals struct {
	Changes         int `json:"changes"`
	Reconciliations int `json:"reconciliations"`
	Assessments     int `json:"assessments"`
}

// ArchiveManifest indexes all cold workspace archive shards under
// <hq-home>/workspace/archives/manifest.json.
type ArchiveManifest struct {
	Schema          int                 `json:"schema"`
	LastCompactedAt int64               `json:"last_compacted_at"`
	LastRevision    uint64              `json:"last_revision"`
	Totals          ArchiveTotals       `json:"totals"`
	Shards          map[string][]string `json:"shards"`
}

// CompactionReport summarizes one Store.Compact execution.
type CompactionReport struct {
	Compacted                bool     `json:"compacted"`
	BeforeBytes              int64    `json:"before_bytes"`
	AfterBytes               int64    `json:"after_bytes"`
	ArchivedChanges          int      `json:"archived_changes"`
	ArchivedReconciliations  int      `json:"archived_reconciliations"`
	ArchivedAssessments      int      `json:"archived_assessments"`
	PrunedProposals          int      `json:"pruned_proposals,omitempty"`
	RemainingChanges         int      `json:"remaining_changes"`
	RemainingReconciliations int      `json:"remaining_reconciliations"`
	RemainingAssessments     int      `json:"remaining_assessments"`
	RemainingProposals       int      `json:"remaining_proposals,omitempty"`
	ManifestPath             string   `json:"manifest_path,omitempty"`
	Shards                   []string `json:"shards,omitempty"`
}

type archivedReconciliationRecord struct {
	ID             string         `json:"id"`
	Reconciliation Reconciliation `json:"reconciliation"`
}

type archivedAssessmentRecord struct {
	ID      string            `json:"id"`
	Receipt AssessmentReceipt `json:"receipt"`
}

// Compact durably appends cold changes and settled reconciliations/assessments
// to monthly JSONL shards under workspace/archives/ before pruning them from
// workspace/records.json. Active work and recent history stay in records.json.
func (s *Store) Compact(now int64, policy CompactionPolicy) (CompactionReport, error) {
	p := normalizeCompactionPolicy(policy)
	if err := state.MkdirAll(s.dir, 0700); err != nil {
		return CompactionReport{}, err
	}
	lock, err := state.OpenFile(filepath.Join(s.dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return CompactionReport{}, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return CompactionReport{}, err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	beforeBytes, err := s.SnapshotBytes()
	if err != nil {
		return CompactionReport{}, err
	}
	d, err := s.Read()
	if err != nil {
		return CompactionReport{}, err
	}
	plan := planCompaction(d, now, p)
	rep := CompactionReport{
		BeforeBytes:              beforeBytes,
		AfterBytes:               beforeBytes,
		RemainingChanges:         len(d.Changes),
		RemainingReconciliations: len(d.Reconciliations),
		RemainingAssessments:     len(d.Assessments),
		RemainingProposals:       len(d.Proposals),
	}
	if len(plan.changes) == 0 && len(plan.reconciliations) == 0 && len(plan.assessments) == 0 && len(plan.prunedProposals) == 0 {
		return rep, nil
	}

	var manifestPath, pending string
	var writtenShards []string
	if len(plan.changes) > 0 || len(plan.reconciliations) > 0 || len(plan.assessments) > 0 {
		archivesRoot := filepath.Join(s.dir, ArchivesDirName)
		// Only a previous interrupted append needs to scan existing shards.
		pending = filepath.Join(s.dir, ".compact-pending")
		retry, markErr := markArchiveWrite(pending)
		if markErr != nil {
			return rep, markErr
		}
		writtenShards, err = writeArchiveShards(archivesRoot, plan, retry)
		if err != nil {
			return rep, err
		}
		manifestPath, err = updateArchiveManifest(archivesRoot, now, d.Revision, plan, writtenShards, retry)
		if err != nil {
			return rep, err
		}
	}

	// Prune only after every archive shard and manifest.json are synced on disk.
	if len(plan.changes) > 0 {
		d.Changes = append([]Change(nil), d.Changes[len(plan.changes):]...)
	}
	eventsCursor := d.ObservationCursors["events"]
	for _, r := range plan.reconciliations {
		delete(d.Reconciliations, r.ID)
		if !isCursorBoundedEventID(r.ID, eventsCursor) {
			if d.ArchivedObservations == nil {
				d.ArchivedObservations = map[string]int64{}
			}
			d.ArchivedObservations[r.ID] = now
		}
	}
	for _, a := range plan.assessments {
		delete(d.Assessments, a.ID)
	}
	for _, pid := range plan.prunedProposals {
		delete(d.Proposals, pid)
	}
	detail := fmt.Sprintf("changes=%d reconciliations=%d assessments=%d proposals=%d", len(plan.changes), len(plan.reconciliations), len(plan.assessments), len(plan.prunedProposals))
	changed(&d, now, "compact", "", ArchivesDirName, detail)
	if err := s.write(d, os.Rename); err != nil {
		return rep, err
	}
	if pending != "" {
		if err = os.Remove(pending); err != nil {
			return rep, err
		}
	}
	afterBytes, _ := s.SnapshotBytes()
	return CompactionReport{
		Compacted:                true,
		BeforeBytes:              beforeBytes,
		AfterBytes:               afterBytes,
		ArchivedChanges:          len(plan.changes),
		ArchivedReconciliations:  len(plan.reconciliations),
		ArchivedAssessments:      len(plan.assessments),
		PrunedProposals:          len(plan.prunedProposals),
		RemainingChanges:         len(d.Changes),
		RemainingReconciliations: len(d.Reconciliations),
		RemainingAssessments:     len(d.Assessments),
		RemainingProposals:       len(d.Proposals),
		ManifestPath:             manifestPath,
		Shards:                   writtenShards,
	}, nil
}

type compactionPlan struct {
	changes         []Change
	reconciliations []archivedReconciliationRecord
	assessments     []archivedAssessmentRecord
	prunedProposals []string
}

func isTerminalOrExpiredProposal(p Proposal, now int64) bool {
	if p.ExpiresAt > 0 && now >= p.ExpiresAt {
		return true
	}
	switch p.Status {
	case ProposalStatusApproved, ProposalStatusDismissed, ProposalStatusAlwaysAllowed, ProposalStatusExpired:
		return true
	default:
		return false
	}
}

func proposalRetentionTimestamp(p Proposal) int64 {
	ts := p.CreatedAt
	if p.DecidedAt > ts {
		ts = p.DecidedAt
	}
	if p.ExpiresAt > 0 && (p.Status == ProposalStatusExpired || p.DecidedAt == 0) && p.ExpiresAt > ts {
		ts = p.ExpiresAt
	}
	return ts
}

func isTerminalReconciliationState(st string) bool {
	return st == "assessed" || st == "superseded" || st == "recorded"
}

func reconciliationTimestamp(d Database, q Reconciliation) int64 {
	ts := max(q.ReceivedAt, q.Observation.OccurredAt)
	if q.ReceiptID != "" {
		if a, ok := d.Assessments[q.ReceiptID]; ok && a.At > ts {
			ts = a.At
		}
	}
	return ts
}

func planCompaction(d Database, now int64, p CompactionPolicy) compactionPlan {
	var plan compactionPlan

	// 1. Select prefix of Changes to archive while preserving newest tail.
	if len(d.Changes) > p.HotChangesMin {
		cutoff := now - p.HotChangesMaxAgeSec
		pruneCount := 0
		if excess := len(d.Changes) - p.HotChangesMax; excess > pruneCount {
			pruneCount = excess
		}
		maxPrune := len(d.Changes) - p.HotChangesMin
		for pruneCount < maxPrune {
			if d.Changes[pruneCount].At > 0 && d.Changes[pruneCount].At >= cutoff {
				break
			}
			pruneCount++
		}
		if pruneCount > 0 {
			plan.changes = append([]Change(nil), d.Changes[:pruneCount]...)
		}
	}

	// 2. Build protected reconciliation IDs for active matters and intent attempts.
	protectedRecs := map[string]bool{}
	for _, m := range d.Matters {
		if m.MergedInto != "" || m.State == "completed" || m.State == "closed" {
			continue
		}
		protectedRecs[goalKey(m)] = true
		g := GoalResponsibility(d, m, now)
		if g.ObservationID != "" {
			protectedRecs[g.ObservationID] = true
		}
		if m.Responsibility != nil && m.Responsibility.Drive != nil && m.Responsibility.Drive.ObservationID != "" {
			protectedRecs[m.Responsibility.Drive.ObservationID] = true
		}
	}
	for _, a := range d.IntentAttempts {
		if a.ReplyID != "" {
			protectedRecs["relay-"+a.ReplyID] = true
			protectedRecs["inbox:"+a.ReplyID] = true
			protectedRecs["fetched:"+a.ReplyID] = true
			protectedRecs["attribution:"+a.ReplyID] = true
		}
	}

	type candidateRec struct {
		id string
		ts int64
		q  Reconciliation
	}
	var eligible []candidateRec
	protectedCutoff := now - p.MinProtectedAgeSec
	for id, q := range d.Reconciliations {
		if !isTerminalReconciliationState(q.State) || protectedRecs[id] {
			continue
		}
		ts := reconciliationTimestamp(d, q)
		if ts > protectedCutoff && p.MinProtectedAgeSec > 0 {
			continue
		}
		eligible = append(eligible, candidateRec{id: id, ts: ts, q: q})
	}
	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].ts == eligible[j].ts {
			return eligible[i].id < eligible[j].id
		}
		return eligible[i].ts < eligible[j].ts
	})
	ageCutoff := now - p.HotReconciliationsMaxAgeSec
	archivedRecIDs := map[string]bool{}
	remainingEligible := len(eligible)
	for _, c := range eligible {
		if c.ts <= ageCutoff || remainingEligible > p.HotReconciliationsMax {
			plan.reconciliations = append(plan.reconciliations, archivedReconciliationRecord{ID: c.id, Reconciliation: c.q})
			archivedRecIDs[c.id] = true
			remainingEligible--
		}
	}

	// 3. Protect assessments referenced by any surviving hot reconciliation.
	referencedAssessments := map[string]bool{}
	for id, q := range d.Reconciliations {
		if archivedRecIDs[id] {
			continue
		}
		if q.ReceiptID != "" {
			referencedAssessments[q.ReceiptID] = true
		}
	}
	type candidateAss struct {
		id string
		ts int64
		a  AssessmentReceipt
	}
	var assList []candidateAss
	for id, a := range d.Assessments {
		if referencedAssessments[id] {
			continue
		}
		if _, stillHot := d.Reconciliations[a.Assessment.ObservationID]; stillHot && !archivedRecIDs[a.Assessment.ObservationID] {
			continue
		}
		if !archivedRecIDs[a.Assessment.ObservationID] && a.At > protectedCutoff && p.MinProtectedAgeSec > 0 {
			continue
		}
		assList = append(assList, candidateAss{id: id, ts: a.At, a: a})
	}
	sort.Slice(assList, func(i, j int) bool {
		if assList[i].ts == assList[j].ts {
			return assList[i].id < assList[j].id
		}
		return assList[i].ts < assList[j].ts
	})
	for _, c := range assList {
		plan.assessments = append(plan.assessments, archivedAssessmentRecord{ID: c.id, Receipt: c.a})
	}

	// 4. Prune terminal or expired proposals older than the hot window (respecting MinProtectedAgeSec).
	propCutoff := now - p.HotChangesMaxAgeSec
	for id, prop := range d.Proposals {
		if !isTerminalOrExpiredProposal(prop, now) {
			continue
		}
		ts := proposalRetentionTimestamp(prop)
		if ts > protectedCutoff && p.MinProtectedAgeSec > 0 {
			continue
		}
		if ts <= propCutoff {
			plan.prunedProposals = append(plan.prunedProposals, id)
		}
	}
	sort.Strings(plan.prunedProposals)
	return plan
}

func archiveMonthKey(ts int64) string {
	if ts <= 0 {
		return "unknown"
	}
	return time.Unix(ts, 0).UTC().Format("2006-01")
}

func writeArchiveShards(archivesRoot string, plan compactionPlan, retry bool) ([]string, error) {
	byShard := map[string]*bytes.Buffer{}
	appendLine := func(rel string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		buf := byShard[rel]
		if buf == nil {
			buf = &bytes.Buffer{}
			byShard[rel] = buf
		}
		buf.Write(b)
		buf.WriteByte('\n')
		return nil
	}
	for _, ch := range plan.changes {
		rel := filepath.ToSlash(filepath.Join("changes", archiveMonthKey(ch.At)+".jsonl"))
		if err := appendLine(rel, ch); err != nil {
			return nil, err
		}
	}
	for _, r := range plan.reconciliations {
		ts := max(r.Reconciliation.ReceivedAt, r.Reconciliation.Observation.OccurredAt)
		rel := filepath.ToSlash(filepath.Join("reconciliations", archiveMonthKey(ts)+".jsonl"))
		if err := appendLine(rel, r); err != nil {
			return nil, err
		}
	}
	for _, a := range plan.assessments {
		rel := filepath.ToSlash(filepath.Join("assessments", archiveMonthKey(a.Receipt.At)+".jsonl"))
		if err := appendLine(rel, a); err != nil {
			return nil, err
		}
	}
	rels := make([]string, 0, len(byShard))
	for rel := range byShard {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		full := filepath.Join(archivesRoot, filepath.FromSlash(rel))
		if err := state.MkdirAll(filepath.Dir(full), 0700); err != nil {
			return nil, err
		}
		data := byShard[rel].Bytes()
		if retry {
			var e error
			data, e = remainingArchiveRows(full, data)
			if e != nil {
				return nil, e
			}
			if len(data) == 0 {
				continue
			}
		}
		f, err := state.OpenFile(full, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			return nil, err
		}
		if err := f.Sync(); err != nil {
			_ = f.Close()
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
		if err := state.SyncPrivateDirectory(filepath.Dir(full)); err != nil {
			return nil, err
		}
	}
	return rels, nil
}

func updateArchiveManifest(archivesRoot string, now int64, rev uint64, plan compactionPlan, written []string, retry bool) (string, error) {
	if err := state.MkdirAll(archivesRoot, 0700); err != nil {
		return "", err
	}
	manifestPath := filepath.Join(archivesRoot, ArchiveManifestFile)
	m := ArchiveManifest{
		Schema: 1,
		Shards: map[string][]string{},
	}
	if raw, err := os.ReadFile(manifestPath); err == nil {
		if err := json.Unmarshal(raw, &m); err != nil {
			return "", fmt.Errorf("archive manifest: %w", err)
		}
		if m.Shards == nil {
			m.Shards = map[string][]string{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	m.Schema = 1
	m.LastCompactedAt = now
	m.LastRevision = rev
	m.Totals.Changes += len(plan.changes)
	m.Totals.Reconciliations += len(plan.reconciliations)
	m.Totals.Assessments += len(plan.assessments)
	for _, rel := range written {
		cat := filepath.ToSlash(filepath.Dir(rel))
		if !containsString(m.Shards[cat], rel) {
			m.Shards[cat] = append(m.Shards[cat], rel)
			sort.Strings(m.Shards[cat])
		}
	}
	if retry {
		// A failed attempt may already have published the manifest. Recount
		// physical rows instead of incrementing either version a second time.
		m.Totals = ArchiveTotals{}
		for _, group := range []string{"changes", "reconciliations", "assessments"} {
			counts, e := coldstore.Run(filepath.Join(archivesRoot, group), "verify", time.Unix(now, 0))
			if e != nil {
				return "", e
			}
			switch group {
			case "changes":
				m.Totals.Changes = counts.Rows
			case "reconciliations":
				m.Totals.Reconciliations = counts.Rows
			case "assessments":
				m.Totals.Assessments = counts.Rows
			}
		}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	tmp, err := state.CreateTemp(archivesRoot, ".manifest-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := tmp.Chmod(0600); err != nil {
		return "", err
	}
	if _, err := tmp.Write(b); err != nil {
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), manifestPath); err != nil {
		return "", err
	}
	dir, err := os.Open(archivesRoot)
	if err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return manifestPath, nil
}

func isCursorBoundedEventID(id string, eventsCursor int64) bool {
	if eventsCursor <= 0 || !strings.HasPrefix(id, "event-") {
		return false
	}
	seq, err := strconv.ParseInt(strings.TrimPrefix(id, "event-"), 10, 64)
	return err == nil && seq > 0 && seq <= eventsCursor
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func markArchiveWrite(path string) (bool, error) {
	f, err := state.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		fi, e := os.Lstat(path)
		if e != nil {
			return false, e
		}
		if !fi.Mode().IsRegular() {
			return false, errors.New("invalid compaction marker")
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return false, err
	}
	if err = f.Close(); err != nil {
		return false, err
	}
	return false, state.SyncPrivateDirectory(filepath.Dir(path))
}

func remainingArchiveRows(path string, batch []byte) ([]byte, error) {
	wanted := map[string]bool{}
	for line := range bytes.SplitSeq(batch, []byte{'\n'}) {
		if len(line) > 0 {
			wanted[string(line)] = true
		}
	}
	for _, name := range []string{path, path + ".gz"} {
		f, err := state.OpenPrivateRead(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		b, err := coldstore.Decode(f, name != path)
		f.Close()
		if err != nil {
			return nil, err
		}
		if err = coldstore.Validate(b); err != nil {
			return nil, err
		}
		for line := range bytes.SplitSeq(b, []byte{'\n'}) {
			delete(wanted, string(line))
		}
	}
	var left bytes.Buffer
	for line := range bytes.SplitSeq(batch, []byte{'\n'}) {
		if wanted[string(line)] {
			left.Write(line)
			left.WriteByte('\n')
			delete(wanted, string(line))
		}
	}
	return left.Bytes(), nil
}
