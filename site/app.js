// Status page: reads status.json from the repo's `data` branch.
//
// On GitHub Pages (https://<owner>.github.io/<repo>/) the owner and repo are
// taken from the URL. Overrides for local testing:
//   ?data=../data/status.json      read a local file
//   ?repo=owner/name               read another repo's data branch

// Filled in by the Pages deploy workflow from the VERSION file and the commit.
const APP_VERSION = "__APP_VERSION__";
const APP_COMMIT = "__APP_COMMIT__";

const params = new URLSearchParams(location.search);
const REFRESH_MS = 60_000;
const DAY_MS = 86_400_000;

const repoName = params.get("repo") || (location.hostname.endsWith("github.io")
  ? `${location.hostname.split(".")[0]}/${location.pathname.split("/").filter(Boolean)[0]}`
  : "");

function dataURL() {
  if (params.get("data")) return params.get("data");
  return `https://raw.githubusercontent.com/${repoName}/data/status.json?t=${Date.now()}`;
}

// ---------- helpers ----------
const $ = (sel) => document.querySelector(sel);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const plural = (n, word) => `${n} ${word}${n === 1 ? "" : "s"}`;

function ago(iso) {
  const s = Math.max(0, Math.round((Date.now() - new Date(iso)) / 1000));
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.round(s / 60)} min ago`;
  if (s < DAY_MS / 1000) return `${Math.round(s / 3600)} h ago`;
  return `${Math.round(s / 86400)} d ago`;
}

function duration(ms) {
  const m = Math.max(1, Math.round(ms / 60000));
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  if (h < 48) return m % 60 ? `${h} h ${m % 60} min` : `${h} h`;
  return `${Math.round(h / 24)} days`;
}

const fmtTime = (iso) => new Date(iso).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
const fmtDateTime = (iso) => new Date(iso).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
const fmtDay = (date) => new Date(`${date}T00:00:00Z`).toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" });
const fmtPct = (v) => (v < 0 ? "–" : `${v.toFixed(v === 100 ? 0 : 2)}%`);

// ---------- tooltip (any element with data-tip; first line is bold) ----------
const tip = $("#tooltip");
function showTip(text, x, y) {
  const [first, ...rest] = String(text).split("\n");
  tip.innerHTML = `<b>${esc(first)}</b>${rest.length ? "\n" + esc(rest.join("\n")) : ""}`;
  tip.hidden = false;
  const r = tip.getBoundingClientRect();
  const left = Math.min(window.innerWidth - r.width - 8, Math.max(8, x - r.width / 2));
  const top = y - r.height - 12 < 8 ? y + 16 : y - r.height - 12;
  tip.style.left = `${left}px`;
  tip.style.top = `${top}px`;
}
const hideTip = () => { tip.hidden = true; };
document.addEventListener("mousemove", (e) => {
  const el = e.target.closest?.("[data-tip]");
  if (el) showTip(el.dataset.tip, e.clientX, e.clientY);
  else if (!e.target.closest?.(".chart svg")) hideTip();
});
document.addEventListener("scroll", hideTip, { passive: true });

// ---------- state ----------
let data = null;
const openDetails = new Set(); // slugs whose details panel is open (survives refresh)
const charts = new Map();      // slug -> { pts, t0, max } for hover

// ---------- rendering ----------
function siteIncidents(slug) {
  return (data.incidents || []).filter((i) => i.slug === slug);
}

function dayClass(d, incidents) {
  if (d.uptime < 0) return "";
  const start = Date.parse(`${d.date}T00:00:00Z`);
  const end = start + DAY_MS;
  const hadOutage = incidents.some((i) => {
    const s = Date.parse(i.start);
    const e = i.end ? Date.parse(i.end) : Date.now();
    return s < end && e >= start;
  });
  if (hadOutage) return "down";
  if ((d.failed ?? (d.uptime < 100 ? 1 : 0)) > 0) return "warn"; // older data has no `failed`
  return "up";
}

function dayTip(d, incidents) {
  if (d.uptime < 0) return `${fmtDay(d.date)}\nNo data`;
  const lines = [fmtDay(d.date), `Uptime ${fmtPct(d.uptime)} · ${plural(d.checks, "check")}`];
  if (d.failed) lines.push(`${plural(d.failed, "failed check")}`);
  if (d.avg_ms) lines.push(`Avg response ${d.avg_ms} ms`);
  const start = Date.parse(`${d.date}T00:00:00Z`);
  for (const i of incidents) {
    const s = Date.parse(i.start);
    const e = i.end ? Date.parse(i.end) : Date.now();
    if (s < start + DAY_MS && e >= start) lines.push(`Outage: ${i.end ? duration(e - s) : "ongoing"} (${i.reason})`);
  }
  return lines.join("\n");
}

function checkTip(c) {
  const lines = [`${fmtDateTime(c.t)}`];
  if (c.ok) lines.push(`✓ Up · ${c.ms} ms${c.code ? ` · HTTP ${c.code}` : ""}`);
  else lines.push(`✗ Failed: ${c.err || (c.code ? `HTTP ${c.code}` : "error")}`);
  return lines.filter(Boolean).join("\n");
}

function statusInfo(s) {
  const failed = s.recent.filter((c) => !c.ok);
  if (s.status === "down") {
    return { cls: "down", label: "Down", note: `Down for ${duration(Date.now() - new Date(s.down_since))} · ${s.last_error || "no response"}`, failed };
  }
  if (s.status === "unknown") {
    return failed.length
      ? { cls: "warn", label: "Failing", note: `Last check failed: ${s.last_error}. One more failure marks it as down.`, failed }
      : { cls: "unknown", label: "Waiting for data", failed };
  }
  if (failed.length) {
    const last = failed[failed.length - 1];
    return {
      cls: "warn",
      label: "Operational",
      note: `${plural(failed.length, "failed check")} in the last 24h, most recently ${ago(last.t)} (${fmtTime(last.t)}: ${last.err || "error"}). Recovered on the next check.`,
      failed,
    };
  }
  return { cls: "up", label: "Operational", failed };
}

function timeline(s, end) {
  const t0 = end - DAY_MS;
  const ticks = s.recent
    .filter((c) => Date.parse(c.t) >= t0)
    .map((c) => {
      const left = ((Date.parse(c.t) - t0) / DAY_MS) * 100;
      return `<div class="tick ${c.ok ? "" : "fail"}" style="left:${left.toFixed(2)}%" data-tip="${esc(checkTip(c))}"></div>`;
    })
    .join("");
  return `
    <h3>Last 24 hours · every check</h3>
    <div class="timeline">${ticks}</div>
    <div class="axis muted"><span>24h ago</span><span>12h ago</span><span>Now</span></div>`;
}

function chart(s, end) {
  const t0 = end - DAY_MS;
  const pts = s.recent.filter((c) => c.ok && Date.parse(c.t) >= t0);
  const fails = s.recent.filter((c) => !c.ok && Date.parse(c.t) >= t0);
  if (!pts.length) return `<h3>Response time</h3><div class="chart"><p class="empty muted">No successful checks in the last 24h.</p></div>`;

  const W = 800, H = 80;
  const max = Math.max(...pts.map((c) => c.ms)) * 1.15 || 1;
  const x = (t) => ((Date.parse(t) - t0) / DAY_MS) * W;
  const y = (ms) => H - (ms / max) * (H - 6);
  charts.set(s.slug, { pts, t0, max, W, H });

  let shapes;
  if (pts.length === 1) {
    shapes = `<circle class="cursor-dot" cx="${x(pts[0].t).toFixed(1)}" cy="${y(pts[0].ms).toFixed(1)}" r="4"/>`;
  } else {
    const line = pts.map((c, i) => `${i ? "L" : "M"}${x(c.t).toFixed(1)},${y(c.ms).toFixed(1)}`).join("");
    const area = `${line}L${x(pts[pts.length - 1].t).toFixed(1)},${H}L${x(pts[0].t).toFixed(1)},${H}Z`;
    shapes = `<path class="area" d="${area}"/><path class="line" d="${line}" vector-effect="non-scaling-stroke"/>`;
  }
  const failMarks = fails.map((c) => `<rect class="failmark" x="${(x(c.t) - 2).toFixed(1)}" y="${H - 8}" width="4" height="8"/>`).join("");
  const avg = Math.round(pts.reduce((a, c) => a + c.ms, 0) / pts.length);
  const mid = Math.round(max / 1.15 / 2);

  return `
    <h3>Response time · last 24h</h3>
    <div class="chart" data-slug="${esc(s.slug)}">
      <svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="Response time, last 24 hours">
        <line class="grid" x1="0" x2="${W}" y1="${y(mid)}" y2="${y(mid)}" vector-effect="non-scaling-stroke"/>
        ${shapes}${failMarks}
        <line class="cursor" x1="0" x2="0" y1="0" y2="${H}" vector-effect="non-scaling-stroke" visibility="hidden"/>
        <circle class="cursor-dot hover" r="4" visibility="hidden"/>
      </svg>
      <div class="axis muted"><span>avg ${avg} ms · fastest ${Math.min(...pts.map((c) => c.ms))} ms · slowest ${Math.max(...pts.map((c) => c.ms))} ms</span><span>hover for details</span></div>
    </div>`;
}

function details(s, info, incidents) {
  const failRows = info.failed.slice().reverse().map((c) => `
    <tr><td class="num">${fmtDateTime(c.t)}</td><td class="err">${esc(c.err || "failed")}</td><td class="num">${c.code || "–"}</td><td class="num">${c.ms} ms</td></tr>`).join("");
  const incRows = incidents.map((i) => `
    <tr><td class="num">${fmtDateTime(i.start)}</td><td>${i.end ? duration(Date.parse(i.end) - Date.parse(i.start)) : '<span class="ongoing-label">ongoing</span>'}</td><td class="err">${esc(i.reason)}</td>
    <td>${i.issue && repoName ? `<a href="https://github.com/${esc(repoName)}/issues/${i.issue}" target="_blank" rel="noopener">#${i.issue}</a>` : "–"}</td></tr>`).join("");
  const okChecks = s.recent.filter((c) => c.ok);
  return `
    <div class="details" id="details-${esc(s.slug)}" ${openDetails.has(s.slug) ? "" : "hidden"}>
      <h3>Monitored URL</h3>
      <dl class="kv">
        <dt>URL</dt><dd><a href="${esc(s.url)}" target="_blank" rel="noopener">${esc(s.url)}</a></dd>
        <dt>Last check</dt><dd>${s.last_checked ? `${fmtDateTime(s.last_checked)} (${ago(s.last_checked)})` : "–"}</dd>
        <dt>Checks (24h)</dt><dd>${s.recent.length} total · ${okChecks.length} ok · ${info.failed.length} failed</dd>
      </dl>
      <h3>Failed checks · last 24h</h3>
      ${failRows ? `<table><thead><tr><th>Time</th><th>Reason</th><th>HTTP</th><th>Took</th></tr></thead><tbody>${failRows}</tbody></table>` : `<p class="muted">None 🎉</p>`}
      <h3>Outages</h3>
      ${incRows ? `<table><thead><tr><th>Started</th><th>Duration</th><th>Reason</th><th>Issue</th></tr></thead><tbody>${incRows}</tbody></table>` : `<p class="muted">No outages recorded.</p>`}
    </div>`;
}

function renderSite(s, end) {
  const incidents = siteIncidents(s.slug);
  const info = statusInfo(s);
  const bars = s.days.map((d) => `<div class="bar ${dayClass(d, incidents)}" data-tip="${esc(dayTip(d, incidents))}"></div>`).join("");
  const latency = s.status === "up" ? `${s.latency_ms} ms` : "";

  return `
    <article class="site ${s.status === "down" ? "is-down" : ""}">
      <div class="site-head">
        <span class="dot ${info.cls}"></span>
        <a class="name" href="${esc(s.url)}" target="_blank" rel="noopener">${esc(s.name)}</a>
        <span class="pill ${info.cls}">${esc(info.label)}</span>
        <span class="latency muted" data-tip="Response time of the latest check">${latency}</span>
      </div>
      ${info.note ? `<div class="note ${info.cls === "down" ? "down" : ""}">${esc(info.note)}</div>` : ""}

      ${timeline(s, end)}

      <h3>Last 90 days</h3>
      <div class="bars">${bars}</div>
      <div class="axis muted"><span>90 days ago</span><span>Today</span></div>

      <div class="uptime muted">
        <span data-tip="Share of successful checks">24h <b>${fmtPct(s.uptime["24h"])}</b></span>
        <span>7d <b>${fmtPct(s.uptime["7d"])}</b></span>
        <span>30d <b>${fmtPct(s.uptime["30d"])}</b></span>
        <span>90d <b>${fmtPct(s.uptime["90d"])}</b></span>
      </div>

      ${chart(s, end)}

      <button class="toggle" type="button" data-toggle="${esc(s.slug)}" aria-expanded="${openDetails.has(s.slug)}">
        ${openDetails.has(s.slug) ? "Hide details ▴" : "Show details ▾"}
      </button>
      ${details(s, info, incidents)}
    </article>`;
}

function renderStats(sites) {
  const up = sites.filter((s) => s.status === "up").length;
  const checks = sites.reduce((a, s) => a + s.recent.length, 0);
  const failed = sites.reduce((a, s) => a + s.recent.filter((c) => !c.ok).length, 0);
  const open = (data.incidents || []).filter((i) => !i.end).length;
  const okMs = sites.flatMap((s) => s.recent.filter((c) => c.ok).map((c) => c.ms));
  const avg = okMs.length ? Math.round(okMs.reduce((a, b) => a + b, 0) / okMs.length) : 0;
  return `
    <div class="stat ${up < sites.length ? "bad" : ""}"><b>${up}/${sites.length}</b><span>sites up</span></div>
    <div class="stat ${failed ? "warn" : ""}" data-tip="Failed checks across all sites in the last 24h\nA single failure does not count as an outage"><b>${failed}</b><span>failed checks (24h)</span></div>
    <div class="stat ${open ? "bad" : ""}"><b>${open}</b><span>open incidents</span></div>
    <div class="stat" data-tip="Average response time of successful checks, last 24h"><b>${avg ? `${avg} ms` : "–"}</b><span>avg response (24h)</span></div>`;
}

function renderIncidents(list) {
  if (!list.length) return `<li class="muted">No outages recorded. 🎉</li>`;
  return list.slice(0, 20).map((i) => {
    const status = i.end
      ? `Resolved · lasted ${duration(Date.parse(i.end) - Date.parse(i.start))}`
      : `<span class="ongoing-label">Ongoing · ${duration(Date.now() - Date.parse(i.start))} so far</span>`;
    const link = i.issue && repoName ? ` · <a href="https://github.com/${esc(repoName)}/issues/${i.issue}" target="_blank" rel="noopener">#${i.issue}</a>` : "";
    return `<li class="${i.end ? "" : "ongoing"}"><div class="title">${esc(i.site)} was down</div>
      <div class="muted">${fmtDateTime(i.start)} · ${esc(i.reason)}</div>
      <div class="muted">${status}${link}</div></li>`;
  }).join("");
}

// Tab icon + title follow the overall status, so an outage is visible in a background tab.
// (Browsers that use the SVG favicon pick this up; others keep the static green PNG.)
const FAVICON_COLORS = { up: ["#22c55e", "#15803d"], partial: ["#f59e0b", "#b45309"], down: ["#ef4444", "#b91c1c"] };
function updateTab(overall, downCount) {
  const [a, b] = FAVICON_COLORS[overall] || FAVICON_COLORS.up;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="${a}"/><stop offset="1" stop-color="${b}"/></linearGradient></defs><rect width="64" height="64" rx="15" fill="url(#g)"/><path d="M9 34h10l5-11 8 21 6-16 4 6h13" fill="none" stroke="#fff" stroke-width="5.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
  const link = document.getElementById("favicon-svg");
  if (link) link.href = `data:image/svg+xml,${encodeURIComponent(svg)}`;
  document.title = downCount ? `(${downCount} down) Uptime` : "Uptime";
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", a);
}

function render() {
  const end = Date.parse(data.generated_at);
  charts.clear();
  updateTab(data.overall, data.sites.filter((s) => s.status === "down").length);

  const banner = $("#banner");
  const down = data.sites.filter((s) => s.status === "down");
  banner.hidden = false;
  banner.className = `banner ${data.overall}`;
  banner.innerHTML = {
    up: "All systems operational",
    partial: `${esc(down.map((s) => s.name).join(", "))} ${down.length === 1 ? "is" : "are"} down`,
    down: "All systems are down",
  }[data.overall] || "Unknown";

  $("#stats").hidden = false;
  $("#stats").innerHTML = renderStats(data.sites);
  $("#updated").textContent = `Last checked ${ago(data.generated_at)} · ${fmtDateTime(data.generated_at)}`;
  $("#sites").innerHTML = data.sites.map((s) => renderSite(s, end)).join("");
  $("#incidents").innerHTML = renderIncidents(data.incidents || []);
}

// ---------- interactions ----------
document.addEventListener("click", (e) => {
  const btn = e.target.closest("[data-toggle]");
  if (!btn) return;
  const slug = btn.dataset.toggle;
  const panel = document.getElementById(`details-${slug}`);
  const open = panel.hidden;
  panel.hidden = !open;
  btn.setAttribute("aria-expanded", open);
  btn.textContent = open ? "Hide details ▴" : "Show details ▾";
  open ? openDetails.add(slug) : openDetails.delete(slug);
});

// Response-time chart hover: snap to the nearest check.
document.addEventListener("mousemove", (e) => {
  const wrap = e.target.closest?.(".chart[data-slug]");
  document.querySelectorAll(".chart line.cursor, .chart circle.hover").forEach((el) => {
    if (!wrap || !wrap.contains(el)) el.setAttribute("visibility", "hidden");
  });
  if (!wrap) return;
  const c = charts.get(wrap.dataset.slug);
  const svg = wrap.querySelector("svg");
  if (!c || !svg) return;
  const r = svg.getBoundingClientRect();
  const t = c.t0 + ((e.clientX - r.left) / r.width) * DAY_MS;
  let best = c.pts[0];
  for (const p of c.pts) if (Math.abs(Date.parse(p.t) - t) < Math.abs(Date.parse(best.t) - t)) best = p;
  const px = ((Date.parse(best.t) - c.t0) / DAY_MS) * c.W;
  const py = c.H - (best.ms / c.max) * (c.H - 6);
  const line = svg.querySelector("line.cursor");
  const dot = svg.querySelector("circle.hover");
  line.setAttribute("x1", px); line.setAttribute("x2", px); line.setAttribute("visibility", "visible");
  dot.setAttribute("cx", px); dot.setAttribute("cy", py); dot.setAttribute("visibility", "visible");
  showTip(checkTip(best), r.left + (px / c.W) * r.width, r.top + (py / c.H) * r.height);
});

// ---------- loading ----------
async function load() {
  const btn = $("#refresh");
  btn.classList.add("spinning");
  try {
    const res = await fetch(dataURL(), { cache: "no-store" });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    data = await res.json();
    render();
  } catch (err) {
    $("#updated").textContent = `Could not load status data (${err.message}). The first check may not have run yet.`;
  } finally {
    btn.classList.remove("spinning");
  }
}

// Version label in the footer (shows "dev" when running locally, unstamped).
(function showVersion() {
  const stamped = !APP_VERSION.startsWith("__");
  const el = $("#version");
  const repoURL = repoName ? `https://github.com/${repoName}` : "";
  if (!stamped) { el.textContent = "Uptime · dev build"; return; }
  const commit = !APP_COMMIT.startsWith("__") && repoURL
    ? ` · <a href="${repoURL}/commit/${esc(APP_COMMIT)}" target="_blank" rel="noopener" title="Deployed commit">${esc(APP_COMMIT.slice(0, 7))}</a>`
    : "";
  const ver = repoURL
    ? `<a href="${repoURL}" target="_blank" rel="noopener">Uptime v${esc(APP_VERSION)}</a>`
    : `Uptime v${esc(APP_VERSION)}`;
  el.innerHTML = ver + commit;
})();

$("#refresh").addEventListener("click", load);
load();
setInterval(load, REFRESH_MS);
// keep "x min ago" labels fresh between data reloads
setInterval(() => { if (data) $("#updated").textContent = `Last checked ${ago(data.generated_at)} · ${fmtDateTime(data.generated_at)}`; }, 15_000);
