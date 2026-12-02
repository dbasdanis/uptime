package monitor

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/dbasdanis/uptime/internal/config"
)

const maxIncidents = 100

// Incident is one outage, as listed on the status page.
type Incident struct {
	Site   string     `json:"site"`
	Slug   string     `json:"slug"`
	Start  time.Time  `json:"start"`
	End    *time.Time `json:"end,omitempty"`
	Reason string     `json:"reason"`
	Issue  int        `json:"issue,omitempty"`
}

// Store reads and writes the JSON files in the data directory:
//
//	state.json          per-site status between runs
//	incidents.json      recent outages (newest first)
//	history/<slug>.json raw checks (24h) + daily rollups (90d)
//	status.json         summary the status page reads
type Store struct{ Dir string }

func (s Store) LoadState() (*State, error) {
	var st State
	err := s.read("state.json", &st)
	if st.Sites == nil {
		st.Sites = map[string]*SiteState{}
	}
	return &st, err
}

func (s Store) SaveState(st *State) error { return s.write("state.json", st) }

func (s Store) LoadIncidents() ([]Incident, error) {
	var inc []Incident
	return inc, s.read("incidents.json", &inc)
}

func (s Store) SaveIncidents(inc []Incident) error {
	if len(inc) > maxIncidents {
		inc = inc[:maxIncidents]
	}
	if inc == nil {
		inc = []Incident{}
	}
	return s.write("incidents.json", inc)
}

func (s Store) LoadHistory(slug string) (*History, error) {
	var h History
	return &h, s.read(filepath.Join("history", slug+".json"), &h)
}

func (s Store) SaveHistory(slug string, h *History) error {
	return s.write(filepath.Join("history", slug+".json"), h)
}

// read decodes a JSON file; a missing file is not an error (first run).
func (s Store) read(name string, v any) error {
	raw, err := os.ReadFile(filepath.Join(s.Dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

func (s Store) write(name string, v any) error {
	path := filepath.Join(s.Dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ---- status.json (what the status page reads) ----

type Summary struct {
	GeneratedAt time.Time     `json:"generated_at"`
	Overall     string        `json:"overall"` // "up", "partial", "down"
	Sites       []SiteSummary `json:"sites"`
	Incidents   []Incident    `json:"incidents"`
}

type SiteSummary struct {
	Name        string             `json:"name"`
	Slug        string             `json:"slug"`
	URL         string             `json:"url"`
	Status      string             `json:"status"`
	LastChecked time.Time          `json:"last_checked"`
	LastError   string             `json:"last_error,omitempty"`
	LatencyMS   int64              `json:"latency_ms"`
	DownSince   *time.Time         `json:"down_since,omitempty"`
	Uptime      map[string]float64 `json:"uptime"` // "24h","7d","30d","90d"; -1 = no data
	Days        []DaySummary       `json:"days"`   // oldest → newest, always 90 entries
	Recent      []Check            `json:"recent"` // last 24h raw checks, incl. failure reasons
}

type DaySummary struct {
	Date   string  `json:"date"`
	Uptime float64 `json:"uptime"` // -1 = no data
	AvgMS  int64   `json:"avg_ms"`
	Checks int     `json:"checks"`
	Failed int     `json:"failed"`
}

func BuildSummary(now time.Time, sites []config.Site, st *State, hist map[string]*History, inc []Incident) Summary {
	sum := Summary{GeneratedAt: now, Incidents: inc}
	if sum.Incidents == nil {
		sum.Incidents = []Incident{}
	}
	down := 0
	for _, site := range sites {
		slug := site.Slug()
		ss := st.Get(slug)
		h := hist[slug]
		if h == nil {
			h = &History{}
		}
		if ss.Status == StatusDown {
			down++
		}
		recent := h.Checks
		if recent == nil {
			recent = []Check{}
		}
		sum.Sites = append(sum.Sites, SiteSummary{
			Name:        site.Name,
			Slug:        slug,
			URL:         site.URL,
			Status:      ss.Status,
			LastChecked: ss.LastChecked,
			LastError:   ss.LastError,
			LatencyMS:   ss.LastLatencyMS,
			DownSince:   ss.DownSince,
			Uptime: map[string]float64{
				"24h": h.Uptime24h(),
				"7d":  h.UptimeDays(7, now),
				"30d": h.UptimeDays(30, now),
				"90d": h.UptimeDays(90, now),
			},
			Days:   dayBars(h, now),
			Recent: recent,
		})
	}
	switch {
	case down == 0:
		sum.Overall = StatusUp
	case down == len(sites):
		sum.Overall = StatusDown
	default:
		sum.Overall = "partial"
	}
	return sum
}

func dayBars(h *History, now time.Time) []DaySummary {
	byDate := map[string]Day{}
	for _, d := range h.Days {
		byDate[d.Date] = d
	}
	out := make([]DaySummary, 0, keepDays)
	for i := keepDays - 1; i >= 0; i-- {
		date := now.UTC().AddDate(0, 0, -i).Format("2006-01-02")
		ds := DaySummary{Date: date, Uptime: -1}
		if d, ok := byDate[date]; ok && d.Total > 0 {
			ds.Uptime = pct(d.Up, d.Total)
			ds.Checks = d.Total
			ds.Failed = d.Total - d.Up
			if d.Up > 0 {
				ds.AvgMS = d.SumMS / int64(d.Up)
			}
		}
		out = append(out, ds)
	}
	return out
}

func (s Store) SaveSummary(sum Summary) error { return s.write("status.json", sum) }
