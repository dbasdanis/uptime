package monitor

import (
	"testing"
	"time"

	"github.com/dbasdanis/uptime/internal/check"
)

func res(ok bool, at time.Time) check.Result {
	r := check.Result{OK: ok, At: at}
	if !ok {
		r.Error = "HTTP 502 (expected 200)"
	}
	return r
}

func TestApplyTransitions(t *testing.T) {
	t0 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	step := 5 * time.Minute
	st := &SiteState{Status: StatusUnknown}

	steps := []struct {
		ok   bool
		want EventKind
		stat string
	}{
		{true, NoEvent, StatusUp},
		{false, NoEvent, StatusUp},    // 1st failure: below threshold
		{false, WentDown, StatusDown}, // 2nd failure: alert
		{false, NoEvent, StatusDown},  // still down: no spam
		{true, Recovered, StatusUp},   // back up
		{true, NoEvent, StatusUp},
	}
	var last Event
	for i, s := range steps {
		last = Apply(st, res(s.ok, t0.Add(time.Duration(i)*step)), 2)
		if last.Kind != s.want || st.Status != s.stat {
			t.Fatalf("step %d: got event %v status %s, want %v %s", i, last.Kind, st.Status, s.want, s.stat)
		}
		if i == 2 && !st.DownSince.Equal(t0.Add(step)) {
			t.Fatalf("down_since should be the first failure, got %v", st.DownSince)
		}
		if i == 4 && last.Downtime != 3*step {
			t.Fatalf("downtime = %v, want %v", last.Downtime, 3*step)
		}
	}
}

func TestSingleBlipDoesNotAlert(t *testing.T) {
	t0 := time.Now()
	st := &SiteState{Status: StatusUp}
	if ev := Apply(st, res(false, t0), 2); ev.Kind != NoEvent {
		t.Fatal("one failure should not alert")
	}
	if ev := Apply(st, res(true, t0.Add(time.Minute)), 2); ev.Kind != NoEvent {
		t.Fatal("recovering from a blip should not alert")
	}
	if st.ConsecutiveFails != 0 || st.FirstFailAt != nil {
		t.Fatal("failure counters should reset")
	}
}
