<img src="site/icon-192.png" alt="Uptime logo" width="72" height="72" align="right">

# Uptime

A free uptime monitor and status page that runs entirely on GitHub: no server, no cost.

**📊 Live status page: https://dbasdanis.github.io/uptime/**

- **Checks** every site in [`sites.yml`](sites.yml) every 5 minutes with GitHub Actions
- **Alerts** by Gmail email and a GitHub issue when a site goes down, and again when it recovers
- **Status page** on GitHub Pages: every check of the last 24h, 90-day history, uptime %,
  response times and incidents, with hover details

```
cron-job.org (every 5 min) ──▶ GitHub Actions "Monitor" ──▶ Go checker
                                                              │
             ┌────────────────────────────────────────────────┼──────────────────┐
             ▼                                                ▼                  ▼
   data branch (JSON)                                 Gmail alert          GitHub issue
             │                                       (on change only)      (open / close)
             ▼
   Status page on GitHub Pages
```

## Monitored sites

| Site | URL checked | Notes |
|---|---|---|
| MenuClick | https://menuclick.gr | |
| EasyFix Studio | https://easyfix-web.pages.dev | Checked through its Cloudflare Pages address and must contain "Software Studio". See [Sites behind Cloudflare](#sites-behind-cloudflare). |
| Pet Hotel Larissa | https://pethotellarissa.gr | Redirects to `www.pethotellarissa.gr/el` |

To add or remove a site, edit [`sites.yml`](sites.yml) and push. The push starts a check right
away, so you don't have to wait for the next scheduled one.

## The status page

- **Banner and summary**: overall status, sites up, failed checks in the last 24h, open incidents,
  average response time.
- **Last 24 hours, every check**: one tick per check. Failed checks are red, even if the site
  recovered on the next check. Hover a tick for the time, response time and error.
- **Last 90 days**: green means every check passed, amber means some checks failed but the site
  was never marked down, red means an outage. Hover for that day's numbers.
- **Response-time chart**: hover to see each check. Failed checks are marked in red along the bottom.
- **Show details**: per-site table of failed checks and outages, with links to their GitHub issues.
- **Browser tab**: the favicon turns amber or red and the title shows "(1 down) Uptime" when a site
  is down, so you notice it in a background tab. Works in Chrome, Edge and Firefox; Safari may keep
  the static icon.
- **Footer**: the deployed version and commit, for example `Uptime v1.0.0 · 9e46355`.

The page reads `status.json` from `raw.githubusercontent.com`, which caches files for up to 5
minutes. A new check can take up to ~5 minutes to show, even after a refresh.

## Setup

1. **Create a public repo** and push this code to `main`. It must be public: Actions minutes are
   unlimited and Pages is free only for public repos.
2. **Gmail app password**
   - Turn on 2-Step Verification on your Google account.
   - Google Account → Security → *App passwords* → create one called `uptime-monitor`.
3. **Repo secrets** (Settings → Secrets and variables → Actions → New repository secret):
   - `GMAIL_USER`: your Gmail address
   - `GMAIL_APP_PASSWORD`: the 16-character app password

   Without these, alerts are only GitHub issues and the logs show a warning.
4. **Pages**: Settings → Pages → Source: **GitHub Actions**.
5. **First run**: Actions → *Monitor* → *Run workflow*. This creates the `data` branch.
   Then Actions → *Deploy status page* → *Run workflow*.
6. **5-minute timer**: set up the external trigger below.
7. Open `https://<your-username>.github.io/<repo>/`.

### 5-minute timer (cron-job.org)

GitHub's own `schedule` trigger is unreliable for frequent jobs. On this repo it fired only twice
in the first two days instead of every 5 minutes. A free external timer calls GitHub's "Run
workflow" API every 5 minutes instead. The workflow's `schedule` stays as a backup.

1. **Token**: GitHub → Settings → Developer settings → Personal access tokens → **Fine-grained
   tokens** → Generate new token.
   - Repository access: **Only select repositories** → this repo
   - Repository permissions → **Actions: Read and write** (nothing else)
   - Expiration: 1 year. Set a reminder: checks stop when it expires.
2. **cron-job.org** → Create cronjob:
   - URL: `https://api.github.com/repos/<owner>/<repo>/actions/workflows/monitor.yml/dispatches`
   - Schedule: every 5 minutes
   - Advanced → Method `POST`, body `{"ref":"main"}`, headers:

     | Key | Value |
     |---|---|
     | `Authorization` | `Bearer <token>` |
     | `Accept` | `application/vnd.github+json` |
     | `X-GitHub-Api-Version` | `2022-11-28` |
     | `Content-Type` | `application/json` |

   - Turn on failure notifications, so you hear about it if the token expires.
3. **Test run** should return `204 No Content`, and a *Monitor* run appears under Actions.

Runs started this way show as **workflow_dispatch** in the Actions tab; GitHub's own timer shows as
**schedule**.

## How it decides a site is down

- Each run sends a `GET` to every URL concurrently. A check fails on a timeout, a connection error, a
  status other than `expected_status`, or a missing `keyword`.
- A site becomes **DOWN** after `failure_threshold` (default 2) failed checks in a row, so one
  network blip doesn't wake you up. It becomes **UP** again on the first successful check.
- Alerts are sent only on these transitions: one email and issue when a site goes down, one email
  and closing comment when it recovers.

With checks every 5 minutes and a threshold of 2, expect an alert roughly 5–10 minutes after an
outage starts.

## Sites behind Cloudflare

GitHub Actions runs on Microsoft Azure servers. Cloudflare's **Bot Fight Mode** challenges requests
from data centres, so a site behind it returns **HTTP 403** to the checker even when it works fine
for visitors.

- To confirm: Cloudflare → the domain → Security → Analytics → **Events**. A blocked check shows
  User agent `uptime-monitor/1.0` and ASN `AS8075 Microsoft`, and its *Service* field shows what
  blocked it.
- On the free plan, Bot Fight Mode can't be bypassed with a WAF rule. Either turn it off for that
  domain, or check the site's origin address (for example its `*.pages.dev` URL) with a `keyword`,
  as `sites.yml` does for EasyFix Studio.
- Checking the origin catches failures of the site and its deploys, but not problems with the
  domain itself (DNS, SSL or Cloudflare settings).

## Versions and releases

The version lives in [`VERSION`](VERSION). The Pages deploy stamps it and the commit into the page
footer. To release:

```bash
echo 1.1.0 > VERSION
git commit -am "Release v1.1.0"
git tag -a v1.1.0 -m "Uptime v1.1.0"
git push origin main v1.1.0
```

Locally the footer shows "Uptime · dev build", because stamping only happens on deploy.

## Logo and icons

The logo is [`site/favicon.svg`](site/favicon.svg): a green rounded square with a white pulse line.
All other icons are rendered from it.

| File | Used by |
|---|---|
| `favicon.svg` | Chrome, Edge, Firefox tabs |
| `favicon-16x16.png`, `favicon-32x32.png`, `favicon.ico` | Safari and older browsers |
| `apple-touch-icon.png` (180×180) | Safari favourites, iOS "Add to Home Screen" |
| `icon-192.png`, `icon-512.png`, `icon-maskable-512.png` + `site.webmanifest` | Chrome "Install app", Android |

The tab favicon's colour changes with status at runtime (see `updateTab` in `site/app.js`).

## Data

The `data` branch holds JSON written by the checker:

| File | Contents |
|---|---|
| `state.json` | Current status per site, failure counter, open issue number |
| `history/<site>.json` | Raw checks for 24h (with errors), daily rollups for 90 days |
| `incidents.json` | Last 100 outages |
| `status.json` | Summary the status page reads |

Every run replaces the branch with a single commit, so it never grows into thousands of commits.

## Run locally

```bash
go test ./...
go run ./cmd/checker -dry-run          # writes ./data, logs alerts instead of sending
```

To preview the status page, serve the repo root:

```bash
python3 -m http.server 8000
```

Then open either of these:
- `http://localhost:8000/site/?data=../data/status.json` for local data
- `http://localhost:8000/site/?repo=dbasdanis/uptime` for the live data

To send a real test email locally, set `GMAIL_USER` and `GMAIL_APP_PASSWORD`, drop `-dry-run`, and
point a site at a URL that fails, such as `https://httpstat.us/500`.

## Limits

- Only public URLs can be checked, and the list of monitored sites is public.
- Checks run every 5 minutes at best. For 1-minute checks you need an always-on server.
- The page can lag the latest check by up to ~5 minutes because of GitHub's file cache.
- Pages caches the page itself for 10 minutes. After a deploy, hard-refresh (Cmd+Shift+R) to see it.
