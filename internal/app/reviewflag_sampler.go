package app

import (
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

type paneSampleState struct {
	status        string
	workingSince  time.Time
	lastWorkingAt int64
}

type reviewFlagSampler struct {
	mu       sync.Mutex
	panes    map[string]paneSampleState
	attended func(string) bool
	now      func() time.Time
}

func newReviewFlagSampler() *reviewFlagSampler {
	return &reviewFlagSampler{
		panes:    map[string]paneSampleState{},
		attended: tmux.Attended,
		now:      time.Now,
	}
}

var serveReviewSampler = newReviewFlagSampler()

// observe reconciles automatic review-flag transitions from periodic radar
// snapshots (covering hookless agents and local tmux focus changes).
func (s *reviewFlagSampler) observe(panes []radar.Pane) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()

	seen := make(map[string]bool, len(panes))
	for i := range panes {
		p := &panes[i]
		if !state.IsPaneID(p.PaneID) {
			continue
		}
		seen[p.PaneID] = true
		prev, existed := s.panes[p.PaneID]
		switch p.Status {
		case "working":
			ws := now
			if existed && prev.status == "working" && !prev.workingSince.IsZero() {
				ws = prev.workingSince
			} else if p.Since > 0 && p.Since <= now.Unix() {
				ws = time.Unix(p.Since, 0)
			}
			if p.NeedsReview && p.ReviewSource == radar.ReviewSourceAuto {
				if cleared, _ := radar.AutoClearReviewFlag(p.PaneID); cleared {
					p.NeedsReview = false
					p.ReviewSource = ""
					p.ReviewAt = 0
				}
			}
			s.panes[p.PaneID] = paneSampleState{status: p.Status, workingSince: ws, lastWorkingAt: now.Unix()}
		case "idle":
			// An old idle marker can resurface after a transient working sample.
			// It cannot prove this turn finished. Leave explicit hook flags intact.
			fresh := p.Since == 0 || p.Since >= prev.lastWorkingAt
			if fresh && existed && prev.status == "working" && !prev.workingSince.IsZero() {
				workedSec := now.Sub(prev.workingSince).Seconds()
				if p.Role() != "supervisor" && workedSec >= radar.ReviewAutoMinWorkedSec && !s.attended(p.PaneID) {
					if marked, err := radar.RecordTurnCompletion(p.PaneID, false, false, workedSec, now); err == nil && marked {
						p.NeedsReview = true
						p.ReviewSource = radar.ReviewSourceAuto
						p.ReviewAt = now.Unix()
					}
				}
			}
			if p.NeedsReview && p.ReviewSource == radar.ReviewSourceAuto && s.attended(p.PaneID) {
				if cleared, _ := radar.AutoClearReviewFlag(p.PaneID); cleared {
					p.NeedsReview = false
					p.ReviewSource = ""
					p.ReviewAt = 0
				}
			}
			s.panes[p.PaneID] = paneSampleState{status: p.Status}
		default:
			if p.NeedsReview && p.ReviewSource == radar.ReviewSourceAuto && s.attended(p.PaneID) {
				if cleared, _ := radar.AutoClearReviewFlag(p.PaneID); cleared {
					p.NeedsReview = false
					p.ReviewSource = ""
					p.ReviewAt = 0
				}
			}
			s.panes[p.PaneID] = paneSampleState{status: p.Status}
		}
	}
	for paneID := range s.panes {
		if !seen[paneID] {
			delete(s.panes, paneID)
		}
	}
}
