package hqworkspace

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Proposal statuses, categories, autonomy levels, and reversibility tiers
// (docs/design/PROACTIVE-HQ.md Phase 2).
const (
	ProposalStatusOpen          = "open"
	ProposalStatusApproved      = "approved"
	ProposalStatusDeferred      = "deferred"
	ProposalStatusDismissed     = "dismissed"
	ProposalStatusAlwaysAllowed = "always_allowed"
	ProposalStatusExpired       = "expired"

	ProposalCategoryNeglect         = "neglect"
	ProposalCategoryMomentum        = "momentum"
	ProposalCategoryHygiene         = "hygiene"
	ProposalCategoryAutonomyUpgrade = "autonomy_upgrade"

	ProposalReversible   = "reversible"
	ProposalIrreversible = "irreversible"

	ProposalActionApprove = "approve"
	ProposalActionDefer   = "defer"
	ProposalActionDismiss = "dismiss"
	ProposalActionAlways  = "always"

	ProposalHarmLow    = "low"
	ProposalHarmMedium = "medium"
	ProposalHarmHigh   = "high"

	DefaultProposalDeferSec int64 = 4 * 3600
	DefaultProposalTTLSec   int64 = 7 * 86400

	MaxProposalIDBytes       = 128
	MaxProposalRefFieldBytes = 256
	MaxProposalSummaryBytes  = 512
	MaxProposalDetailBytes   = 1024
	MaxProposalEvidenceRefs  = 32
	MaxProposalEvidenceBytes = 512
)

// HarmTierWeight returns the preventable-harm ranking weight for a proposal harm tier
// (high=10, medium/unset=3, low=1).
func HarmTierWeight(tier string) int {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case ProposalHarmHigh:
		return 10
	case ProposalHarmLow:
		return 1
	default:
		return 3
	}
}

func normalizeProposalHarmTier(tier string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "":
		return "", true
	case ProposalHarmLow:
		return ProposalHarmLow, true
	case ProposalHarmMedium:
		return ProposalHarmMedium, true
	case ProposalHarmHigh:
		return ProposalHarmHigh, true
	default:
		return "", false
	}
}

// ErrProposalIrreversibleAlways is returned when a caller attempts to grant
// standing auto-allow ("always") to an irreversible or L3/L4 proposal.
var ErrProposalIrreversibleAlways = errors.New("cannot grant standing auto-allow to an irreversible or non-L1/L2 proposal")

// ErrProposalExpired is returned when a caller acts on a proposal whose TTL has elapsed.
var ErrProposalExpired = errors.New("has expired")

// Proposal is a first-class non-blocking HQ suggestion shown separately from
// blocking Needs Input items across CLI, Web, Mobile, and macOS.
type Proposal struct {
	ID             string   `json:"id"`
	Category       string   `json:"category"` // neglect | momentum | hygiene | autonomy_upgrade
	Project        string   `json:"project,omitempty"`
	MatterID       string   `json:"matter_id,omitempty"`
	Summary        string   `json:"summary"`
	WhyNow         string   `json:"why_now"`
	EvidenceRefs   []string `json:"evidence_refs,omitempty"`
	ProposedAction string   `json:"proposed_action"`
	AutonomyLevel  string   `json:"autonomy_level"`      // L1 | L2 | L3 | L4
	Reversibility  string   `json:"reversibility"`       // reversible | irreversible
	HarmTier       string   `json:"harm_tier,omitempty"` // low | medium | high (optional; effective medium)
	Status         string   `json:"status"`              // open | approved | deferred | dismissed | always_allowed | expired
	CreatedAt      int64    `json:"created_at"`
	ExpiresAt      int64    `json:"expires_at,omitempty"`
	DecidedAt      int64    `json:"decided_at,omitempty"`
	DecisionReason string   `json:"decision_reason,omitempty"`
	DeferUntil     int64    `json:"defer_until,omitempty"`
	AdviceID       string   `json:"advice_id,omitempty"`
}

// ProposalInput describes a new Proposal to store.
type ProposalInput struct {
	ID             string   `json:"id,omitempty"`
	Category       string   `json:"category"`
	Project        string   `json:"project,omitempty"`
	MatterID       string   `json:"matter_id,omitempty"`
	Summary        string   `json:"summary"`
	WhyNow         string   `json:"why_now"`
	EvidenceRefs   []string `json:"evidence_refs,omitempty"`
	ProposedAction string   `json:"proposed_action"`
	AutonomyLevel  string   `json:"autonomy_level,omitempty"` // default L1
	Reversibility  string   `json:"reversibility,omitempty"`  // default reversible
	HarmTier       string   `json:"harm_tier,omitempty"`      // low | medium | high
	ExpiresAt      int64    `json:"expires_at,omitempty"`
	AdviceID       string   `json:"advice_id,omitempty"`
}

// ProposalActInput describes a 1-tap disposition on a Proposal.
type ProposalActInput struct {
	ID       string `json:"id"`
	Action   string `json:"action"` // approve | defer | dismiss | always
	Reason   string `json:"reason,omitempty"`
	DeferSec int64  `json:"defer_sec,omitempty"`
}

// AllowsStandingAuto reports whether p may legally receive the "always" standing
// autonomy upgrade (strictly reversible L1 or L2 proposals only).
func (p Proposal) AllowsStandingAuto() bool {
	return p.Reversibility == ProposalReversible && (p.AutonomyLevel == "L1" || p.AutonomyLevel == "L2")
}

// IsActiveAt reports whether p should appear in the active open Proposals tray at now.
func (p Proposal) IsActiveAt(now int64) bool {
	if p.ExpiresAt > 0 && now >= p.ExpiresAt {
		return false
	}
	switch p.Status {
	case ProposalStatusOpen:
		return true
	case ProposalStatusDeferred:
		return p.DeferUntil > 0 && now >= p.DeferUntil
	default:
		return false
	}
}

func validProposalCategory(c string) bool {
	switch c {
	case ProposalCategoryNeglect, ProposalCategoryMomentum, ProposalCategoryHygiene, ProposalCategoryAutonomyUpgrade:
		return true
	default:
		return false
	}
}

func validAutonomyLevel(lvl string) bool {
	switch lvl {
	case "L1", "L2", "L3", "L4":
		return true
	default:
		return false
	}
}

func newProposalID(now int64) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("prop-%d-%s", now, hex.EncodeToString(b[:]))
}

// OpenProposals returns active proposals visible at now, ranked by preventable harm
// weight descending, then newest first, then ID ascending.
func OpenProposals(d Database, now int64) []Proposal {
	if len(d.Proposals) == 0 {
		return nil
	}
	var out []Proposal
	for _, p := range d.Proposals {
		if p.IsActiveAt(now) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		wi, wj := HarmTierWeight(out[i].HarmTier), HarmTierWeight(out[j].HarmTier)
		if wi != wj {
			return wi > wj
		}
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// AllProposals returns every stored proposal (marking elapsed open/deferred items
// as expired in the returned view), newest first.
func AllProposals(d Database, now int64) []Proposal {
	if len(d.Proposals) == 0 {
		return nil
	}
	out := make([]Proposal, 0, len(d.Proposals))
	for _, p := range d.Proposals {
		if (p.Status == ProposalStatusOpen || p.Status == ProposalStatusDeferred) && p.ExpiresAt > 0 && now >= p.ExpiresAt {
			p.Status = ProposalStatusExpired
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// ValidateProposalInput checks all required, length-bounded, and enumerated fields
// on in without mutating any store so callers can reject invalid requests before side effects.
func ValidateProposalInput(in ProposalInput) error {
	cat := strings.ToLower(strings.TrimSpace(in.Category))
	if !validProposalCategory(cat) {
		return fmt.Errorf("invalid proposal category %q", in.Category)
	}
	id := strings.TrimSpace(in.ID)
	if len(id) > MaxProposalIDBytes {
		return fmt.Errorf("proposal id exceeds %d bytes", MaxProposalIDBytes)
	}
	if len(strings.TrimSpace(in.Project)) > MaxProposalRefFieldBytes {
		return fmt.Errorf("proposal project exceeds %d bytes", MaxProposalRefFieldBytes)
	}
	if len(strings.TrimSpace(in.MatterID)) > MaxProposalRefFieldBytes {
		return fmt.Errorf("proposal matter_id exceeds %d bytes", MaxProposalRefFieldBytes)
	}
	if len(strings.TrimSpace(in.AdviceID)) > MaxProposalRefFieldBytes {
		return fmt.Errorf("proposal advice_id exceeds %d bytes", MaxProposalRefFieldBytes)
	}
	summary := strings.TrimSpace(in.Summary)
	whyNow := strings.TrimSpace(in.WhyNow)
	action := strings.TrimSpace(in.ProposedAction)
	if summary == "" || whyNow == "" || action == "" {
		return errors.New("proposal requires summary, why_now, and proposed_action")
	}
	if len(summary) > MaxProposalSummaryBytes {
		return fmt.Errorf("proposal summary exceeds %d bytes", MaxProposalSummaryBytes)
	}
	if len(whyNow) > MaxProposalDetailBytes {
		return fmt.Errorf("proposal why_now exceeds %d bytes", MaxProposalDetailBytes)
	}
	if len(action) > MaxProposalDetailBytes {
		return fmt.Errorf("proposal proposed_action exceeds %d bytes", MaxProposalDetailBytes)
	}
	refCount := 0
	for _, r := range in.EvidenceRefs {
		s := strings.TrimSpace(r)
		if s == "" {
			continue
		}
		refCount++
		if refCount > MaxProposalEvidenceRefs {
			return fmt.Errorf("proposal evidence_refs exceeds %d entries", MaxProposalEvidenceRefs)
		}
		if len(s) > MaxProposalEvidenceBytes {
			return fmt.Errorf("proposal evidence_ref exceeds %d bytes", MaxProposalEvidenceBytes)
		}
	}
	lvl := strings.ToUpper(strings.TrimSpace(in.AutonomyLevel))
	if lvl != "" && !validAutonomyLevel(lvl) {
		return fmt.Errorf("invalid autonomy level %q", in.AutonomyLevel)
	}
	rev := strings.ToLower(strings.TrimSpace(in.Reversibility))
	if rev != "" && rev != ProposalReversible && rev != ProposalIrreversible {
		return fmt.Errorf("invalid reversibility %q", in.Reversibility)
	}
	if _, ok := normalizeProposalHarmTier(in.HarmTier); !ok {
		return fmt.Errorf("invalid harm tier %q", in.HarmTier)
	}
	return nil
}

// ApplyProposalCreate validates and inserts a Proposal into d.
func ApplyProposalCreate(d *Database, in ProposalInput, now int64) (Proposal, error) {
	if err := ValidateProposalInput(in); err != nil {
		return Proposal{}, err
	}
	cat := strings.ToLower(strings.TrimSpace(in.Category))
	summary := strings.TrimSpace(in.Summary)
	whyNow := strings.TrimSpace(in.WhyNow)
	action := strings.TrimSpace(in.ProposedAction)
	lvl := strings.ToUpper(strings.TrimSpace(in.AutonomyLevel))
	if lvl == "" {
		lvl = "L1"
	}
	rev := strings.ToLower(strings.TrimSpace(in.Reversibility))
	if rev == "" {
		rev = ProposalReversible
	}
	harmTier, _ := normalizeProposalHarmTier(in.HarmTier)
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = newProposalID(now)
	}
	exp := in.ExpiresAt
	if exp <= 0 && now > 0 {
		exp = now + DefaultProposalTTLSec
	}
	var refs []string
	for _, r := range in.EvidenceRefs {
		if s := strings.TrimSpace(r); s != "" {
			refs = append(refs, s)
		}
	}
	p := Proposal{
		ID:             id,
		Category:       cat,
		Project:        strings.TrimSpace(in.Project),
		MatterID:       strings.TrimSpace(in.MatterID),
		Summary:        summary,
		WhyNow:         whyNow,
		EvidenceRefs:   refs,
		ProposedAction: action,
		AutonomyLevel:  lvl,
		Reversibility:  rev,
		HarmTier:       harmTier,
		Status:         ProposalStatusOpen,
		CreatedAt:      now,
		ExpiresAt:      exp,
		AdviceID:       strings.TrimSpace(in.AdviceID),
	}
	if d.Proposals == nil {
		d.Proposals = map[string]Proposal{}
	}
	if _, exists := d.Proposals[p.ID]; exists {
		return Proposal{}, fmt.Errorf("proposal %s already exists: %w", p.ID, ErrConflict)
	}
	d.Proposals[p.ID] = p
	changed(d, now, "proposal-create", p.MatterID, p.ID, p.Category)
	return p, nil
}

// ApplyProposalAct validates and applies a 1-tap disposition to an existing Proposal in d.
func ApplyProposalAct(d *Database, in ProposalActInput, now int64) (Proposal, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" || d.Proposals == nil {
		return Proposal{}, ErrNotFound
	}
	p, ok := d.Proposals[id]
	if !ok {
		return Proposal{}, ErrNotFound
	}
	if (p.Status == ProposalStatusOpen || p.Status == ProposalStatusDeferred) && p.ExpiresAt > 0 && now >= p.ExpiresAt {
		p.Status = ProposalStatusExpired
		d.Proposals[id] = p
		changed(d, now, "proposal-expired", p.MatterID, id, ProposalStatusExpired)
		return p, fmt.Errorf("proposal %s %w", id, ErrProposalExpired)
	}
	if p.Status != ProposalStatusOpen && p.Status != ProposalStatusDeferred {
		return Proposal{}, fmt.Errorf("proposal %s is already %s", id, p.Status)
	}
	act := strings.ToLower(strings.TrimSpace(in.Action))
	reason := strings.TrimSpace(in.Reason)
	switch act {
	case ProposalActionApprove:
		p.Status = ProposalStatusApproved
		p.DecidedAt = now
		p.DecisionReason = reason
		p.DeferUntil = 0
	case ProposalActionDefer:
		deferSec := in.DeferSec
		if deferSec <= 0 {
			deferSec = DefaultProposalDeferSec
		}
		p.Status = ProposalStatusDeferred
		p.DeferUntil = now + deferSec
		p.DecisionReason = reason
	case ProposalActionDismiss:
		p.Status = ProposalStatusDismissed
		p.DecidedAt = now
		p.DecisionReason = reason
		p.DeferUntil = 0
	case ProposalActionAlways:
		if !p.AllowsStandingAuto() {
			return Proposal{}, ErrProposalIrreversibleAlways
		}
		p.Status = ProposalStatusAlwaysAllowed
		p.DecidedAt = now
		p.DecisionReason = reason
		p.DeferUntil = 0
	default:
		return Proposal{}, fmt.Errorf("unknown proposal action %q", in.Action)
	}
	d.Proposals[id] = p
	changed(d, now, "proposal-act", p.MatterID, id, act)
	return p, nil
}

// CreateProposal atomically appends a Proposal to the workspace store.
func (s *Store) CreateProposal(in ProposalInput, now int64) (Proposal, error) {
	var created Proposal
	err := s.transaction(func(d *Database) error {
		p, err := ApplyProposalCreate(d, in, now)
		if err != nil {
			return err
		}
		created = p
		return nil
	})
	return created, err
}

// ActProposal atomically applies a 1-tap disposition to a Proposal in the workspace store.
// When the proposal's TTL has elapsed, the expired status is persisted cleanly before
// returning ErrProposalExpired along with the updated Proposal record.
func (s *Store) ActProposal(in ProposalActInput, now int64) (Proposal, error) {
	var updated Proposal
	var actErr error
	txErr := s.transaction(func(d *Database) error {
		p, err := ApplyProposalAct(d, in, now)
		if err != nil {
			if errors.Is(err, ErrProposalExpired) {
				updated = p
				actErr = err
				return nil
			}
			return err
		}
		updated = p
		return nil
	})
	if txErr != nil {
		return Proposal{}, txErr
	}
	if actErr != nil {
		return updated, actErr
	}
	return updated, nil
}

// ListProposals reads the workspace and returns active (open) or all proposals.
func (s *Store) ListProposals(all bool, now int64) ([]Proposal, error) {
	d, err := s.Read()
	if err != nil {
		return nil, err
	}
	if all {
		return AllProposals(d, now), nil
	}
	return OpenProposals(d, now), nil
}
