// Package monitor holds the up/down state machine and the data files kept on the data branch.
package monitor

import (
	"time"

	"github.com/dbasdanis/uptime/internal/check"
)

const (
	StatusUnknown = "unknown"
	StatusUp      = "up"
	StatusDown    = "down"
)

// SiteState is what we remember about a site between runs.
type SiteState struct {
	Status           string     `json:"status"`
	ConsecutiveFails int        `json:"consecutive_fails"`
	FirstFailAt      *time.Time `json:"first_fail_at,omitempty"`
	DownSince        *time.Time `json:"down_since,omitempty"`
	LastChecked      time.Time  `json:"last_checked"`
	LastError        string     `json:"last_error,omitempty"`
	LastLatencyMS    int64      `json:"last_latency_ms"`
	IssueNumber      int        `json:"issue_number,omitempty"`
}

// State is the whole state.json file, keyed by site slug.
type State struct {
	Sites map[string]*SiteState `json:"sites"`
}

func (s *State) Get(slug string) *SiteState {
	if s.Sites == nil {
		s.Sites = map[string]*SiteState{}
	}
	st, ok := s.Sites[slug]
	if !ok {
		st = &SiteState{Status: StatusUnknown}
		s.Sites[slug] = st
	}
	return st
}

type EventKind int

const (
	NoEvent EventKind = iota
	WentDown
	Recovered
)

// Event is a status change that should trigger notifications.
type Event struct {
	Kind     EventKind
	Result   check.Result
	State    *SiteState
	Downtime time.Duration // only for Recovered
}

// Apply feeds one check result into the site's state and reports a status change, if any.
// A site goes DOWN only after `threshold` consecutive failures, and comes back UP on the
// first success. Repeated failures while already down produce no new event.
func Apply(st *SiteState, r check.Result, threshold int) Event {
	st.LastChecked = r.At
	st.LastLatencyMS = r.LatencyMS

	if r.OK {
		wasDown := st.Status == StatusDown
		var downtime time.Duration
		if wasDown && st.DownSince != nil {
			downtime = r.At.Sub(*st.DownSince)
		}
		st.Status = StatusUp
		st.ConsecutiveFails = 0
		st.FirstFailAt = nil
		st.DownSince = nil
		st.LastError = ""
		if wasDown {
			return Event{Kind: Recovered, Result: r, State: st, Downtime: downtime}
		}
		return Event{}
	}

	st.ConsecutiveFails++
	st.LastError = r.Error
	if st.FirstFailAt == nil {
		at := r.At
		st.FirstFailAt = &at
	}
	if st.Status != StatusDown && st.ConsecutiveFails >= threshold {
		st.Status = StatusDown
		since := *st.FirstFailAt
		st.DownSince = &since
		return Event{Kind: WentDown, Result: r, State: st}
	}
	return Event{}
}
