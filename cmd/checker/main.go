// Command checker runs one round of uptime checks, updates the data files,
// sends alerts on status changes and exits. It is meant to run from a
// scheduled GitHub Actions workflow, but works locally too:
//
//	go run ./cmd/checker -dry-run
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/dbasdanis/uptime/internal/check"
	"github.com/dbasdanis/uptime/internal/config"
	"github.com/dbasdanis/uptime/internal/monitor"
	"github.com/dbasdanis/uptime/internal/notify"
)

func main() {
	cfgPath := flag.String("config", "sites.yml", "path to the sites config")
	dataDir := flag.String("data", "data", "directory holding state and history JSON")
	dryRun := flag.Bool("dry-run", false, "log alerts instead of sending email or opening issues")
	flag.Parse()
	log.SetFlags(0)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	store := monitor.Store{Dir: *dataDir}

	state, err := store.LoadState()
	if err != nil {
		log.Fatalf("load state: %v", err)
	}
	incidents, err := store.LoadIncidents()
	if err != nil {
		log.Fatalf("load incidents: %v", err)
	}

	email, gh := setupNotifiers(cfg, *dryRun)

	results := check.RunAll(context.Background(), cfg.Sites)
	now := time.Now().UTC()
	histories := map[string]*monitor.History{}

	for _, r := range results {
		slug := r.Site.Slug()
		h, err := store.LoadHistory(slug)
		if err != nil {
			log.Fatalf("load history %s: %v", slug, err)
		}
		h.Add(r)
		histories[slug] = h
		if err := store.SaveHistory(slug, h); err != nil {
			log.Fatalf("save history %s: %v", slug, err)
		}

		st := state.Get(slug)
		ev := monitor.Apply(st, r, cfg.Settings.FailureThreshold)
		logResult(r, st)

		switch ev.Kind {
		case monitor.WentDown:
			incidents = onDown(ev, email, gh, incidents, *dryRun)
		case monitor.Recovered:
			incidents = onRecovered(ev, email, gh, incidents, *dryRun)
		}
	}

	if err := store.SaveState(state); err != nil {
		log.Fatalf("save state: %v", err)
	}
	if err := store.SaveIncidents(incidents); err != nil {
		log.Fatalf("save incidents: %v", err)
	}
	if err := store.SaveSummary(monitor.BuildSummary(now, cfg.Sites, state, histories, incidents)); err != nil {
		log.Fatalf("save summary: %v", err)
	}
}

func setupNotifiers(cfg *config.Config, dryRun bool) (*notify.Email, *notify.GitHub) {
	var email *notify.Email
	if cfg.Notify.Email.Enabled {
		user, pass := os.Getenv("GMAIL_USER"), os.Getenv("GMAIL_APP_PASSWORD")
		if user != "" && pass != "" {
			email = &notify.Email{User: user, AppPassword: strings.ReplaceAll(pass, " ", ""), To: cfg.Notify.Email.To}
		} else if !dryRun {
			log.Println("warning: email enabled but GMAIL_USER / GMAIL_APP_PASSWORD not set; skipping email")
		}
	}
	var gh *notify.GitHub
	if cfg.Notify.GitHubIssues.Enabled {
		token, repo := os.Getenv("GITHUB_TOKEN"), os.Getenv("GITHUB_REPOSITORY")
		if token != "" && repo != "" {
			assignee := cfg.Notify.GitHubIssues.Assignee
			if assignee == "" {
				assignee = os.Getenv("GITHUB_REPOSITORY_OWNER")
			}
			gh = &notify.GitHub{Token: token, Repo: repo, Assignee: assignee}
		} else if !dryRun {
			log.Println("warning: github_issues enabled but GITHUB_TOKEN / GITHUB_REPOSITORY not set; skipping issues")
		}
	}
	return email, gh
}

func onDown(ev monitor.Event, email *notify.Email, gh *notify.GitHub, inc []monitor.Incident, dryRun bool) []monitor.Incident {
	site := ev.Result.Site
	subject := fmt.Sprintf("[uptime] 🔴 %s is DOWN", site.Name)
	body := fmt.Sprintf("%s is down.\n\nURL:    %s\nReason: %s\nSince:  %s\nFailed checks in a row: %d\n",
		site.Name, site.URL, ev.Result.Error, ev.State.DownSince.Format(time.RFC1123), ev.State.ConsecutiveFails)
	log.Printf("ALERT: %s", subject)

	incident := monitor.Incident{Site: site.Name, Slug: site.Slug(), Start: *ev.State.DownSince, Reason: ev.Result.Error}
	if !dryRun {
		if gh != nil {
			n, err := gh.OpenIssue(fmt.Sprintf("🔴 %s is down", site.Name), body)
			if err != nil {
				log.Printf("error: %v", err)
			} else {
				ev.State.IssueNumber = n
				incident.Issue = n
				body += fmt.Sprintf("\nIncident: https://github.com/%s/issues/%d\n", gh.Repo, n)
			}
		}
		if email != nil {
			if err := email.Send(subject, body); err != nil {
				log.Printf("error: %v", err)
			}
		}
	}
	return append([]monitor.Incident{incident}, inc...) // newest first
}

func onRecovered(ev monitor.Event, email *notify.Email, gh *notify.GitHub, inc []monitor.Incident, dryRun bool) []monitor.Incident {
	site := ev.Result.Site
	dur := humanDuration(ev.Downtime)
	subject := fmt.Sprintf("[uptime] ✅ %s is back up (down %s)", site.Name, dur)
	body := fmt.Sprintf("%s is back up after %s.\n\nURL: %s\nResponse time: %d ms\n", site.Name, dur, site.URL, ev.Result.LatencyMS)
	log.Printf("ALERT: %s", subject)

	if !dryRun {
		if gh != nil && ev.State.IssueNumber != 0 {
			if err := gh.CloseIssue(ev.State.IssueNumber, "✅ "+body); err != nil {
				log.Printf("error: %v", err)
			}
		}
		if email != nil {
			if err := email.Send(subject, body); err != nil {
				log.Printf("error: %v", err)
			}
		}
	}
	ev.State.IssueNumber = 0

	end := ev.Result.At
	for i := range inc {
		if inc[i].Slug == site.Slug() && inc[i].End == nil {
			inc[i].End = &end
			break
		}
	}
	return inc
}

// humanDuration formats a downtime as "under 1 min", "23 min" or "1 h 5 min".
func humanDuration(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	switch {
	case m < 1:
		return "under 1 min"
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	default:
		return fmt.Sprintf("%d h %d min", m/60, m%60)
	}
}

func logResult(r check.Result, st *monitor.SiteState) {
	mark := "✓"
	detail := fmt.Sprintf("%d ms", r.LatencyMS)
	if !r.OK {
		mark = "✗"
		detail = fmt.Sprintf("%s (fail %d)", r.Error, st.ConsecutiveFails)
	}
	log.Printf("%s %-20s %-6s %s", mark, r.Site.Name, st.Status, detail)
}
