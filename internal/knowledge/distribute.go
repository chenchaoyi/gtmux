package knowledge

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// Distribution (hq-knowledge-engine D5–D6): a lesson filed for an audience reaches that
// audience's readers, or it was never learned by anyone but HQ.
//
//   - hq       → appended to the supervisor's own LOCAL.md, once per entry.
//   - machine  → ONE canonical file (MachinePath), plus a managed block in each supported
//                agent's global instruction file carrying an INDEX: one line per entry and
//                the canonical path. Never the full text — the block sits in every session's
//                context, and an index cannot grow into a problem (Skills' progressive
//                disclosure). Codex, opencode, Kimi and DSH cannot import a file; all carriers can
//                read one when the index points at it.
//   - repo     → the same managed block, full text, in that repository's AGENTS.md (or
//                CLAUDE.md when only that exists). gtmux never commits.
//   - everyone → a GitHub issue prefilled from the brief; landed with the issue URL.
//
// Every write to a file gtmux does not own touches ONLY the inside of its own sentinel
// block; a block whose content no longer matches the hash gtmux stamped is hand-edited,
// and sync refuses to overwrite it without --force.

// Carrier is one agent's global instruction file.
type Carrier struct {
	Agent string `json:"agent"`
	Label string `json:"label"`
	Path  string `json:"path"`
}

// Carriers lists the supported agents' global instruction files, resolved on this
// machine. An agent whose manifest names no instruction file is not a carrier.
func Carriers() []Carrier {
	var out []Carrier
	for _, m := range agents.All() {
		if m.Instructions == "" {
			continue
		}
		out = append(out, Carrier{Agent: m.Key, Label: m.Label, Path: resolveInstructions(m)})
	}
	return out
}

// resolveInstructions expands the manifest's path: `~` is the user's home, and when the
// agent's home env var is set the file moves with it (the same rule the transcript
// readers apply to $CODEX_HOME / $KIMI_CODE_HOME / $DSH_HOME).
func resolveInstructions(m agents.Manifest) string {
	if m.InstructionsEnv != "" {
		if h := os.Getenv(m.InstructionsEnv); h != "" {
			return filepath.Join(h, filepath.Base(m.Instructions))
		}
	}
	p := m.Instructions
	if strings.HasPrefix(p, "~/") {
		p = filepath.Join(state.Home(), p[2:])
	}
	return p
}

const (
	blockBeginPrefix = "<!-- gtmux:knowledge:begin v1 "
	blockBeginSuffix = " -->"
	blockEnd         = "<!-- gtmux:knowledge:end -->"
)

func bodyHash(body string) string {
	h := sha1.Sum([]byte(body))
	return hex.EncodeToString(h[:])[:12]
}

// wrapBlock puts the sentinels around a body, stamping the body's hash so a later read
// can tell "gtmux wrote this and it is stale" from "someone edited inside".
func wrapBlock(body string) string {
	return blockBeginPrefix + bodyHash(body) + blockBeginSuffix + "\n" + body + "\n" + blockEnd + "\n"
}

// findBlock locates gtmux's block in a file. start..end spans the whole block including
// sentinels and the trailing newline; hash is the stamped one; body the text between.
func findBlock(content string) (start, end int, hash, body string, ok bool) {
	i := strings.Index(content, blockBeginPrefix)
	if i < 0 {
		return 0, 0, "", "", false
	}
	lineEnd := strings.Index(content[i:], "\n")
	if lineEnd < 0 {
		return 0, 0, "", "", false
	}
	head := content[i : i+lineEnd]
	hash = strings.TrimSuffix(strings.TrimPrefix(head, blockBeginPrefix), blockBeginSuffix)
	j := strings.Index(content[i:], blockEnd)
	if j < 0 {
		return 0, 0, "", "", false
	}
	bodyStart := i + lineEnd + 1
	bodyEnd := i + j
	body = strings.TrimSuffix(content[bodyStart:bodyEnd], "\n")
	end = i + j + len(blockEnd)
	if end < len(content) && content[end] == '\n' {
		end++
	}
	return i, end, hash, body, true
}

// SyncState is one carrier's relation to the ledger.
type SyncState string

const (
	SyncInSync       SyncState = "in-sync"
	SyncMissingFile  SyncState = "missing-file"
	SyncMissingBlock SyncState = "missing-block"
	SyncStale        SyncState = "stale"       // gtmux wrote it; the ledger moved on
	SyncHandEdited   SyncState = "hand-edited" // the block's text no longer matches its stamp
)

// CarrierStatus is a carrier with its state.
type CarrierStatus struct {
	Carrier
	State SyncState `json:"state"`
}

func stateOf(content, want string) SyncState {
	_, _, hash, body, ok := findBlock(content)
	switch {
	case !ok:
		return SyncMissingBlock
	case body == want:
		return SyncInSync
	case bodyHash(body) == hash:
		return SyncStale
	default:
		return SyncHandEdited
	}
}

// machineIndex is the block body for the machine audience: an index, never the text.
func machineIndex(live []knowledgeOp) string {
	var b strings.Builder
	b.WriteString("gtmux · knowledge every agent on this machine must know · 本机所有 agent 都该知道的\n")
	b.WriteString("Full text, with the reasons and examples: " + MachinePath() + "\n")
	b.WriteString("gtmux pane: report progress with `gtmux relay report --body-file <file>`; ask HQ with `gtmux relay ask --body-file <file>`.\n")
	b.WriteString("Codex HQ replies stay in your inbox: use `gtmux relay inbox` at work boundaries, `gtmux relay show <id>` to fetch, and `gtmux relay wait <id> --timeout 30` after a blocking ask. An accepted hint is not a read.\n")
	b.WriteString("User decisions need `--for user`; HQ cannot approve for the user. Run `gtmux relay --help` for details.\n")
	b.WriteString("Storage: `~/.config/gtmux/` and `~/.local/share/gtmux/` are for gtmux-managed configuration, state and archives, not project work. Keep project files and deliveries in project-owned storage; keep builds, fixtures, downloads and raw evidence in task temporary storage. HQ keeps concise coordination summaries and evidence references. Do not automatically move or delete existing material.\n")
	b.WriteString("存储边界：`~/.config/gtmux/`、`~/.local/share/gtmux/` 只存 gtmux 自身管理的配置、状态和归档。项目文件与交付归项目；构建、fixture、下载和原始证据归任务临时目录。HQ 只留简短协作摘要和证据引用；不自动搬移或删除既有材料。\n")
	n := 0
	lang := machineLang(live)
	for _, op := range live {
		if op.Audience != AudienceMachine || op.Status == StatusHypothesis || op.Sensitive {
			continue // a sensitive entry never leaves the ledger (kb-sensitive-entries)
		}
		title, body, _ := pick(op, lang)
		// Three things on one line, in the order they are needed: what it is, then the
		// summary and the id to look it up by. The title used to carry the id's slug
		// itself, which is how 457 of 720 entries on the design machine were written —
		// the index never printed the id, so writing it into the title was the only way
		// an agent could `knowledge show` the entry. The index prints it now, so the
		// copy in the title is redundant and comes back off.
		b.WriteString("- [" + op.Kind + "] " + titleWithoutSlug(title, op.ID) + "\n")
		tail := op.ID
		if head := firstLine(body); head != "" {
			tail = clip(head, 120) + " · " + op.ID
		}
		b.WriteString("  " + tail + "\n")
		n++
	}
	if n == 0 {
		b.WriteString("- (nothing distributed yet)\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// titleWithoutSlug drops a leading copy of the entry's own slug from its title. Only a
// LEADING one, and only when what follows is a real title: an entry whose whole title is
// its slug keeps it, because half a line is worse than a redundant one.
func titleWithoutSlug(title, id string) string {
	slug := slugOf(id)
	if slug == "" || !strings.HasPrefix(strings.ToLower(title), slug) {
		return title
	}
	rest := strings.TrimLeft(title[len(slug):], " :·—-\t")
	if strings.TrimSpace(rest) == "" {
		return title
	}
	return rest
}

func firstLine(s string) string {
	for _, ln := range strings.Split(strings.TrimSpace(s), "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			return t
		}
	}
	return ""
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// CarrierStatuses reads the ledger and reports every carrier's state. No ledger reads
// as "everything in sync with nothing" — a machine with no HQ has nothing to distribute.
func CarrierStatuses() ([]CarrierStatus, error) {
	live, err := liveKnowledge()
	if err != nil {
		return nil, err
	}
	return carrierStatuses(live), nil
}

func carrierStatuses(live []knowledgeOp) []CarrierStatus {
	want := machineIndex(live)
	var out []CarrierStatus
	for _, c := range Carriers() {
		b, err := os.ReadFile(c.Path)
		st := CarrierStatus{Carrier: c}
		if err != nil {
			st.State = SyncMissingFile
		} else {
			st.State = stateOf(string(b), want)
		}
		out = append(out, st)
	}
	return out
}

// SyncReport is what one sync did.
type SyncReport struct {
	Written []string `json:"written"` // carriers whose block was created or refreshed
	Kept    []string `json:"kept"`    // already in sync
	Refused []string `json:"refused"` // hand-edited and no --force
}

// SyncMachine refreshes the machine block in every carrier. A missing file is created
// holding only the block; a hand-edited block is refused unless force. All public
// writers hold the ledger lock from the snapshot read through carrier publication.
func SyncMachine(force bool) (SyncReport, error) {
	var rep SyncReport
	err := withKnowledgeLock(func() error {
		var err error
		rep, err = syncMachineLocked(force)
		return err
	})
	return rep, err
}

// syncMachineLocked is also used by carry, which already owns the ledger lock
// through its final receipt append. Do not call a public writer from that path.
func syncMachineLocked(force bool) (SyncReport, error) {
	live, _, err := readKnowledgeState()
	if err != nil {
		return SyncReport{}, err
	}
	// The canonical file first: the index points at it.
	if err := writeMachineRender(live); err != nil {
		return SyncReport{}, err
	}
	return syncBlocks(live, force)
}

func syncBlocks(live []knowledgeOp, force bool) (SyncReport, error) {
	var rep SyncReport
	want := machineIndex(live)
	for _, c := range Carriers() {
		changed, refused, err := installBlock(c.Path, want, force)
		if err != nil {
			diag.Did("act.knowledge.sync", c.Path, diag.Failed, "the machine block was not written", "error", err)
			return rep, fmt.Errorf("%s (%s): %w", c.Label, c.Path, err)
		}
		switch {
		case refused:
			diag.Did("act.knowledge.sync", c.Path, diag.Refused, "left a hand-edited machine block alone", "reason", "hand-edited")
			rep.Refused = append(rep.Refused, c.Agent)
		case changed:
			diag.Did("act.knowledge.sync", c.Path, diag.OK, "wrote the machine block into an agent's instructions", "agent", c.Agent)
			rep.Written = append(rep.Written, c.Agent)
		default:
			rep.Kept = append(rep.Kept, c.Agent)
		}
	}
	return rep, nil
}

// installBlock writes the block into path, touching nothing outside it. Returns whether
// it wrote, or refused a hand-edited block.
func installBlock(path, body string, force bool) (changed, refused bool, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return false, false, err
		}
		if err := state.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return false, false, err
		}
		return true, false, state.WriteForeign(path, []byte(wrapBlock(body)), 0o644)
	}
	content := string(b)
	start, end, _, _, ok := findBlock(content)
	if !ok {
		sep := ""
		if len(content) > 0 && !strings.HasSuffix(content, "\n") {
			sep = "\n"
		}
		if len(content) > 0 {
			sep += "\n"
		}
		return true, false, state.WriteForeign(path, []byte(content+sep+wrapBlock(body)), 0o644)
	}
	switch stateOf(content, body) {
	case SyncInSync:
		return false, false, nil
	case SyncHandEdited:
		if !force {
			return false, true, nil
		}
	}
	return true, false, state.WriteForeign(path, []byte(content[:start]+wrapBlock(body)+content[end:]), 0o644)
}

// RepoCarrierPath is the instruction file gtmux writes a repo block into: AGENTS.md when
// it exists, CLAUDE.md when only that does, otherwise AGENTS.md (created).
func RepoCarrierPath(repo string) string {
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if _, err := os.Stat(filepath.Join(repo, name)); err == nil {
			return filepath.Join(repo, name)
		}
	}
	return filepath.Join(repo, "AGENTS.md")
}

// repoBlock is the block body for one repository: full text, because it is small and
// only the agents working there read it.
func repoBlock(live []knowledgeOp, repo string) string {
	var b strings.Builder
	b.WriteString("gtmux · knowledge for agents working in this repository · 在这个仓库干活的 agent 该知道的\n")
	n := 0
	lang := machineLang(live)
	for _, op := range live {
		if op.Audience != AudienceRepo || op.AudienceRepo != repo || op.Status == StatusHypothesis || op.Sensitive {
			continue
		}
		title, body, _ := pick(op, lang)
		b.WriteString("\n### " + title + "\n")
		if body = strings.TrimSpace(body); body != "" {
			b.WriteString(body + "\n")
		}
		b.WriteString("_" + op.ID + " · " + stampDate(op.At) + "_\n")
		n++
	}
	if n == 0 {
		b.WriteString("- (nothing yet)\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// SyncRepo writes the repo block into that repository's instruction file. It never
// commits; the caller says so to the person. Snapshot and publication share the
// ledger lock with review, carry, and the public machine sync.
func SyncRepo(repo string, force bool) (path string, refused bool, err error) {
	err = withKnowledgeLock(func() error {
		var err error
		path, refused, err = syncRepoLocked(repo, force)
		return err
	})
	return path, refused, err
}

// syncRepoLocked requires the caller to hold the ledger lock.
func syncRepoLocked(repo string, force bool) (path string, refused bool, err error) {
	live, err := liveKnowledge()
	if err != nil {
		return "", false, err
	}
	repo = cleanRepo(repo)
	if st, serr := os.Stat(repo); serr != nil || !st.IsDir() {
		return "", false, fmt.Errorf("repository directory does not exist: %s", repo)
	}
	path = RepoCarrierPath(repo)
	changed, refused, err := installBlock(path, repoBlock(live, repo), force)
	switch {
	case err != nil:
		diag.Did("act.knowledge.sync", path, diag.Failed, "the repo block was not written", "error", err)
	case refused:
		diag.Did("act.knowledge.sync", path, diag.Refused, "left a hand-edited repo block alone", "reason", "hand-edited")
	case changed:
		diag.Did("act.knowledge.sync", path, diag.OK, "wrote the repo block into a repository's instructions")
	}
	return path, refused, err
}

func cleanRepo(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" {
		p = state.Home()
	} else if strings.HasPrefix(p, "~/") {
		p = filepath.Join(state.Home(), p[2:])
	}
	if abs, err := filepath.Abs(p); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(p)
}

// LocalPath is the supervisor's own LOCAL.md — the hq audience's carrier.
func LocalPath() string { return filepath.Join(state.HQHome(), "LOCAL.md") }

// CarrierBudgetBytes is the soft size ceiling for always-loaded carrier charters
// (LOCAL.md and machine.md). Exceeding it inflates every agent turn's prompt context.
const CarrierBudgetBytes int64 = 24 << 10

// CarrierBudgetRow summarizes one always-loaded carrier's footprint against CarrierBudgetBytes.
type CarrierBudgetRow struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Exists     bool   `json:"exists"`
	Bytes      int64  `json:"bytes"`
	Lines      int    `json:"lines"`
	Budget     int64  `json:"budget"`
	OverBudget bool   `json:"over_budget"`
}

// CarrierBudgetStatus inspects LOCAL.md and machine.md against CarrierBudgetBytes.
func CarrierBudgetStatus() []CarrierBudgetRow {
	check := func(name, path string) CarrierBudgetRow {
		row := CarrierBudgetRow{Name: name, Path: path, Budget: CarrierBudgetBytes}
		b, err := os.ReadFile(path)
		if err != nil {
			return row
		}
		row.Exists = true
		row.Bytes = int64(len(b))
		if len(b) > 0 {
			row.Lines = strings.Count(string(b), "\n")
			if b[len(b)-1] != '\n' {
				row.Lines++
			}
		}
		row.OverBudget = row.Bytes > CarrierBudgetBytes
		return row
	}
	return []CarrierBudgetRow{
		check("LOCAL.md", LocalPath()),
		check("machine.md", MachinePath()),
	}
}

// localSupersedeAncestors walks supersede edges backwards from id (newest-first,
// cycle-guarded) so landing a retitled successor can locate its predecessor in LOCAL.md.
func localSupersedeAncestors(ops []knowledgeOp, id string) []string {
	prev := map[string]string{}
	for _, op := range ops {
		if op.Op == knowledgeOpSupersede && op.Supersedes != "" && op.Supersedes != op.ID {
			prev[op.ID] = op.Supersedes
		}
	}
	var out []string
	seen := map[string]bool{id: true}
	cur := id
	for hops := 0; hops < 32; hops++ {
		anc, ok := prev[cur]
		if !ok || anc == "" || seen[anc] {
			break
		}
		seen[anc] = true
		out = append(out, anc)
		cur = anc
	}
	return out
}

// localSection matches the historical carrier format exactly. Only a section
// reproducible from the ledger may be replaced; operator edits are conflicts.
func localSection(op knowledgeOp) string {
	s := "\n## " + op.Title + "\n\n"
	if body := strings.TrimSpace(op.Body); body != "" {
		s += body + "\n\n"
	}
	return s + "<!-- gtmux:knowledge " + op.ID + " -->\n"
}

// carryIntoLocal is idempotent for the current revision, and upgrades an exact
// historical section. It never guesses where an operator-owned section ends.
func carryIntoLocal(op knowledgeOp) (string, error) {
	return carryIntoLocalWithWriter(op, state.WritePrivateFile)
}

// Keep fault injection local to one call; production always uses the private
// atomic writer, and tests can inspect the carrier/ledger error contract.
func carryIntoLocalWithWriter(op knowledgeOp, write func(string, []byte) error) (string, error) {
	path := LocalPath()
	// Renaming can bypass a read-only leaf's mode; respect it before staging.
	if st, err := os.Lstat(path); err == nil {
		if !st.Mode().IsRegular() || st.Mode().Perm()&0200 == 0 {
			return path, fmt.Errorf("LOCAL destination requires review: %s", path)
		}
	} else if !os.IsNotExist(err) {
		return path, err
	}
	marker := "<!-- gtmux:knowledge " + op.ID + " -->"
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return path, err
	}
	content := string(b)
	if strings.Contains(content, marker) {
		if strings.Count(content, marker) != 1 {
			return path, fmt.Errorf("duplicate LOCAL carrier marker for %s", op.ID)
		}
		if strings.Contains(content, localSection(op)) {
			// A previous rename may be visible even though its directory sync
			// failed. Repeat the durable publication before settling the receipt.
			return path, write(path, b)
		}
		ops, err := readKnowledgeOps()
		if err != nil {
			return path, err
		}
		for i := len(ops) - 1; i >= 0; i-- {
			old := ops[i]
			if old.ID != op.ID || (old.Op != knowledgeOpAdd && old.Op != knowledgeOpSupersede) {
				continue
			}
			section := localSection(old)
			if strings.Count(content, section) == 1 {
				updated := strings.Replace(content, section, localSection(op), 1)
				return path, write(path, []byte(updated))
			}
		}
		return path, fmt.Errorf("LOCAL carrier for %s differs from ledger history; compare the user edit before landing", op.ID)
	}
	// If this entry superseded an earlier ID that already landed in LOCAL.md, replace that
	// exact ledger-reproducible ancestor section in place rather than leaving an orphan behind.
	if len(content) > 0 {
		ops, err := readKnowledgeOps()
		if err != nil {
			return path, err
		}
		for _, ancID := range localSupersedeAncestors(ops, op.ID) {
			ancMarker := "<!-- gtmux:knowledge " + ancID + " -->"
			if !strings.Contains(content, ancMarker) {
				continue
			}
			if strings.Count(content, ancMarker) != 1 {
				return path, fmt.Errorf("duplicate LOCAL carrier marker for %s", ancID)
			}
			for i := len(ops) - 1; i >= 0; i-- {
				old := ops[i]
				if old.ID != ancID || (old.Op != knowledgeOpAdd && old.Op != knowledgeOpSupersede) {
					continue
				}
				section := localSection(old)
				if strings.Count(content, section) == 1 {
					updated := strings.Replace(content, section, localSection(op), 1)
					return path, write(path, []byte(updated))
				}
			}
			return path, fmt.Errorf("LOCAL carrier for superseded %s differs from ledger history; compare the user edit before landing", ancID)
		}
	}
	var s strings.Builder
	if len(content) > 0 && !strings.HasSuffix(content, "\n") {
		s.WriteString("\n")
	}
	s.WriteString(localSection(op))
	if err := state.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return path, err
	}
	return path, write(path, []byte(content+s.String()))
}

// IssueURL is the everyone audience's exit for a person who never opens a pull request:
// a new-issue page on the product's tracker, prefilled from the brief. The body is
// bounded so the URL stays within what browsers accept.
func IssueURL(op knowledgeOp) string {
	const repo = "https://github.com/chenchaoyi/gtmux/issues/new"
	// English when the entry has it: the tracker is a public, English repository.
	t, _, _ := pick(op, "en")
	title := "[knowledge] " + t
	body := renderPromotionCore(op)
	if len(body) > 6000 {
		body = truncateUTF8Bytes(body, 6000) + "\n…"
	}
	return repo + "?title=" + url.QueryEscape(title) + "&body=" + url.QueryEscape(body)
}

// truncateUTF8Bytes shortens s to at most maxBytes without splitting a multi-byte UTF-8 rune.
func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
