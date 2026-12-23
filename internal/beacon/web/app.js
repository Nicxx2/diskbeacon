"use strict";
const $ = (q) => document.querySelector(q);
const paths = {
  overview: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  rules: "M4 6h7m4 0h5M4 18h3m4 0h9M4 12h10m4 0h2M11 4v4M7 16v4M15 10v4",
  connections: "M8 3v5m8-5v5M5 8h14v2a7 7 0 0 1-14 0zM12 17v4",
  server: "M3 4h18v6H3zM3 14h18v6H3zM7 7h1m-1 10h1",
  sun: "M16 12a4 4 0 1 1-8 0 4 4 0 1 1 8 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1",
  moon: "M20 15a9 9 0 1 1-11-11 9 9 0 0 0 11 11z",
  exit: "M10 4H4v16h6M9 12h12m-5-5 5 5-5 5",
  drive: "M3 13l3-9h12l3 9M3 13h18v7H3zM6 16.5h1m3 0h1",
  good: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M7 12l3 3 7-7",
  warn: "M12 3 2 21h20zM12 10v4m0 3v.1",
  scan: "M3 7V3h4m10 0h4v4M3 17v4h4m10 0h4v-4M3 12h18",
  activity: "M2 12h5l4-9 4 18 3-9h4",
  folder: "M3 5h7l2 3h9v12H3z",
  clock: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M12 6v6l4 2",
  plus: "M12 4v16M4 12h16",
};
const icon = (k) =>
  `<svg aria-hidden="true" class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[k]}"/></svg>`;
const esc = (s) =>
  String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
const unit = (n) => {
  let i = 0;
  while (n >= 1000 && i < 5) {
    n /= 1000;
    i++;
  }
  return [Number(n.toFixed(i && n < 10 ? 2 : 1)).toLocaleString(), ["B", "KB", "MB", "GB", "TB", "PB"][i]];
};
const size = (n) => unit(n).join(" ");
const ago = (n) =>
  n < 60
    ? `${n}s ago`
    : n < 3600
      ? `${Math.floor(n / 60)}m ago`
      : n < 86400
        ? `${Math.floor(n / 3600)}h ago`
        : `${Math.floor(n / 86400)}d ago`;
const stamp = (s) =>
  new Date(s).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
const tone = (s) =>
  ["Unavailable", "Critical", "Stale"].includes(s)
    ? "bad"
    : ["Warning", "Recovering"].includes(s)
      ? "warn"
      : s === "Checking"
        ? "neutral"
        : "";
const label = (s) => (s === "Normal" ? "Observed" : s);
const pill = (s) => `<span class="badge ${tone(s)}">${esc(label(s))}</span>`;
const btn = (action, text, symbol = "", style = "secondary", pressed) =>
  `<button type="button" class="${style}" data-action="${esc(action)}"${pressed === undefined ? "" : ` aria-pressed="${pressed}"`}>${symbol ? icon(symbol) : ""}${esc(text)}</button>`;
const pct = (v) => (v.Total ? (v.Used / v.Total) * 100 : 0);
const unavailable = (v) => ["Stale", "Unavailable", "Checking"].includes(v.State);
const vol = () => data.Volumes.find((v) => v.ID === selected);
const title = { overview: "Storage overview", rules: "Drive rules", connections: "Connections" };
let data,
  selected,
  page = "overview",
  polling = false,
  busy = false,
  sequence = 0,
  jobPage = 0,
  pendingFile,
  toast,
  choice,
  options = [],
  tested = false,
  sortGrowth = false;
const scheme = matchMedia("(prefers-color-scheme: dark)");
function setTheme(theme) {
  const dark = theme === "dark" || (theme === "system" && scheme.matches);
  document.documentElement.dataset.theme = dark ? "dark" : "light";
  $("#theme").innerHTML = icon(dark ? "sun" : "moon");
  $("#theme").title = "Appearance · " + theme;
  $("#theme").setAttribute("aria-label", "Appearance · " + theme + " · Change theme");
}
let theme = "system";
try {
  theme = localStorage.getItem("beacon.theme") || "system";
} catch {}
setTheme(theme);
scheme.onchange = () => setTheme(theme);
$("#theme").onclick = () => {
  theme = { system: "dark", dark: "light", light: "system" }[theme];
  try {
    localStorage.setItem("beacon.theme", theme);
  } catch {}
  setTheme(theme);
  notice("Appearance · " + theme);
};
$("#logout").innerHTML = icon("exit");
function notice(msg) {
  clearTimeout(toast);
  $("#notice").textContent = msg;
  $("#notice").hidden = false;
  toast = setTimeout(() => ($("#notice").hidden = true), 3600);
}
const pendingKey = "beacon.signoutPending";
const superseded = new Error("Request superseded");
function signedOut(setup = false, locked = false) {
  // Retire outstanding dashboard reads before clearing private DOM and state.
  sequence++;
  polling = false;
  pendingFile = null;
  jobPage = 0;
  clearTimeout(toast);
  $("#notice").hidden = true;
  $("#reconnect").hidden = true;
  $("#signout").hidden = !locked;
  $("#login").hidden = locked;
  for (const id of ["notice", "warnings", "status", "tabs", "build", "privacy", "title"]) {
    $("#" + id).replaceChildren();
  }
  options = [];
  tested = false;
  names = {};
  sortGrowth = false;
  $("#session").hidden = true;
  $("#entry").hidden = false;
  $("#panel").replaceChildren();
  $("#rail").replaceChildren();
  $("#host").replaceChildren();
  document.title = "DiskBeacon";
  data = null;
  selected = null;
  choice = null;
  page = "overview";
  const form = $("#login");
  form.reset();
  $("#auth-error").textContent = "";
  $("#code-help").open = false;
  $("#auth-title").textContent = setup ? "Create your admin account" : "Welcome back";
  $("#auth-hint").textContent = setup
    ? "Use the code from your server once. Next time, sign in with your username and password."
    : "Sign in to your storage dashboard.";
  form.querySelectorAll(".setup-only").forEach((el) => (el.hidden = !setup));
  form.elements.key.disabled = form.elements.repeat.disabled = !setup;
  form.elements.password.autocomplete = setup ? "new-password" : "current-password";
  form.querySelector("button").textContent = setup ? "Create account" : "Sign in";
  if (!locked) (setup ? form.elements.key : form.elements.username).focus();
}
// A write may have reached the server even when the response did not.
// Clear credentials and use a read to discover the current session.
function reconnect() {
  signedOut(false, true);
  $("#signout").hidden = true;
  $("#reconnect").hidden = false;
  $("#retry-dashboard").focus();
}
// Do not claim that a failed request revoked the HTTP-only cookie.
// Only a one-bit pending flag is shared with other tabs, never a token.
function lockView(retry) {
  signedOut(false, true);
  $("#signout-message").textContent = retry
    ? "The dashboard is hidden. Sign out could not be confirmed. Retry when connected or clear site cookies before leaving this device."
    : "Waiting for the server to end your session…";
  $("#retry-logout").hidden = !retry;
  if (retry) $("#retry-logout").focus();
}
async function signOut() {
  lockView(false);
  try { localStorage.setItem(pendingKey, "1"); } catch {}
  try {
    const result = await request("logout", {});
    if (result !== true && typeof result?.setup !== "boolean") throw Error();
    try { localStorage.removeItem(pendingKey); } catch {}
    signedOut(result.setup === true);
  } catch (e) {
    if (e !== superseded) lockView(true);
  }
}
window.addEventListener("storage", (e) => {
  if (e.key !== pendingKey || data?.Readonly) return;
  if (e.newValue) lockView(true);
  else if (!$("#signout").hidden) signedOut();
});

async function request(path, body) {
  const started = sequence;
  let res, result;
  const authRequest = path === "setup" || path === "login";
  try {
    res = await fetch("/api/" + path, {
      method: body ? "POST" : "GET",
      headers: { "X-DiskBeacon": "1", "Content-Type": "application/json" },
      body: body ? JSON.stringify(body) : undefined,
      signal: AbortSignal.timeout(21000),
    });
    result = await res.json();
  } catch (error) {
    if (started !== sequence) throw superseded;
    if (!authRequest) throw error;
    reconnect();
    throw superseded;
  }
  if (started !== sequence) throw superseded;
  if (authRequest && res.ok && result !== true) {
    reconnect();
    throw superseded;
  }
  if (path === "setup" && res.status === 409) {
    signedOut();
    throw Error("An administrator already exists. Sign in to continue.");
  }
  if (res.status === 401 && typeof result.setup === "boolean") {
    if (path === "logout") return result;
    signedOut(result.setup);
  }
  if (!res.ok) throw Error(result.error || "Unable to complete the request.");
  return result;
}
async function refresh(force = false) {
  if (!force && (polling || busy || document.hidden || !data)) return;
  const seq = ++sequence;
  polling = seq;
  try {
    const next = await request("dashboard");
    if (seq !== sequence) return;
    data = next;
    if (pendingFile && !canPick(pendingFile)) pendingFile = null;
    if (!vol()) {
      // Never rebind an open form to a different drive.
      if (page === "rules") {
        page = "overview";
        notice("Drive no longer configured. Unsaved rules were discarded.");
      }
      jobPage = 0;
      selected = (
        data.Volumes.find((v) => tone(v.State) === "bad") ||
        data.Volumes.find((v) => tone(v.State) === "warn") ||
        data.Volumes[0]
      )?.ID;
    }
    if (data.Readonly && page !== "overview") return navigate("overview");
    // Keep an active editor intact, but refresh the drive rail, status
    // and all queue controls even when a connection check is incomplete.
    render(!force && (page === "rules" || (page === "connections" && !!choice)));
  } catch (e) {
    if (seq !== sequence) return;
    if (data) {
      pendingFile = null;
      announce("#warnings", "Connection lost. All displayed readings are stale.");
      announce("#status", "Offline");
      $("#status").className = "";
      $("#tabs").inert = true;
      $("#panel").inert = true;
      $("#rail").inert = true;
    } else reconnect();
  } finally {
    if (polling === seq) polling = false;
  }
}
function announce(selector, message) {
  const region = $(selector);
  if (region.textContent !== message) region.textContent = message;
}
function render(keepEditor = false) {
  const focus = document.activeElement;
  const focusKey = ["action", "id", "page"].find((key) => focus.dataset[key]);
  const disclosure = focus.matches("summary") && focus.parentElement.id;
  const entering = !$("#entry").hidden;
  const open = Array.from(document.querySelectorAll("details[open]")).map((d) => d.id);
  const v = vol();
  $("#entry").hidden = true;
  $("#reconnect").hidden = true;
  $("#session").hidden = false;
  $("#logout").hidden = data.Readonly;
  document.title = title[page] + " · " + data.Server + " · DiskBeacon";
  $("#host").innerHTML = icon("server") + `<span>${esc(data.Server)}</span>`;
  $("#title").textContent = title[page];
  $("#tabs").innerHTML = Object.keys(title)
    .filter((k) => k === "overview" || (!data.Readonly && (k !== "rules" || v)))
    .map(
      (k) =>
        `<button data-page="${k}" ${k === page ? 'aria-current="page"' : ""}>${icon(k)}${k === "overview" ? "Overview" : k === "rules" ? "Rules" : "Connections"}</button>`,
    )
    .join("");
  $("#tabs").inert = false;
  $("#panel").inert = false;
  $("#rail").inert = false;
  announce("#warnings", data.Degraded
    ? "Local state is unavailable. Changes and incident recording are suspended. Check disk space and restart."
    : "");
  const errors = data.Volumes.filter((x) =>
    ["Warning", "Critical", "Unavailable", "Stale", "Recovering"].includes(x.State),
  ).length;
  announce("#status", errors
    ? `${errors} ${errors === 1 ? "drive needs" : "drives need"} attention`
    : !v
      ? "No drives configured"
      : v.State === "Checking"
        ? "Checking storage"
        : "Monitoring active");
  $("#status").className = !errors && v && v.State !== "Checking" ? "live" : "";
  $("#build").textContent = "DiskBeacon · " + data.Version;
  $("#privacy").textContent = data.Readonly
    ? "Read-only mode"
    : data.Connections.length || data.Pending
      ? "Local storage monitoring"
      : "Storage only";
  const useRail = !!v && page !== "connections";
  $("#layout").classList.toggle("single", !useRail);
  $("#rail").hidden = !useRail;
  $("#rail").innerHTML = useRail ? rail(v) : "";
  if (!keepEditor)
    $("#panel").innerHTML =
      page === "connections" ? connections() : !v ? empty() : page === "rules" ? rules(v) : overview(v);
  for (const id of open) {
    const d = document.getElementById(id);
    if (d) d.open = true;
  }
  for (const group of document.querySelectorAll('#panel [role="group"][aria-labelledby]')) {
    for (const button of group.querySelectorAll("button")) {
      button.setAttribute("aria-describedby", group.getAttribute("aria-labelledby"));
    }
  }
  // Focus the same control, never a different control with a matching ID.
  let target;
  if (focusKey) {
    target = Array.from(document.querySelectorAll("button")).find(
      (b) => b.dataset[focusKey] === focus.dataset[focusKey],
    );
  } else if (disclosure) {
    target = document.getElementById(disclosure)?.querySelector("summary");
  } else if (focus.id === "picker") target = $("#picker");
  else if (focus.id === "job-range") target = $("#job-range");
  if (target) target.focus({ preventScroll: true });
  else if (entering || !focus.isConnected) $("#content").focus();
}
function empty() {
  return `<section class="card stack"><div class="bubble">${icon("drive")}</div><h2>Add your first drive</h2><p>Set a volume name, ID and absolute path in your configuration, then restart DiskBeacon. For containers, map that directory read-only.</p><code>{"ID":"data","Name":"Data","Path":"/storage/data"}</code><p>No paths are selected automatically.</p></section>`;
}
function rail(v) {
  const list = data.Volumes.map(
    (
      x,
    ) => `<button class="drive" data-id="${esc(x.ID)}" aria-pressed="${v.ID === x.ID}"><span class="spread"><span class="row">${icon("drive")}<b>${esc(x.Name)}</b></span>${pill(x.State)}</span>
 <span class="bar ${tone(x.State)}"><span style="display:block;width:${pct(x)}%;height:100%;background:${unavailable(x) ? "transparent" : tone(x.State) === "bad" ? "#eb735d" : tone(x.State) === "warn" ? "#d89432" : "#0a9c84"}"></span></span>
 <span class="spread meta"><strong>${unavailable(x) ? esc(x.Reason || "Checking") : size(x.Available) + " free"}</strong>${x.Total && !unavailable(x) ? "of " + size(x.Total) : ""}</span></button>`,
  ).join("");
  return `<section class="card desktop drives"><div class="spread"><h2>Drives</h2><span class="count">${data.Volumes.length}</span></div>${list}</section>
 <section class="card desktop mini"><h3 class="row">${icon("activity")} Monitoring</h3>
 <div class="spread"><span>Space checks</span><b>Every ${v.Rules.Interval}s</b></div>
 <div class="spread"><span>Last reading</span><b>${v.Total ? ago(v.Age) : "None"}</b></div>
 ${data.Readonly ? "" : `<div class="spread"><span>Folder scans</span><b>${data.Scanning ? "Scanning" : "On demand"}</b></div>`}</section>
 ${data.Volumes.length > 1 ? `<div class="mobile"><select aria-label="Drive" id="picker">${data.Volumes.map((x) => `<option value="${esc(x.ID)}" ${v.ID === x.ID ? "selected" : ""}>${esc(x.Name)} · ${unavailable(x) ? label(x.State) : size(x.Available) + " free · " + label(x.State)}</option>`).join("")}</select></div>` : ""}`;
}
function gauge(v) {
  const current = !unavailable(v),
    n = pct(v),
    [num, u] = unit(v.Available);
  const marks = Array.from({ length: 78 }, (_, i) => {
    const ratio = i / 77,
      amount = ratio;
    const free = Math.max(0, (1 - ratio) * v.Total - v.Reserved);
    const threshold = (x) => (v.Rules.Unit === "%" ? (v.Total * x) / 100 : x * 1e9);
    const color =
      free <= threshold(v.Rules.Critical)
        ? "#ff876f"
        : free <= threshold(v.Rules.Warning)
          ? "#ffc36b"
          : `hsl(${165 + ratio * 10} 72% ${70 - ratio * 15}%)`;
    return `<rect x="118" y="9" width="4" height="21" rx="2" fill="${current && amount * 100 < n ? color : "#39566b"}" transform="rotate(${-140 + ratio * 280} 120 120)"/>`;
  }).join("");
  return `<div class="dial"><svg viewBox="0 0 240 240" aria-hidden="true">${marks}</svg>
 <div class="reading"><strong>${current ? esc(num) + "<em>" + u + "</em>" : "—"}</strong><div>${current ? "free of " + size(v.Total) : "No current reading"}</div></div>
 <span class="pct">${current ? n.toFixed(1) + "% used" : esc(v.State)}</span></div>`;
}
function limit(v, n) {
  return n + (v.Rules.Unit === "%" ? "%" : " GB");
}
function overview(v) {
  const r = v.Rules,
    off = unavailable(v),
    scan = data.Scanning === v.ID;
  const detail = v.Reason || (v.State === "Checking" ? "Sampling storage" : "Above the warning limit");
  const sub = off
    ? v.Total
      ? `Last recorded ${size(v.Available)} free · ${ago(v.Age)}`
      : "No previous reading"
    : `Warn at ${limit(v, r.Warning)} · Critical at ${limit(v, r.Critical)} · Checked ${ago(v.Age)}`;
  const state = v.State === "Normal" ? "Capacity observed" : v.State;
  const scanAction = scan
    ? btn("cancel", "Cancel scan", "", "primary")
    : off || v.State === "Critical" || data.Scanning
      ? ""
      : btn("scan", data.Scans[v.ID] ? "Scan again" : "Scan folders", "scan", "primary");
  return `<section class="hero">${gauge(v)}<div class="info"><div><div class="condition row ${tone(v.State)}">${icon(tone(v.State) ? "warn" : "good")}${esc(state)}</div>
 <h2>${esc(v.Name)}</h2><code>${esc(v.Path)}</code></div>
 <div class="callout"><b>${esc(detail)}</b><small>${esc(sub)}</small></div>
 ${data.Readonly ? "" : `<div class="actions">${scanAction}${btn("rules", "Drive rules", "rules")}</div>`}
 </div></section>
 ${v.Pinned && !off ? `<p class="note">Container reading only. A direct bind can stay visible after host unmount. Download commands require a verified child mount.</p>` : ""}
 ${off ? "" : capacity(v)}
 ${data.Readonly ? "" : folders(v) + activity(v) + projection(v)}
 `;
}
function capacity(v) {
  const points = (data.History?.[v.ID] || []).filter(
    (p) => p.Total === v.Total && Date.now() - new Date(p.Time) < 7 * 864e5,
  );
  const alias = data.Volumes.filter((x) => x.Pool === v.Pool && x.ID !== v.ID);
  const stats = [
    ["Used", size(v.Used)],
    ["Reserved", size(v.Reserved)],
    ["Free inodes", v.Inodes ? v.FreeInodes.toLocaleString() : "Unavailable"],
  ];
  return `<section class="card"><div class="spread"><h2>Capacity</h2><span class="meta">${icon("clock")} Every ${v.Rules.Interval}s</span></div>
 <div class="stats">${stats.map(([a, b]) => `<div class="stat"><small>${a}</small><b>${b}</b></div>`).join("")}</div>
 ${points.length > 1 ? chart(points) : ""}
 <details id="identity"><summary>How this drive is measured</summary>
 <p>DiskBeacon sees the space available to its monitoring account. Writer permissions, quotas and the current host mount are unverified. Reserved space is free space unavailable to this account.</p>
 <p>${v.RequireMount ? "Mount root required. " : ""}${v.Marker ? "Operator marker present. " : ""}${alias.length ? "Same observed device as " + alias.map((x) => esc(x.Name)).join(", ") + "." : ""}</p>
 <small>Last reading · ${stamp(v.Good)}</small></details>
 </section>`;
}
function chart(points) {
  const values = points.map((p) => p.Available),
    lo = Math.min(...values),
    hi = Math.max(...values),
    last = points.at(-1),
    first = points[0];
  const range = new Date(last.Time) - new Date(first.Time);
  const curve = points
    .map(
      (p) =>
        `${((new Date(p.Time) - new Date(first.Time)) / Math.max(1, range)) * 600},${85 - ((p.Available - lo) / Math.max(1, hi - lo)) * 70}`,
    )
    .join(" ");
  const diff = last.Available - first.Available;
  return `<div class="chartbox"><div class="spread"><h3>Available space</h3><span>${diff >= 0 ? "+" : "−"}${size(Math.abs(diff))}</span></div>
 <svg class="chart" role="img" aria-label="Available space from ${size(first.Available)} to ${size(last.Available)}. Low ${size(lo)}, high ${size(hi)}." viewBox="0 0 600 100" preserveAspectRatio="none"><polygon fill="#16b8a119" points="0,100 ${curve} 600,100"/><polyline fill="none" stroke="var(--chart)" stroke-width="2.5" points="${curve}"/></svg>
 <div class="spread meta"><span>${stamp(first.Time)}</span><span>${stamp(last.Time)}</span></div></div>`;
}
function folders(v) {
  const s = data.Scans[v.ID];
  if (!s || data.Scanning === v.ID)
    return `<section class="card blank"><span class="bubble">${icon("folder")}</span><div><h2>${data.Scanning === v.ID ? "Scanning folders…" : "What’s using space?"}</h2><p>${data.Scanning === v.ID ? "Capacity checks continue during the scan." : "Scan on demand to find the largest folders. Only file metadata is read."}</p></div></section>`;
  const colors = ["#4a85df", "#9576da", "#0bb89d", "#eeae4d", "#d17485", "#798ea2"];
  const rows = s.Folders.map((f, i) => ({ ...f, color: colors[i % colors.length] }));
  if (sortGrowth)
    rows.sort(
      (a, b) =>
        (b.Previous === null ? -Infinity : b.Bytes - b.Previous) -
        (a.Previous === null ? -Infinity : a.Bytes - a.Previous),
    );
  const row = (f) =>
    `<div class="folder"><span class="row"><em style="background:${f.color}"></em>${esc(f.Name)}</span><b>${size(f.Bytes)}</b><span>${f.Previous === null ? "—" : (f.Bytes >= f.Previous ? "+" : "−") + size(Math.abs(f.Bytes - f.Previous))}</span></div>`;
  return `<section class="card stack"><div class="spread"><h2>What’s using space?</h2><small>${stamp(s.At)} · ${s.Entries.toLocaleString()} entries</small></div>
 ${s.Partial ? `<p class="note">Partial results · ${s.Skipped} skipped. ${esc(s.Message)}</p>` : ""}
 ${
   rows.length
     ? `<div class="bands">${rows.map((f) => `<span style="flex:${f.Bytes};background:${f.color}"></span>`).join("")}</div>
 <div><div class="folder muted"><span>Folder</span>${btn("size", "Size" + (!sortGrowth ? " ↓" : ""), "", "link", !sortGrowth)}${btn("growth", "Change" + (sortGrowth ? " ↓" : ""), "", "link", sortGrowth)}</div>
 ${rows.slice(0, 6).map(row).join("")}${rows.length > 6 ? `<details id="more"><summary>Show ${rows.length - 6} more</summary>${rows.slice(6).map(row).join("")}</details>` : ""}</div>`
     : "<p>No allocated files found.</p>"
 }
 <small>Allocated size estimates for up to 100 groups. ${s.Compared.startsWith("0001") ? "Changes appear after two comparable scans." : "Compared with " + stamp(s.Compared) + "."}</small></section>`;
}
function activity(v) {
  const events = data.Events.filter((e) => e.ID === v.ID);
  const row = (e) =>
    `<div class="data-row"><b>${esc(e.State === "Normal" ? "Recovered" : e.Reason || e.State)}</b>${pill(e.State === "Normal" ? "Recovered" : e.State)}<small>${stamp(e.Time)}</small></div>`;
  return `<section class="card stack"><div class="spread"><h2>Recent activity</h2>${icon("activity")}</div>${events.length ? events.slice(0, 5).map(row).join("") : "<p>No incidents recorded for this drive.</p>"}${events.length > 5 ? `<details id="older"><summary>Earlier activity</summary>${events.slice(5).map(row).join("")}</details>` : ""}</section>`;
}
function rules(v) {
  const r = v.Rules;
  const field = (k, name, min = 1, max = 86400) =>
    `<label>${name}<input required type="number" step="1" min="${min}" max="${max}" name="${k}" value="${r[k]}"></label>`;
  return `<form id="rules" class="card form"><div><h2>${esc(v.Name)}</h2><p>Set the free-space limits for this drive.</p></div>
 <label>Unit<select name="Unit"><option ${r.Unit === "%" ? "selected" : ""}>%</option><option ${r.Unit === "GB" ? "selected" : ""}>GB</option></select></label>
 <div class="fields">${field("Critical", "Critical", 1, Number.MAX_SAFE_INTEGER)}${field("Warning", "Warning", 1, Number.MAX_SAFE_INTEGER)}${field("Recovery", "Recovery", 1, Number.MAX_SAFE_INTEGER)}</div>
 <div class="note">Warnings begin at or below the selected limit. Recovery requires continuous readings at or above the recovery limit. Changing units keeps the numbers you entered.</div>
 <div class="fields two">${field("Interval", "Check every (seconds)", 5)}${field("Dwell", "Recovery wait (seconds)")}</div>
 <p role="alert" class="error"></p>
 <div class="actions"><button class="primary">Save rules</button>${btn("overview", "Cancel")}</div></form>`;
}

let names = {};
function jobWindow(jobs) {
  const limit = 100;
  jobPage = Math.max(0, Math.min(jobPage, Math.ceil(jobs.length / limit) - 1));
  const start = jobPage * limit;
  const rows = jobs.slice(start, start + limit);
  const end = start + rows.length;
  const pager = jobs.length <= limit ? "" : `<div class="spread pages">
    <b tabindex="-1" id="job-range">Jobs ${start + 1}${start + 1 === end ? "" : "–" + end} of ${jobs.length}</b>
    <div class="actions">${start ? btn("jobs-prev", "Previous jobs") : ""}${end < jobs.length ? btn("jobs-next", "Next jobs") : ""}</div></div>`;
  return { rows, pager };
}
function projection(v) {
  if (
    data.Protection &&
    (Object.keys(data.Protection.Modes).length || data.Protection.Locked || data.Protection.ExclusionsFull || data.Protection.Rows.some((r) => r.Detached)) &&
    data.Connections.some((l) => l.Volume === v.ID || l.TempVolume === v.ID)
  ) {
    const g = data.Protection;
    return `<section class="card stack"><div class="spread"><h2>Download protection</h2>${btn("protection", "View decisions")}</div><p>${
      g.Locked
        ? "Action uncertain. Check your clients."
        : g.ExclusionsFull ? "The exclusion list is full. Review it in Connections."
        : (g.Rows.some((r) => r.Detached) ? "Waiting files need your review." : "") || esc(g.Message) ||
          Object.entries(g.Modes)
            .map(([k, m]) => clientLabel(k) + " · " + modeLabel[m])
            .join(" / ")
    }</p></section>`;
  }
  const links = data.Connections.filter((l) => l.Volume === v.ID || l.TempVolume === v.ID);
  if (!links.length) return "";
  const jobs = data.Projection?.Jobs.filter((j) =>
    (v.Pool && Object.hasOwn(j.Need, v.Pool)) ||
    (j.Decision === "review" && links.some((l) => l.Kind === j.Client)),
  ) || [];
  const { rows, pager } = jobWindow(jobs);
  return `<section class="card stack"><div class="spread"><h2>Download estimates</h2><span class="badge neutral">Read only</span></div>
 <p>Estimated additional space above the critical reserve and configured buffer. Estimates exclude outside writes and cannot guarantee completion. No commands are sent.</p>
 ${pager}
 ${
   !data.Projection
     ? "<p>Waiting for complete client observations.</p>"
     : jobs.length
       ? rows
           .map(
             (j) =>
               `<div class="data-row"><b>${esc(j.Name)}</b><span>${esc(j.Status)}</span><span>${j.Decision === "review" ? "Needs review" : j.Decision === "fit" ? "Within estimate" : "Over budget"}</span></div>`,
           )
           .join("")
       : "<p>No pending downloads observed.</p>"
 }
 <small>Unbounded stages and unmapped paths need review. An active unknown writer prevents a positive forecast.</small></section>`;
}
const clientLabel = (kind) => (kind === "qb" ? "qBittorrent" : "SABnzbd");
const modeLabel = {
  monitor: "Monitor only",
  preview: "Dry run",
  pause: "Pause only",
  automatic: "Auto queue",
  managed: "Auto pause & resume",
};
function driveBudgets(row) {
  if (row.Detached || !row.Need || !row.Parts?.length) return "";
  return row.Parts.map((p) => {
    const short = p.Need > p.Available;
    return `<div class="drive-budget"><b>${esc(p.Role)}${p.Name ? " · " + esc(p.Name) : ""}</b>
      <span>${size(p.Need)} needed · ${size(p.Available)} budget</span>
      ${short ? `<strong>${size(p.Need - p.Available)} short</strong>` : ""}</div>`;
  }).join("");
}
function protection() {
  const g = data.Protection;
  if (!g) return "";
  const enabled = Object.keys(g.Modes).length > 0;
  const canPrune = g.ExclusionsFull && !enabled && !g.Locked && !data.Degraded && !data.Pending;
  const controls = data.Connections.filter((c) => c.BufferGB > 0)
    .map((c, i) => {
      const mode = g.Modes[c.Kind] || "monitor";
      return `<div class="guard-client" role="group" aria-labelledby="client-${i}">
 <div class="spread"><b id="client-${i}">${clientLabel(c.Kind)}</b><span class="badge ${mode === "monitor" ? "neutral" : ""}">${modeLabel[mode]}</span></div>
 <small>${c.TempVolume ? esc(data.Volumes.find((v) => v.ID === c.TempVolume)?.Name) + " → " : ""}${esc(data.Volumes.find((v) => v.ID === c.Volume)?.Name)} · ${c.BufferGB} GB extra buffer</small>
 <div class="actions">${Object.keys(modeLabel)
   .filter((k) => k !== mode && (k !== "managed" || c.PrivateRecovery === true))
   .map((k) =>
     btn("guard:" + k + ":" + c.Kind, modeLabel[k], "", k === (c.PrivateRecovery ? "managed" : "automatic") ? "primary" : "secondary"),
   )
   .join("")}</div>
 ${mode === "managed" ? '<small>Private control is on. Only new DiskBeacon holds can restart automatically. Choose Keep paused to stop recovery.</small>' : mode === "automatic" ? '<small>New files queued here start when safe. Confirm restarts for paused downloads.</small>' : ""}
 ${canPick({ kind: c.Kind }) ? btn("guard:pick:" + c.Kind, "Queue " + (c.Kind === "qb" ? ".torrent" : ".nzb") + " when safe", "plus") : ""}
 </div>`;
    })
    .join("");
  const { rows, pager } = jobWindow([...g.Rows].sort(
    (a, b) => Number(!!(b.Waiting || b.Detached)) - Number(!!(a.Waiting || a.Detached)) || Number(b.CanResume) - Number(a.CanResume),
  ));
  return `<section class="card stack guard">
 <div class="spread"><h2>Download protection</h2>${enabled ? btn("guard:disable:", "Disable all", "", "danger") : ""}</div>
 <p>Each download must fit on every drive it uses. Smaller jobs can go first. Check your client’s own free-space limits too.</p>
 ${g.ExclusionsFull ? `<div class="note alarm stack"><b>All 4,096 exclusions are in use.</b>
 <span>${enabled ? "Disable all protection to review exclusions. Existing pauses stay in place." :
   canPrune ? "Check your clients first. You can clear exclusions that no longer match jobs in the saved queues." :
   "Resolve any warnings and wait for complete connection checks before reviewing exclusions."}</span>
 ${canPrune ? `<div>${btn("guard:prune:", "Clear unmatched exclusions", "", "danger")}</div>` : ""}</div>` : ""}
 ${g.Locked ? `<div class="note alarm">A command could not be verified. Check the client before clearing this warning. ${btn("guard:review:" + g.History[0].ID, "I reviewed the queue")}</div>` : `<div class="guard-clients">${controls}</div>`}
 <details id="guard-help"><summary>How download protection works</summary>
 <p><b>Dry run</b> shows which active jobs would pause. <b>Pause only</b> holds eligible downloads when they no longer fit. <b>Auto queue</b> also sends files queued here once they fit for the drive’s recovery wait. Use trusted files only. Automatic NZB submissions skip repair and unpack. Existing processing can still use space. After three smaller jobs pass a waiting file, new starts on its busy drive may wait up to two minutes.</p>
 ${data.Connections.some((c) => c.PrivateRecovery) ? "<p><b>Auto pause &amp; resume</b> includes Auto queue. On a private client, DiskBeacon can restart its own pauses after storage recovers. Another connection, a missed check or a restart can require manual recovery. Keep native controls closed while armed.</p>" : ""}
 <p>Keep each original file. After a restart or disarm, only a private receipt remains. Check the client before reattaching. Forgetting a receipt never changes a client job. Direct arrivals can write before a check. DiskBeacon never takes over a pre-existing pause. Excluded jobs stay outside control. All modes reset to monitoring on service restart.</p></details>
 ${g.Message ? `<div role="status" class="note">${esc(g.Message)}</div>` : ""}
 ${enabled ? `<div class="spread"><h3>Queue decisions</h3><small>${g.Checked.startsWith("0001") ? "Checking…" : "Checked " + stamp(g.Checked)} · 5s between checks</small></div>` : ""}
 ${pager}
 ${rows
   .map(
     (r, i) => `<div class="guard-row" role="group" aria-labelledby="job-${i}">
 <div class="spread"><b id="job-${i}">${esc(r.Name)}</b><span class="badge ${r.Decision.includes("Hold") || r.Decision === "Held" ? "warn" : "neutral"}">${esc(r.Decision)}</span></div>
 <small>${clientLabel(r.Kind)} · ${esc(r.Status)} · ${r.Need ? size(r.Need) + " estimated" : "Peak unknown"}${r.Decision === "Review" || r.Detached || r.Parts?.length || r.Waiting || !r.Need ? "" : " · " + size(r.Available) + " budget"}</small>
 ${driveBudgets(r)}
 ${r.AutoResume ? "<b>Will resume automatically when safe</b>" : ""}<p>${esc(r.Reason)}</p><div class="actions">${r.CanResume ? btn("guard:resume:" + r.Token, "Resume now", "", "primary") : ""}${r.CanExclude && !g.ExclusionsFull ? btn("guard:exclude:" + r.Token, r.Decision === "Held" ? "Keep paused" : "Exclude") : ""}${r.Waiting ? btn("guard:cancel:" + r.Token, "Cancel submission") : ""}${r.Detached && !g.Locked ? (canPick({ kind: r.Kind }) ? btn("guard:attach:" + r.Token, "Reattach original", "plus", "primary") : "") + btn("guard:forget:" + r.Token, "Forget receipt") : ""}</div></div>`,
   )
   .join("")}
 ${g.History.length ? `<details id="guard-log"><summary>Action history · ${g.History.length}</summary>${g.History.map((h) => `<div class="guard-row"><b>${clientLabel(h.Kind)} · ${esc(h.Action)} · ${esc(h.Result)}</b><p>${esc(h.Reason)} · ${stamp(h.At)}</p><small>Job ${esc(h.Token.slice(0, 10))} · ${h.Need ? size(h.Need) + " estimated" : "Peak unknown"}${h.Parts?.length || !h.Need ? "" : " · " + size(h.Available) + " budget"}</small>${driveBudgets(h)}</div>`).join("")}</details>` : ""}
 </section>`;
}
function canPick({ kind, receipt }) {
  const g = data?.Protection;
  return page === "connections" && !data?.Degraded && !g?.Locked && ["automatic", "managed"].includes(g?.Modes[kind]) &&
    data.Connections.some((c) => c.Kind === kind && c.BufferGB > 0) &&
    (!receipt || g.Rows.some((r) => r.Detached && r.Kind === kind && r.Token === receipt));
}
function pickDescriptor(kind, receipt = "") {
  // An ordinary poll can run while the native picker is open. Revocation
  // permanently invalidates this choice, even after a later sign-in or rearm.
  const selection = { kind, receipt };
  if (!canPick(selection)) return;
  pendingFile = selection;
  const input = document.createElement("input");
  input.type = "file";
  input.accept = kind === "qb" ? ".torrent" : ".nzb";
  input.onchange = () => {
    if (pendingFile !== selection) return;
    run(async () => {
      const file = input.files[0];
      if (!file) return;
      if (file.size > 1048576) throw Error("Choose a descriptor up to 1 MiB.");
      if (
        !confirm(
          "Submit this trusted file to " +
            clientLabel(kind) +
            " automatically once it fits? Check for duplicates and keep the original. Only a private receipt survives a restart.",
        )
      )
        return;
      const bytes = new Uint8Array(await file.arrayBuffer());
      if (pendingFile !== selection || !canPick(selection)) return;
      pendingFile = null;
      let binary = "";
      for (let i = 0; i < bytes.length; i += 8192)
        binary += String.fromCharCode(...bytes.subarray(i, i + 8192));
      await request("stage", { Kind: kind, Action: "stage", Token: receipt, Name: file.name, File: btoa(binary) });
      await refresh(true);
    });
  };
  input.click();
}
async function controlAction(k) {
  const [, action, id] = k.split(":");
  if (action === "prune") {
    if (confirm("Clear exclusions missing from your saved queues? This includes disconnected clients and jobs whose identity changed. Those jobs may be controlled if you re-enable protection. No client jobs or files will be changed.")) {
      await request("control", { Action: "prune" });
      await refresh(true);
    }
    return;
  }
  if (action === "pick") return pickDescriptor(id);
  if (action === "attach") {
    const row = data.Protection.Rows.find((r) => r.Detached && r.Token === id);
    if (row) return pickDescriptor(row.Kind, row.Token);
    return;
  }
  if (action === "forget") {
    if (confirm("Forget this receipt? Files and client jobs will stay unchanged.")) {
      await request("control", { Action: "cancel", Token: id });
      await refresh(true);
    }
    return;
  }
  const questions = {
    managed:
      "Allow automatic pauses, restarts and queued submissions? Use only dedicated headless clients in a private network namespace. DiskBeacon must have exclusive control. No native UI, other automation or schedules. Use Keep paused here to override a hold.",
    automatic:
      "Allow automatic submission of files queued here and individual protective pauses? Confirm this is the only controller, the paths share the marked drive, and there are no untracked writers or schedules.",
    pause:
      "Allow individual pauses on this mapped client? Keep native safeguards enabled. Recovery requires your confirmation.",
    resume: "Resume this specific held job now if it still fits? Check that nobody else wants it paused.",
    review:
      "Have you reconciled this command with the actual client? This clears the lock and leaves all automation off.",
    exclude: "Exclude this job from protection? This also leaves any existing pause in place.",
  };
  let question = questions[action] || "";
  if (
    ["automatic", "managed", "pause", "preview", "monitor", "disable"].includes(action) &&
    data.Protection.Rows.some((r) => r.Waiting && (!id || r.Kind === id))
  )
    question += " Changing mode keeps only receipts. You will need the original files again. Continue?";
  if (question && !confirm(question.trim())) return;
  await request("control", { Action: action, ...(id?.length === 64 ? { Token: id } : { Kind: id }) });
  await refresh(true);
}
function connections() {
  if (choice) {
    const p = options.find((p) => p.Kind === choice);
    return `<section class="card stack"><h2>${esc(names[choice])}</h2><p>${p ? esc(p.URL) : "Configure an approved URL and secret file in the server configuration, then restart DiskBeacon."}</p>
 ${p ? `<div class="actions">${btn("test", "Test connection", "activity", "primary")}${tested ? pill("Verified") : ""}</div>` : ""}
 ${
   tested
     ? `<div class="note">${choice === "ntfy" ? "Server reachable. Only a separate test notification verifies permission to publish. Saving enables incident notifications." : "Monitor only. No queue controls are enabled. Mapped drive · " + esc(p.Volume)}</div>
 <div class="actions">${choice === "ntfy" ? btn("send", "Send test notification") : ""}${btn("saveLink", "Save connection", "", "primary")}</div>`
     : ""
 }
 <p class="error" role="alert"></p><div>${btn("back", "Back")}</div></section>`;
  }
  if (options.length || options.picker) {
    return `<section class="card stack"><h2>Add connection</h2><p>Choose an integration. Endpoints are approved in the server configuration.</p>
 <div class="actions">${Object.keys(names)
   .filter((k) => !data.Connections.some((c) => c.Kind === k))
   .map((k) => btn("choose-" + k, names[k], "plus"))
   .join("")}</div>
 <div>${btn("back", "Cancel")}</div></section>`;
  }
  return `<section class="card stack">
 ${data.Pending ? '<p class="note" role="status">Connection checks incomplete. Some readings or controls may be unavailable.</p>' : ""}
 ${data.Connections.length ? data.Connections.map((c, i) => `<div class="data-row" role="group" aria-labelledby="connection-${i}"><b id="connection-${i}">${esc(c.Kind === "ntfy" ? "ntfy" : c.Kind === "qb" ? "qBittorrent" : "SABnzbd")}</b><span>${esc(modeLabel[data.Protection?.Modes[c.Kind]] || c.Status)}</span>${btn("off-" + c.Kind, "Disconnect", "", "danger")}</div>`).join("") : data.Pending ? "" : `<div class="blank"><span class="bubble">${icon("drive")}</span><div><h2>Storage only</h2><p>Your drive checks and local alerts work independently.</p></div></div>`}
 <div>${data.Connections.length < 3 ? btn("add", "Add connection", "plus", "primary") : ""}</div><p class="error" role="alert"></p></section>${protection()}`;
}
function navigate(p) {
  jobPage = 0;
  pendingFile = null;
  page = p;
  choice = null;
  tested = false;
  options = [];
  render();
  $("#content").focus({ preventScroll: true });
  window.scrollTo(0, 0);
}
async function run(fn) {
  if (busy) return;
  busy = true;
  sequence++;
  try {
    await fn();
  } catch (err) {
    if (err === superseded || !$("#signout").hidden) return;
    const el = $("#entry").hidden ? $(".error") : $("#auth-error");
    if (el) {
      el.textContent = err.message;
      if (el.classList.contains("error")) {
        el.tabIndex = -1;
        el.focus();
      }
    } else notice(err.message);
  } finally {
    busy = false;
  }
}
$("#login").onsubmit = (e) => {
  e.preventDefault();
  run(async () => {
    const fields = e.target.elements;
    const credentials = { Username: fields.username.value.trim(), Password: fields.password.value };
    const setup = !fields.key.disabled;
    if (setup) {
      if (credentials.Password !== fields.repeat.value) {
        fields.repeat.focus();
        throw Error("The passwords don’t match. Try again.");
      }
      credentials.Key = fields.key.value.trim();
    }
    await request(setup ? "setup" : "login", credentials);
    e.target.reset();
    $("#auth-error").textContent = "";
    await refresh(true);
  });
};
$("#logout").onclick = signOut;
$("#end-session").onclick = signOut;
$("#retry-dashboard").onclick = () => {
  if (!polling) refresh(true);
};
$("#retry-logout").onclick = signOut;
$("#session").addEventListener("change", (e) => {
  if (e.target.id === "picker") {
    jobPage = 0;
    selected = e.target.value;
    render();
  }
});
$("#panel").addEventListener("submit", (e) => {
  e.preventDefault();
  if (e.target.id !== "rules") return;
  run(async () => {
    const r = Object.fromEntries(new FormData(e.target));
    for (const k in r) if (k !== "Unit") r[k] = Number(r[k]);
    await request("rules", { ID: selected, Rules: r });
    page = "overview";
    await refresh(true);
    notice("Drive rules saved");
  });
});
$("#session").addEventListener("click", (e) => {
  const b = e.target.closest("button");
  if (!b || busy) return;
  const { page: p, id, action: k } = b.dataset;
  if (p) return navigate(p);
  if (id) {
    jobPage = 0;
    selected = id;
    sortGrowth = false;
    render();
    return;
  }
  if (!k) return;
  if (k === "jobs-prev" || k === "jobs-next") {
    jobPage += k === "jobs-next" ? 1 : -1;
    render();
    $("#job-range").focus();
    return;
  }
  run(async () => {
    if (k === "protection") return navigate("connections");
    if (k.startsWith("guard:")) return controlAction(k);
    if (k === "rules" || k === "overview") {
      navigate(k);
      return;
    }
    if (k === "scan" || k === "cancel") {
      await request(k, { ID: selected });
      await refresh(true);
      return;
    }
    if (k === "growth" || k === "size") {
      sortGrowth = k === "growth";
      render();
      return;
    }
    if (k === "back") {
      navigate("connections");
      return;
    }
    if (k === "add") {
      names = { ntfy: "ntfy", qb: "qBittorrent", sab: "SABnzbd" };
      options = await request("providers");
      options.picker = true;
      render();
      return;
    }
    if (k.startsWith("choose-")) {
      choice = k.slice(7);
      tested = false;
      render();
      return;
    }
    const op = k.startsWith("off-") ? "disconnect" : k === "saveLink" ? "save" : k;
    if (
      ["save", "disconnect"].includes(op) &&
      (op === "disconnect" ? k.slice(4) : choice) !== "ntfy" &&
      data.Protection &&
      Object.keys(data.Protection.Modes).length &&
      !confirm(
        "Changing a download connection turns off all protection and keeps only receipts for waiting files. Continue?",
      )
    )
      return;
    if (op === "test") {
      tested = false;
      render();
    }
    await request("connection", { ID: op === "disconnect" ? k.slice(4) : choice, Action: op });
    if (op === "test") {
      tested = true;
      render();
      return;
    }
    if (op === "send") {
      notice("Test accepted by the server");
      return;
    }
    options = [];
    choice = null;
    tested = false;
    await refresh(true);
    notice(op === "save" ? "Connection saved" : "Disconnected");
  });
});
let locked = false;
try { locked = localStorage.getItem(pendingKey) === "1"; } catch {}
if (locked) lockView(true);
else refresh(true);
setInterval(() => refresh(), 5000);
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) refresh();
});
