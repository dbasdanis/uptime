package monitor

import (
	"time"

	"github.com/dbasdanis/uptime/internal/check"
)

const (
	keepChecks = 24 * time.Hour // raw checks kept for the response-time chart
	keepDays   = 90             // daily rollups kept for the uptime bars
)

// Check is one stored check result.
type Check struct {
	T    time.Time `json:"t"`
	OK   bool      `json:"ok"`
	MS   int64     `json:"ms"`
	Code int       `json:"code,omitempty"`
	Err  string    `json:"err,omitempty"`
}

// Day is a daily rollup (UTC).
type Day struct {
	Date  string `json:"date"` // YYYY-MM-DD
	Total int    `json:"total"`
	Up    int    `json:"up"`
	SumMS int64  `json:"sum_ms"`
}

// History is history/<slug>.json.
type History struct {
	Checks []Check `json:"checks"`
	Days   []Day   `json:"days"`
}

// Add records a result, updates today's rollup and drops data past retention.
func (h *History) Add(r check.Result) {
	h.Checks = append(h.Checks, Check{T: r.At, OK: r.OK, MS: r.LatencyMS, Code: r.Status, Err: r.Error})
	cutoff := r.At.Add(-keepChecks)
	i := 0
	for i < len(h.Checks) && h.Checks[i].T.Before(cutoff) {
		i++
	}
	h.Checks = h.Checks[i:]

	date := r.At.UTC().Format("2006-01-02")
	if n := len(h.Days); n == 0 || h.Days[n-1].Date != date {
		h.Days = append(h.Days, Day{Date: date})
	}
	d := &h.Days[len(h.Days)-1]
	d.Total++
	if r.OK {
		d.Up++
		d.SumMS += r.LatencyMS
	}
	if len(h.Days) > keepDays {
		h.Days = h.Days[len(h.Days)-keepDays:]
	}
}

// Uptime24h is the percentage of successful checks in the stored raw checks, or -1 if none.
func (h *History) Uptime24h() float64 {
	if len(h.Checks) == 0 {
		return -1
	}
	up := 0
	for _, c := range h.Checks {
		if c.OK {
			up++
		}
	}
	return pct(up, len(h.Checks))
}

// UptimeDays is the uptime over the last n days (including today), or -1 if no data.
func (h *History) UptimeDays(n int, now time.Time) float64 {
	from := now.UTC().AddDate(0, 0, -(n - 1)).Format("2006-01-02")
	total, up := 0, 0
	for _, d := range h.Days {
		if d.Date >= from {
			total += d.Total
			up += d.Up
		}
	}
	if total == 0 {
		return -1
	}
	return pct(up, total)
}

func pct(a, b int) float64 {
	v := float64(a) / float64(b) * 100
	return float64(int(v*100+0.5)) / 100 // two decimals
}
