<img src="site/icon-192.png" alt="" width="72" height="72" align="right">

# uptime

A free uptime monitor and status page that runs entirely on GitHub: no server, no cost.

**📊 Live status page: https://dbasdanis.github.io/uptime/**

- **Checks** every site in [`sites.yml`](sites.yml) every ~5 minutes with GitHub Actions
- **Alerts** by Gmail email and a GitHub issue when a site goes down, and again when it recovers
- **Status page** on GitHub Pages with 90-day uptime bars, uptime %, response-time chart and incident history

```
sites.yml ──▶ GitHub Actions (cron */5) ──▶ Go checker
                                              │
             ┌────────────────────────────────┼──────────────────┐
             ▼                                ▼                  ▼
   data branch (JSON)                 Gmail alert          GitHub issue
             │                       (on change only)      (open / close)
             ▼
   Status page on GitHub Pages
```

## Setup

1. **Create a public repo** and push this code to `main`. It must be public: Actions minutes are
   unlimited and Pages is free only for public repos.
2. **Gmail app password**
   - Turn on 2-Step Verification on your Google account.
   - Google Account → Security → *App passwords* → create one called `uptime-monitor`.
3. **Repo secrets** (Settings → Secrets and variables → Actions → New repository secret):
   - `GMAIL_USER`: your Gmail address
   - `GMAIL_APP_PASSWORD`: the 16-character app password
4. **Pages**: Settings → Pages → Source: **GitHub Actions**.
5. **Run it**: Actions → *Monitor* → *Run workflow*. This creates the `data` branch.
   Then Actions → *Deploy status page* → *Run workflow*.
6. Open `https://<your-username>.github.io/<repo>/`.

After that, the schedule runs on its own. Edit `sites.yml` and push to add or remove sites.

## How it decides a site is down

- Each run sends a `GET` to every URL concurrently. A check fails on a timeout, a connection error, a
  status other than `expected_status`, or a missing `keyword`.
- A site becomes **DOWN** after `failure_threshold` (default 2) failed checks in a row, so one
  network blip doesn't wake you up. It becomes **UP** again on the first successful check.
- Alerts are sent only on these transitions: one email and issue when a site goes down, one email
  and closing comment when it recovers.

Expect to hear about an outage roughly 10–25 minutes after it starts. GitHub's 5-minute schedule
is a minimum, and runs are often delayed.

## Data

The `data` branch holds JSON written by the checker:

| File | Contents |
|---|---|
| `state.json` | Current status per site, failure counter, open issue number |
| `history/<site>.json` | Raw checks for 24h, daily rollups for 90 days |
| `incidents.json` | Last 100 outages |
| `status.json` | Summary the status page reads |

Every run replaces the branch with a single commit, so it never grows into thousands of commits.

## Run locally

```bash
go test ./...
go run ./cmd/checker -dry-run          # writes ./data, logs alerts instead of sending
```

To preview the status page against local data, serve the repo root and open
`http://localhost:8000/site/?data=../data/status.json`:

```bash
python3 -m http.server 8000
```

To send a real test email locally, set `GMAIL_USER` and `GMAIL_APP_PASSWORD`, drop `-dry-run`, and
point a site at a URL that fails, such as `https://httpstat.us/500`.

## Limits

- Only public URLs can be checked, and the list of monitored sites is public.
- Checks run every 5 minutes at best. For 1-minute checks you need an always-on server.
- GitHub disables scheduled workflows in public repos after 60 days without activity. The push to
  the `data` branch on every run should count as activity. If the schedule ever stops, re-enable it
  under the Actions tab.
