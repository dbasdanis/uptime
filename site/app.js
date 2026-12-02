// Status page: reads status.json from the repo's `data` branch.
//
// On GitHub Pages (https://<owner>.github.io/<repo>/) the owner and repo are
// taken from the URL. Overrides for local testing:
//   ?data=../data/status.json      read a local file
//   ?repo=owner/name               read another repo's data branch

const params = new URLSearchParams(location.search);

function dataURL() {
  if (params.get("data")) return params.get("data");
  let repo = params.get("repo");
  if (!repo) {
    const owner = location.hostname.split(".")[0];
    const name = location.pathname.split("/").filter(Boolean)[0];
    repo = `${owner}/${name}`;
  }
  return `https://raw.githubusercontent.com/${repo}/data/status.json?t=${Date.now()}`;
}

const $ = (sel) => document.querySelector(sel);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

function ago(iso) {
  const s = Math.round((Date.now() - new Date(iso)) / 1000);
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.round(s / 60)} min ago`;
  if (s < 86400) return `${Math.round(s / 3600)} h ago`;
  return `${Math.round(s / 86400)} d ago`;
}

function duration(ms) {
  const m = Math.max(1, Math.round(ms / 60000));
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  return m % 60 ? `${h} h ${m % 60} min` : `${h} h`;
}

const fmtDate = (iso) => new Date(iso).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
const fmtPct = (v) => (v < 0 ? "–" : `${v.toFixed(2)}%`);

function barClass(u) {
  if (u < 0) return "";
  if (u >= 99.5) return "up";
  if (u >= 95) return "partial";
  return "down";
}

function chart(recent) {
  if (recent.length < 2) return `<p class="muted label">Not enough data for a chart yet.</p>`;
  const pts = recent.filter((c) => c.ok);
  if (pts.length < 2) return `<p class="muted label">No successful checks in the last 24h.</p>`;
  const W = 800, H = 60;
  const t0 = new Date(recent[0].t).getTime();
  const t1 = new Date(recent[recent.length - 1].t).getTime();
  const max = Math.max(...pts.map((c) => c.ms)) * 1.1 || 1;
  const xy = pts.map((c) => [
    ((new Date(c.t).getTime() - t0) / (t1 - t0 || 1)) * W,
    H - (c.ms / max) * (H - 4),
  ]);
  const line = xy.map(([x, y], i) => `${i ? "L" : "M"}${x.toFixed(1)},${y.toFixed(1)}`).join("");
  const area = `${line}L${xy[xy.length - 1][0].toFixed(1)},${H}L${xy[0][0].toFixed(1)},${H}Z`;
  const avg = Math.round(pts.reduce((a, c) => a + c.ms, 0) / pts.length);
  return `
    <svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="Response time, last 24 hours">
      <path class="area" d="${area}"/><path class="line" d="${line}" vector-effect="non-scaling-stroke"/>
    </svg>
    <div class="bars-legend muted label"><span>Response time, last 24h</span><span>avg ${avg} ms · max ${Math.round(max / 1.1)} ms</span></div>`;
}

function renderSite(s) {
  const bars = s.days
    .map((d) => `<div class="bar ${barClass(d.uptime)}" title="${esc(d.date)}: ${d.uptime < 0 ? "no data" : fmtPct(d.uptime)}"></div>`)
    .join("");
  const meta = s.status === "down" && s.down_since
    ? `<span class="error">Down for ${duration(Date.now() - new Date(s.down_since))}</span>`
    : s.status === "up" ? `${s.latency_ms} ms` : "waiting for data";
  return `
    <article class="site">
      <div class="site-head">
        <span class="dot ${esc(s.status)}"></span>
        <a href="${esc(s.url)}" target="_blank" rel="noopener">${esc(s.name)}</a>
        <span class="site-meta muted">${meta}</span>
      </div>
      ${s.last_error ? `<div class="error">${esc(s.last_error)}</div>` : ""}
      <div class="bars">${bars}</div>
      <div class="bars-legend muted"><span>90 days ago</span><span>Today</span></div>
      <div class="stats muted">
        <span>24h <b>${fmtPct(s.uptime["24h"])}</b></span>
        <span>7d <b>${fmtPct(s.uptime["7d"])}</b></span>
        <span>30d <b>${fmtPct(s.uptime["30d"])}</b></span>
        <span>90d <b>${fmtPct(s.uptime["90d"])}</b></span>
      </div>
      <div class="chart">${chart(s.recent)}</div>
    </article>`;
}

function renderIncidents(list, repo) {
  if (!list.length) return `<li class="muted">No incidents recorded. 🎉</li>`;
  return list
    .slice(0, 20)
    .map((i) => {
      const status = i.end
        ? `Resolved · lasted ${duration(new Date(i.end) - new Date(i.start))}`
        : `<span class="ongoing">Ongoing</span>`;
      const link = i.issue && repo ? ` · <a href="https://github.com/${esc(repo)}/issues/${i.issue}" target="_blank" rel="noopener">#${i.issue}</a>` : "";
      return `<li><div class="title">${esc(i.site)} was down</div>
        <div class="muted">${fmtDate(i.start)} · ${esc(i.reason)}</div>
        <div class="muted">${status}${link}</div></li>`;
    })
    .join("");
}

async function load() {
  try {
    const res = await fetch(dataURL(), { cache: "no-store" });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = await res.json();
    const repo = params.get("repo") || (location.hostname.endsWith("github.io")
      ? `${location.hostname.split(".")[0]}/${location.pathname.split("/").filter(Boolean)[0]}` : "");

    const banner = $("#banner");
    banner.hidden = false;
    banner.className = `banner ${data.overall}`;
    banner.textContent = {
      up: "All systems operational",
      partial: "Some systems are down",
      down: "All systems are down",
    }[data.overall] || "Unknown";

    $("#updated").textContent = `Last checked ${ago(data.generated_at)}`;
    $("#sites").innerHTML = data.sites.map(renderSite).join("");
    $("#incidents").innerHTML = renderIncidents(data.incidents, repo);
  } catch (err) {
    $("#updated").textContent = `Could not load status data (${err.message}). The first check may not have run yet.`;
  }
}

load();
setInterval(load, 60_000);
