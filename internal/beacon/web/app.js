"use strict";
const $ = (q) => document.querySelector(q);
const paths = {
  overview: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  rules: "M4 6h7m4 0h5M4 18h3m4 0h9M4 12h10m4 0h2M11 4v4M7 16v4M15 10v4",
  connections: "M8 3v5m8-5v5M5 8h14v2a7 7 0 0 1-14 0zM12 17v4",
  server: "M3 4h18v6H3zM3 14h18v6H3zM7 7h1m-1 10h1",
  edit: "M16 4l4 4M4 16 17 3a1 1 0 0 1 1.5 0L21 5.5A1 1 0 0 1 21 7L8 20l-5 1z",
  sun: "M16 12a4 4 0 1 1-8 0 4 4 0 1 1 8 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1",
  moon: "M20 15a9 9 0 1 1-11-11 9 9 0 0 0 11 11z",
  exit: "M10 4H4v16h6M9 12h12m-5-5 5 5-5 5",
  drive: "M3 13l3-9h12l3 9M3 13h18v7H3zM6 16.5h1m3 0h1",
  good: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M7 12l3 3 7-7",
  warn: "M12 3 2 21h20zM12 10v4m0 3v.1",
  scan: "M3 7V3h4m10 0h4v4M3 17v4h4m10 0h4v-4M3 12h18",
  activity: "M2 12h5l4-9 4 18 3-9h4",
  folder: "M3 5h7l2 3h9v12H3z",
  refresh: "M20 6v5h-5M4 18v-5h5M20 11a8 8 0 0 0-14-4M4 13a8 8 0 0 0 14 4",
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
      : s === "Checking" || s === "Monitoring"
        ? "neutral"
        : "";
const label = (s) => (s === "Normal" ? "Observed" : s);
const pill = (s) => `<span class="badge ${tone(s)}">${esc(label(s))}</span>`;
const btn = (action, text, symbol = "", style = "secondary", pressed) =>
  `<button type="button" class="${style}" data-action="${esc(action)}"${pressed === undefined ? "" : ` aria-pressed="${pressed}"`}>${symbol ? icon(symbol) : ""}${esc(text)}</button>`;
const pct = (v) => (v.Total ? (v.Used / v.Total) * 100 : 0);
const unavailable = (v) => ["Stale", "Unavailable", "Checking"].includes(v.State);
// This affects presentation only. Scan and client checks use the real state.
const displayState = (v) => v.WarningsOff && !unavailable(v) ? "Monitoring" : v.State;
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
function clearNotice() {
  clearTimeout(toast);
  $("#notice").hidden = true;
  $("#notice").textContent = "";
}
function notice(msg) {
  clearTimeout(toast);
  $("#notice").textContent = msg;
  $("#notice").hidden = false;
  toast = setTimeout(() => ($("#notice").hidden = true), 3600);
}
const pendingKey = "beacon.signoutPending";
const superseded = new Error("Request superseded");
function signedOut(setup = false, locked = false, pairing = "") {
  closeSharing(false);
  // Retire outstanding dashboard reads before clearing private DOM and state.
  sequence++;
  closeFolderPicker(false);
  closeDrives(false);
  clearWelcome();
  closeServerSettings(false);
  polling = false;
  pendingFile = null;
  jobPage = 0;
  clearTimeout(toast);
  $("#notice").hidden = true;
  $("#reconnect").hidden = true;
  $("#signout").hidden = !locked;
  const expired = setup && pairing === "expired";
  const paired = setup && pairing === "ready";
  $("#pair-expired").hidden = !expired;
  $("#login").hidden = locked || expired;
  $("#pair-choose").hidden = $("#pair-help").hidden = !paired;
  $("#legacy-help").hidden = paired;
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
  historyView = null;
  selected = null;
  editor = choice = null;
  page = "overview";
  const form = $("#login");
  form.reset();
  $("#auth-error").textContent = "";
  $("#code-help").open = $("#pair-manual").open = false;
  announce("#pair-status", "");
  $("#auth-title").textContent = setup ? "Create your admin account" : "Welcome back";
  $("#auth-hint").textContent = paired
    ? "Use your private Portainer file or paste the code. It expires 15 minutes after startup."
    : setup
    ? "Use the private code from your server just once."
    : "Sign in to your storage dashboard.";
  form.querySelectorAll(".setup-only").forEach((el) => (el.hidden = !setup));
  form.elements.key.disabled = form.elements.repeat.disabled = !setup;
  form.elements.password.autocomplete = setup ? "new-password" : "current-password";
  form.querySelector("button[type=submit]").textContent = setup ? "Create account" : "Sign in";
  if (expired) return $("#pair-check").focus();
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
    signedOut(result.setup === true, false, result.pairing);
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
      mode: "same-origin", redirect: "error", credentials: "same-origin",
      headers: {
        "X-DiskBeacon": "1", "Content-Type": "application/json",
        ...(path === "dashboard" && historyView?.days > 7 && page === "overview" &&
          historyView.id === selected ? { "X-DiskBeacon-History": selected } : {}),
      },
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
  if (path === "setup" && res.status === 410) {
    signedOut(true, false, "expired");
    throw superseded;
  }
  if (res.status === 401 && typeof result.setup === "boolean") {
    if (path === "logout") return result;
    signedOut(result.setup, false, result.pairing);
  }
  if (!res.ok) throw Object.assign(Error(result.error || "Unable to complete the request."), { status: res.status });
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
    if (historyView) historyView.loading = false;
    checkFolderPicker();
    updateDriveDialog();
    if (pendingFile && !canPick(pendingFile)) pendingFile = null;
    if (!vol()) {
      // Never rebind an open form to a different drive.
      if (page === "rules") {
        page = "overview";
        notice("Drive no longer configured. Unsaved rules were discarded.");
      }
      jobPage = 0;
      selected = (
        data.Volumes.find((v) => tone(displayState(v)) === "bad") ||
        data.Volumes.find((v) => tone(displayState(v)) === "warn") ||
        data.Volumes[0]
      )?.ID;
    }
    if (data.Welcome && !data.Readonly && !data.Degraded && !data.Protection && !data.Pending &&
        $("#session").hidden) return showWelcome();
    if (welcomeDraft) clearWelcome();
    if (data.Readonly && page !== "overview") return navigate("overview");
    // Keep an active editor intact, but refresh the drive rail, status
    // and all queue controls even when a connection check is incomplete.
    render(!force && $("#entry").hidden && (page === "rules" || (page === "connections" && !!choice)));
  } catch (e) {
    if (seq !== sequence) return;
    if (data) {
      pendingFile = null;
      closeSharing(false);
      closeFolderPicker(false);
      updateDriveDialog(true);
      if (welcomeDraft) return welcomeControls(true);
      announce("#warnings", "Connection lost. All displayed readings are stale.");
      announce("#status", "Offline");
      $("#status").className = "";
      $("#tabs").inert = true;
      $("#host").inert = true;
      if ($("#server-dialog").open) {
        serverControls(false);
        announce("#server-status", "Connection lost. Your draft is here. Wait for the dashboard to reconnect.");
      }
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
  if (shareDraft && (selected !== shareDraft.id || data.Management?.Revision !== shareDraft.revision ||
      !canGuideSharing(vol()))) closeSharing(false);
  const focus = document.activeElement;
  const focusKey = ["action", "id", "page"].find((key) => focus.dataset[key]);
  const disclosure = focus.matches("summary") && focus.parentElement.id;
  const entering = !$("#entry").hidden;
  const open = Array.from(document.querySelectorAll("details[open]")).map((d) => d.id);
  const v = vol();
  if (page !== "overview" || !v || unavailable(v) || selected !== historyView?.id ||
      !driveEntry(data.History, selected)) historyView = null;
  $("#entry").hidden = true;
  $("#reconnect").hidden = true;
  $("#session").hidden = false;
  $("#logout").hidden = data.Readonly;
  renderHost();
  $("#host").inert = false;
  if ($("#server-dialog").open) {
    if (data.Readonly) closeServerSettings(false);
    else {
      serverControls(!data.Degraded);
      announce("#server-status", data.Degraded ? "Local storage is unavailable. Changes are suspended." : "");
    }
  }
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
    ["Warning", "Critical", "Unavailable", "Stale", "Recovering"].includes(displayState(x)),
  ).length;
  announce("#status", errors
    ? `${errors} ${errors === 1 ? "drive needs" : "drives need"} attention`
    : !v
      ? data.Discovery ? "No monitored drives" : "No drives configured"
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
      page === "connections" ? connections() : !v ? empty() : page === "rules" ? rules(v) : overview(v) + discoveryPanel();
  if (!keepEditor && editor) serviceStep();
  if (page === "rules" && v) checkDraft(v);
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
  } else if (focus.id === "timeline") target = $("#timeline");
  else if (focus.id === "picker") target = $("#picker");
  else if (focus.id === "job-range") target = $("#job-range");
  if (target?.hidden && focus.dataset.action?.startsWith("reading-")) target = $("#timeline");
  if (target) target.focus({ preventScroll: true });
  else if (entering || !focus.isConnected) $("#content").focus();
}
function accessNeeded(item) {
  return data.Management?.Rows.some(row => row.Mode === "access" && row.Relative === item.Name);
}
function detectedRow(item) {
  const hint = accessNeeded(item) ? "Needs access" : item.Filesystem;
  return `<li class="spread"><span class="row">${icon("drive")}<bdi>${esc(item.Name)}</bdi></span><small>${esc(hint)}</small></li>`;
}
function discoverySummary(d) {
  if (d.Offline) return "Discovery unavailable · Storage reader offline";
  if (d.Unavailable) return "Discovery unavailable";
  if (d.Refreshing) return "Refreshing drive access…";
  if (d.Checking) return "Checking for storage…";
  const n = d.Items.length;
  if (!n) return d.Limited ? "Some locations hidden" : "No additional storage found";
  if (d.Host) return n + (n === 1 ? " drive detected" : " drives detected");
  return n + (n === 1 ? " location found" : " locations found");
}

function arrivals() {
  const count = data.Management?.Rows.filter(r => r.New && r.Mode === "available" && r.Available).length;
  return count && !data.Discovery?.Unavailable && !data.Degraded
    ? `<div class="note arrivals" role="status"><b>New storage detected</b> · ${count} to review</div>` : "";
}
function discoveryPanel() {
  const d = data.Discovery;
  if (!d || data.Readonly) return "";
  const previous = !d.Checked.startsWith("0001");
  const rows = d.Items.map(detectedRow);
  const summary = discoverySummary(d);
  const content = `<div class="stack">
    ${d.Refreshing && !d.Unavailable ? '<p class="note">Preparing new storage. The reader will reconnect automatically. You can leave this page.</p>' : ""}
    ${d.Unavailable && d.Host ? '<p class="note">Check that the storage reader is running in Portainer. DiskBeacon will retry automatically.</p>' : ""}
    ${d.Unavailable ? `<p class="note">${previous ? "Showing the last successful check. These locations may have changed." : "Couldn’t read the list of mounts. Try refreshing in a moment."}</p>` : ""}
    ${rows.length ? `<ul aria-label="Unmonitored storage">${rows.join("")}</ul>` : ""}
    ${d.Limited ? '<p class="note">Some locations are hidden. Only 64 unambiguous names can be listed. If a drive is missing, check its mount and shared folders, then refresh.</p>' : ""}
    <div class="spread"><small>${previous ? "Checked " + stamp(d.Checked) : "No confirmed reading"}</small>
    <button class="secondary" data-action="discover" aria-disabled="${d.Checking}">${icon("refresh")}Refresh</button></div>
    <details id="discovery-help"><summary>Which drives appear here?</summary>
      ${d.Host ? `<p>DiskBeacon checks for mounted drives every 10 minutes, even with this page closed. Select a drive to measure its space. Locations can share capacity.</p>
      <p>New mounts in shared folders can appear automatically. If a location stays unavailable, check the reader and its read-only shares in Portainer.</p>` : `<p>DiskBeacon checks for mounted filesystems under your storage folder every 10 minutes. In Docker, only mounts shared with this container are visible.</p>
      <p>Names are relative to that folder. Locations can share space. Choose Manage drives to start monitoring.</p>`}
    </details></div>`;
  if (!data.Volumes.length)
    return `<section class="card stack discovery"><h2>Storage discovery</h2><p>${summary}${d.Checking && !d.Unavailable ? "" : "."} Monitoring is off.</p>${arrivals()}${data.Management ? btn("manage", "Manage drives", "drive", "primary") : ""}${content}</section>`;
  return `<details class="card discovery" id="discovery-list"><summary>Other storage · ${summary}</summary>${content}</details>`;
}

function empty() {
  if (data.Discovery && !data.Readonly) return discoveryPanel();
  return `<section class="card stack"><div class="bubble">${icon("drive")}</div><h2>Add your first drive</h2><p>Set a volume name, ID and absolute path in your configuration, then restart DiskBeacon. For containers, map that directory read-only.</p><code>{"ID":"data","Name":"Data","Path":"/storage/data"}</code><p>No paths are selected automatically.</p></section>`;
}
function rail(v) {
  const list = data.Volumes.map(
    (
      x,
    ) => `<button class="drive" data-id="${esc(x.ID)}" aria-pressed="${v.ID === x.ID}"><span class="spread"><span class="row">${icon("drive")}<b>${esc(x.Name)}</b></span>${pill(displayState(x))}</span>
 <span class="bar ${tone(displayState(x))}"><span style="display:block;width:${pct(x)}%;height:100%;background:${unavailable(x) ? "transparent" : tone(displayState(x)) === "bad" ? "#eb735d" : tone(displayState(x)) === "warn" ? "#d89432" : "#0a9c84"}"></span></span>
 <span class="spread meta"><strong>${unavailable(x) ? esc(x.Reason || "Checking") : size(x.Available) + " free"}</strong>${x.Total && !unavailable(x) ? "of " + size(x.Total) : ""}</span></button>`,
  ).join("");
  return `<section class="card desktop drives"><div class="spread"><h2>Drives</h2><span class="count">${data.Volumes.length}</span></div>${list}</section>
 <section class="card desktop mini"><h3 class="row">${icon("activity")} Monitoring</h3>
 <div class="spread"><span>Space checks</span><b>Every ${v.Rules.Interval}s</b></div>
 <div class="spread"><span>Last reading</span><b>${v.Total ? ago(v.Age) : "None"}</b></div>
 ${data.Readonly || v.Managed ? "" : `<div class="spread"><span>Folder scans</span><b>${data.Scanning ? "Scanning" : "On demand"}</b></div>`}</section>
 ${data.Volumes.length > 1 ? `<div class="mobile"><select aria-label="Drive" id="picker">${data.Volumes.map((x) => `<option value="${esc(x.ID)}" ${v.ID === x.ID ? "selected" : ""}>${esc(x.Name)} · ${unavailable(x) ? label(displayState(x)) : size(x.Available) + " free · " + label(displayState(x))}</option>`).join("")}</select></div>` : ""}
 ${page === "overview" && data.Management && data.Discovery && !data.Readonly ? arrivals() + btn("manage", "Manage drives", "drive") : ""}`;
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
      !v.WarningsOff && free <= threshold(v.Rules.Critical)
        ? "#ff876f"
        : !v.WarningsOff && free <= threshold(v.Rules.Warning)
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
// Drive IDs are user-defined. An inherited method is never a reading.
function driveEntry(map, id) {
  return map && Object.hasOwn(map, id) ? map[id] : undefined;
}
function overview(v) {
  const r = v.Rules,
    off = unavailable(v),
    scan = data.Scanning === v.ID;
  const quiet = v.WarningsOff && !off;
  const detail = quiet ? "Low-space warnings off" : v.Reason || (v.State === "Checking" ? "Sampling storage" : "Above the warning limit");
  const sub = off
    ? v.Total
      ? `Last recorded ${size(v.Available)} free · ${ago(v.Age)}`
      : v.Managed ? "" : "No previous reading"
    : quiet ? `Checked ${ago(v.Age)}` : `Warn at ${limit(v, r.Warning)} · Critical at ${limit(v, r.Critical)} · Checked ${ago(v.Age)}`;
  const state = quiet ? "Monitoring" : v.State === "Normal" ? "Capacity observed" : v.State;
  // A new selection initially uses its location as its display name.
  const subtitle = v.Managed && v.Name === v.Path
    ? data.Management?.Rows?.find(row => row.ID === v.ID)?.Filesystem
    : v.Path;
  const managed = v.Managed && data.Management?.Rows?.find(row => row.ID === v.ID);
  const scanRow = managed?.Insights && managed;
  const action = managed?.Mode === "review"
    ? btn("review-drive", "Review drive", "drive", "primary")
    : managed && off && data.Discovery?.Host
      ? btn("retry-storage", data.Discovery.Checking ? "Checking storage…" : data.Discovery.Offline ? "Retry reader" : "Refresh storage", "refresh")
      : btn("rules", "Drive rules", "rules");
  const canScan = !v.Managed || scanRow;
  const scanLabel = scanRow?.Selected ? `Scan selected (${scanRow.Selected})` : scanRow ? (scanRow.System ? "Scan all shared" : "Scan whole drive")
    : driveEntry(data.Scans, v.ID) ? "Scan again" : "Scan folders";
  const scanAction = !canScan ? "" : scan
    ? btn("cancel", "Cancel scan", "", "primary")
    : scanPause(v)
      ? ""
      : btn(scanRow?.Selected ? "scan-saved" : "scan", scanLabel, "scan", "primary");
  return `<section class="hero">${gauge(v)}<div class="info"><div><div class="condition row ${tone(displayState(v))}">${icon(quiet ? "drive" : tone(displayState(v)) ? "warn" : "good")}${esc(state)}</div>
 <h2>${esc(v.Name)}</h2>${subtitle ? `<code>${esc(subtitle)}</code>` : ""}</div>
 <div class="callout"><b>${esc(detail)}</b>${sub ? `<small>${esc(sub)}</small>` : ""}</div>
 ${data.Readonly ? "" : `<div class="actions">${v.Managed ? "" : scanAction}${action}</div>`}
 </div></section>
 ${v.Pinned && !off ? `<p class="note">Container reading only. A direct bind can stay visible after host unmount. Download commands require a verified child mount.</p>` : ""}
 ${off ? "" : capacity(v)}
 ${!data.Readonly && canScan ? folders(v, v.Managed ? scanAction : "") : scanAccess(v, managed)}
 ${data.Readonly ? "" : activity(v) + (v.Managed ? "" : projection(v))}
 `;
}
function capacity(v) {
  const alias = data.Volumes.filter((x) => v.Pool && x.Pool === v.Pool && x.ID !== v.ID);
  const stats = [
    ["Used", size(v.Used)],
    ["Reserved", size(v.Reserved)],
    ["Free inodes", v.Inodes ? v.FreeInodes.toLocaleString() : "Unavailable"],
  ];
  return `<section class="card"><div class="spread"><h2>Capacity</h2><span class="meta">${icon("clock")} Every ${v.Rules.Interval}s</span></div>
 <div class="stats">${stats.map(([a, b]) => `<div class="stat"><small>${a}</small><b>${b}</b></div>`).join("")}</div>
 ${!data.Readonly && driveEntry(data.History, v.ID) ? chart(v) : ""}
 <details id="identity"><summary>How this drive is measured</summary>
 <p>DiskBeacon sees the space available to its monitoring account. Writer permissions, quotas and the current host mount are unverified. Reserved space is free space unavailable to this account.</p>
 <p>${v.RequireMount ? "Mount root required. " : ""}${v.Marker ? "Operator marker present. " : ""}${alias.length ? "Same observed device as " + alias.map((x) => esc(x.Name)).join(", ") + "." : ""}</p>
 ${v.Managed ? "<p>Use Manage drives to change monitoring and see which features are available.</p>" : ""}
 <small>Last reading · ${stamp(v.Good)}</small></details>
 </section>`;
}
// The cursor is a saved timestamp, never an index into a rolling window.
// Its lifetime is limited to this visit to a verified drive.
let historyView = null;
const periods = [[1,"24h"], [7,"7d"], [30,"30d"], [365,"1y"]];
const dayMS = 86400000;
function chartPoints(v, days) {
  const end = Date.parse(data.AsOf || v.Checked || v.Good);
  const daily = days > 7;
  const start = daily ? (Math.floor(end / dayMS) - days + 1) * dayMS : end - days * dayMS;
  const series = daily ? data.Trend?.ID === v.ID && data.Trend.Points : driveEntry(data.History, v.ID);
  const points = [];
  if (!Array.isArray(series)) return points;
  for (const p of series) {
    const time = Date.parse(p.Time);
    if (!Number.isFinite(time) || time > end || (daily ? time < start : time <= start)) continue;
    if (p.Total !== v.Total) points.length = 0;
    else points.push({ time, free: p.Available });
  }
  return points;
}
function readingText(point) {
  const at = new Date(point.time).toLocaleString(undefined, {dateStyle:"medium", timeStyle:"short"});
  return size(point.free) + " free · " + at;
}
function chart(v) {
  if (!historyView || historyView.id !== v.ID) historyView = { id: v.ID, days: 7 };
  const { days, time } = historyView;
  if (historyView.total !== v.Total) {
    historyView.total = v.Total;
    historyView.free = null;
    historyView.anchor = null;
  }
  const points = chartPoints(v, days);
  const first = points[0], last = points.at(-1);
  const diff = last && last.free - first.free;
  const summary = points.length < 2 ? "" : days > 7 ? "Low " + size(Math.min(...points.map(p => p.free))) :
    (diff >= 0 ? "+" : "−") + size(Math.abs(diff));
  const change = summary ? `<span>${summary}</span>` : "";
  const buttons = periods.map(([n, label]) => btn("range-" + n, label, "", "period", n === days)).join("");
  const heading = `<div class="spread"><h3>Available space</h3>${change}</div>
    <div class="periods" role="group" aria-label="History range">${buttons}</div>`;
  let body;
  if (points.length < 2) {
    historyView.time = null;
    historyView.points = [];
    historyView.anchor = null;
    const empty = days > 7 && data.Trend?.ID !== v.ID
      ? (historyView.loading ? "Loading history…" : "Longer history unavailable.")
      : "No saved readings in this range.";
    const hint = first ? "The graph starts with a second saved reading." :
      days <= 7 && !data.Degraded ? "Only changes are saved. Try a longer range." : "";
    body = `<p class="meta">${first ? readingText(first) : empty}</p>${hint ? `<p>${hint}</p>` : ""}`;
  } else {
    const lo = Math.min(...points.map(p => p.free)), hi = Math.max(...points.map(p => p.free));
    const span = last.time - first.time;
    const runs = [];
    let prior;
    for (const p of points) {
      p.x = (p.time - first.time) / Math.max(1, span);
      p.y = 85 - (p.free - lo) / Math.max(1, hi - lo) * 70;
      // Do not draw a line through long gaps in the saved changes.
      if (!prior || (days > 7 ? Math.floor(p.time / dayMS) - Math.floor(prior.time / dayMS) > 1
                              : p.time - prior.time > dayMS / 4 + 1000)) runs.push([]);
      runs.at(-1).push(p);
      prior = p;
    }
    const plot = runs.map(run => {
      const curve = run.map(p => `${p.x * 600},${p.y}`).join(" ");
      if (run.length === 1) return `<circle cx="${run[0].x * 600}" cy="${run[0].y}" r="3" fill="var(--chart)"/>`;
      return `<polygon fill="#16b8a119" points="${run[0].x * 600},100 ${curve} ${run.at(-1).x * 600},100"/><polyline fill="none" stroke="var(--chart)" stroke-width="2.5" points="${curve}"/>`;
    }).join("");
    const i = points.findIndex(p => p.time === time && historyView.free === p.free);
    const anchor = historyView.anchor;
    if (anchor && !points.some(p => p.time === anchor.time && p.free === anchor.free))
      historyView.anchor = null;
    if (i < 0) historyView.time = null;
    historyView.points = points;
    const selectedPoint = points[i] || last;
    body = `<div id="timeline" tabindex="0" role="slider" aria-label="Saved available space. Low ${size(lo)}, high ${size(hi)}." aria-describedby="history-detail"
      aria-valuemin="0" aria-valuemax="${points.length-1}" aria-valuenow="${i < 0 ? points.length-1 : i}"
      aria-valuetext="${readingText(selectedPoint)}">
      <svg class="chart" aria-hidden="true" viewBox="0 0 600 100" preserveAspectRatio="none">${plot}</svg>
      <span class="cursor" style="left:${selectedPoint.x*100}%;--level:${selectedPoint.y}%" ${i < 0 ? "hidden" : ""}></span>
    </div>
    <div class="spread meta"><span>${stamp(first.time)}</span><span>${stamp(last.time)}</span></div>
    <div class="history-note" id="history-help">
      <button data-action="reading-prev" aria-label="Previous reading" aria-disabled="${i <= 0}" ${i < 0 ? "hidden" : ""}>‹</button>
      <span id="picked" aria-live="polite">${i < 0 ? "Tap the chart or use the arrow keys" : readingText(selectedPoint)}</span>
      <button data-action="reading-next" aria-label="Next reading" aria-disabled="${i === points.length - 1}" ${i < 0 ? "hidden" : ""}>›</button>
    </div>
    <details class="compare" id="compare-${esc(v.ID)}"><summary>Compare readings</summary>
      <div class="actions">${btn("reading-low", "Low " + size(lo))}
      ${btn("reading-high", "High " + size(hi))}</div>
      <p id="difference" aria-live="polite">${comparison(selectedPoint)}</p>
      ${btn("reading-pin", historyView.anchor ? "Clear comparison" : "Compare from here", "", "link")}
    </details>`;
  }
  return `<div class="chartbox">${heading}${body}
   <small id="history-detail">${days > 7 ? "Saved lows and highs per UTC day." : "Saved changes are at least 15 min apart."}</small></div>`;
}
function comparison(point) {
  const from = historyView.anchor;
  if (!from) return "Start at " + readingText(point);
  if (point.time === from.time) return "Pick another reading on the chart.";
  const diff = point.free - from.free;
  return (diff === 0 ? "No change" : size(Math.abs(diff)) + (diff > 0 ? " more free" : " less free"))
    + " compared with " + readingText(from);
}
function pickPoint(slider, index) {
  const p = historyView.points[index];
  historyView.time = p.time;
  historyView.free = p.free;
  $("#difference").textContent = comparison(p);
  const mark = slider.querySelector(".cursor");
  mark.hidden = false;
  mark.style.left = p.x * 100 + "%";
  mark.style.setProperty("--level", p.y + "%");
  slider.setAttribute("aria-valuenow", index);
  slider.setAttribute("aria-valuetext", readingText(p));
  $("#picked").textContent = readingText(p);
  for (const [action, end] of [["prev", 0], ["next", historyView.points.length - 1]]) {
    const button = $(`[data-action="reading-${action}"]`);
    button.hidden = false;
    button.setAttribute("aria-disabled", index === end);
  }
}
$("#panel").addEventListener("click", e => {
  const slider = e.target.closest("#timeline");
  if (!slider) return;
  const rect = slider.getBoundingClientRect();
  const x = (e.clientX - rect.left) / rect.width;
  const points = historyView.points;
  const i = points.reduce((best,p,j) => Math.abs(p.x-x) < Math.abs(points[best].x-x) ? j : best, 0);
  pickPoint(slider, i);
});
$("#panel").addEventListener("keydown", e => {
  if (e.target.id !== "timeline") return;
  const i = Number(e.target.getAttribute("aria-valuenow")), last = historyView.points.length - 1;
  const next = { ArrowLeft:i-1, ArrowDown:i-1, ArrowRight:i+1, ArrowUp:i+1,
                 PageDown:i-10, PageUp:i+10, Home:0, End:last };
  if (!Object.hasOwn(next, e.key)) return;
  e.preventDefault();
  pickPoint(e.target, Math.min(last, Math.max(0, next[e.key])));
});
// Expand only the saved snapshot. Labels never become path requests.
function scanChange(f) {
  return f.Previous == null ? "—" : (f.Bytes >= f.Previous ? "+" : "−") + size(Math.abs(f.Bytes - f.Previous));
}
function explorer(v, s) {
  const children = new Map();
  for (const [file, entries] of [[false, s.Branches], [true, s.Files]]) {
    for (const [index, item] of (entries || []).entries()) {
      const path = file ? item.Name : item.Name.slice(0, -1);
      const parent = path.slice(0, path.lastIndexOf("/") + 1);
      if (!children.has(parent)) children.set(parent, []);
      children.get(parent).push({ ...item, index, file });
    }
  }
  const stampID = esc(v.ID + "-" + s.At);
  const draw = (f, root) => {
    const name = f.Name.slice(root.length);
    const group = children.get(f.Name);
    const text = `<bdi>${esc(name)}</bdi>`;
    const growth = scanChange(f);
    const detail = `<b>${size(f.Bytes)}${root && f.Previous != null ? `<small> · ${growth}</small>` : ""}</b>`;
    const label = root ? `<span class="spread">${text}${detail}</span>` :
      `<span class="folder"><span class="row"><em style="background:${f.color}"></em>${text}</span>${detail}<span>${growth}</span></span>`;
    if (!group || f.file) return label;
    const id = "branch-" + stampID + "-" + (root ? "b" : "r") + f.index;
    return `<details class="branch" id="${id}"><summary>${label}</summary>
      <div class="inside">${group.sort((a,b) => b.Bytes-a.Bytes).map(child => draw(child, f.Name)).join("")}</div></details>`;
  };
  return f => draw(f, "");
}
// The server decides whether the drive is safe. Rounded values are for display only.
function freeLimit(v, name) {
  const n = v.Rules[name];
  return v.Rules.Unit === "%" && v.Total ? `${size(v.Total * n / 100)} (${n}%)` : limit(v, n);
}
function pressureMessage(v) {
  const inode = v.Inodes > 0 && v.FreeInodes * 100 <= v.Inodes * 5;
  const cause = v.Reason === "Very few free inodes"
    ? "Free inodes reached the 2% critical limit."
    : v.Reason === "Below recovery limit" ? "The drive is still below its safety margin."
    : `The critical limit is ${freeLimit(v, "Critical")}.`;
  const remaining = inode ? ` · ${v.FreeInodes.toLocaleString()} free inodes` : "";
  const needed = inode ? " and free inodes above 5%" : "";
  return `Scanning is paused. ${size(v.Available)} available${remaining}. ${cause} To scan again, clear the warning limits with free space above ${freeLimit(v, "Warning")}${needed}.`;
}
function reviewLimits(v) {
  return v.State === "Critical" && !data.Degraded && !data.Readonly
    ? `<div class="actions">${btn("review-limits", "Review limits")}</div>` : "";
}
function scanPause(v) {
  if (v.State === "Critical") return pressureMessage(v);
  if (unavailable(v)) return "Wait for a current drive reading before scanning.";
  if (data.Degraded) return "Scanning is paused until DiskBeacon can save settings again.";
  if (data.Scanning && data.Scanning !== v.ID) return "Wait for the other scan to finish.";
  // Both timestamps come from the server. An operator's phone can be ahead or behind.
  const elapsed = Date.parse(data.AsOf) - Date.parse(driveEntry(data.Scans, v.ID)?.At);
  return elapsed >= 0 && elapsed < 5000 ? "Wait five seconds between scans." : "";
}

function scanReason(row) {
  switch (row?.ScanBlock) {
    case "disabled": return "Folder scans are disabled on the reader.";
    case "off": return "System folder sharing is off on the reader.";
    case "missing": return "No folders on this drive are shared with the reader.";
    case "access": return "The reader needs read-only access to this drive.";
    case "unsupported": return "This filesystem supports capacity checks only. Network drives can’t be scanned.";
    case "manual": return "This monitor tracks capacity only. Folder scans require the storage reader.";
    case "waiting": return "Waiting for a fresh storage list.";
    case "limit": return "There are too many storage locations to verify this scan safely.";
    case "conflict": return "The reader can’t verify all mounts inside this share. Check the mounts and refresh storage.";
    default: return data.Discovery?.Host ? "The reader couldn’t verify the shared folders on this drive." : "This monitor tracks capacity only. Folder scans require the storage reader.";
  }
}

// An add-only snippet for the standard Portainer stack. Never submit host
// paths, request them from the reader or infer grants from browser input.
const shareDialog = $("#share-dialog");
let shareDraft = null;
function canGuideSharing(v) {
  const row = v && data.Management?.Rows?.find(r => r.ID === v.ID);
  // Only a missing share can be fixed by adding a bind. Other blocks need
  // attention first, even if a previous reading allowed inspection.
  return page === "overview" && v?.Managed && !data.Scanning && data.Discovery?.Host && !data.Discovery.Offline &&
    !data.Discovery.Unavailable && !data.Readonly && !data.Degraded && !unavailable(v) &&
    row?.Mode === "watch" && (row.System || row.Relative === "System drive") &&
    (row.ScanBlock ? row.ScanBlock === "missing" : row.CanInspect);
}
function sharingAction(v) {
  return canGuideSharing(v) ? btn("more-shares", "Include more folders", "", "link") : "";
}
function readerEntries(text) {
  // Reject the whole paste. Truncating it could expose a parent directory.
  if (text.length > 1448) throw Error("Use at most eight paths of up to 180 characters.");
  const added = text.split("\n").filter(p => p.trim());
  if (added.length > 8) throw Error("Use up to eight extra locations.");
  const roots = ["/mnt", "/media", "/srv"];
  const system = /^(bin|boot|dev|etc|home|lib|lib32|lib64|libx32|opt|proc|root|run|sbin|sys|system|tmp|usr|var|snap|reader|inventory|sources)$/i;
  const sensitive = /^(docker\.sock|docker|containerd|portainer|diskbeacon_state|reader_link|secrets?|credentials?|private|appdata|state|homes?|configs?|(docker-)?compose\.ya?ml)$/i;
  for (const p of added) {
    const parts = p.slice(1).split("/");
    if (!p.startsWith("/") || p.length > 180 || system.test(parts[0]) ||
        parts.some(s => !/^[a-zA-Z0-9_][a-zA-Z0-9 _.-]*$/.test(s) || s.trim() !== s || sensitive.test(s)))
      throw Error("Use a full data path such as /Library. Avoid system or private folders, special characters and trailing slashes.");
    if (roots.some(root => p === root || p.startsWith(root + "/") || root.startsWith(p + "/")))
      throw Error("These folders overlap each other or a standard share. Use Choose folders for an existing share.");
    roots.push(p);
  }
  return added.map(p => `      - type: bind
        source: "${p}"
        target: "/sources${p}"
        read_only: true
        bind:
          create_host_path: false`).join("\n");
}
function closeSharing(focus = true) {
  if (!shareDraft) return;
  shareDraft = null;
  shareDialog.close();
  $("#share-paths").value = "";
  $("#share-paths").removeAttribute("aria-invalid");
  $("#share-yaml").value = "";
  $("#share-result").hidden = true;
  $("#share-error").textContent = $("#share-status").textContent = "";
  if (focus) $('[data-action="more-shares"]')?.focus();
}
shareDialog.oncancel = e => { e.preventDefault(); closeSharing(); };
$("#share-done").onclick = () => closeSharing();
$("#share-paths").oninput = e => {
  let yaml = "", error = "";
  try { yaml = readerEntries(e.target.value); } catch (err) { error = err.message; }
  e.target.setAttribute("aria-invalid", String(!!error));
  $("#share-error").textContent = error;
  $("#share-status").textContent = "";
  $("#share-yaml").value = yaml;
  $("#share-result").hidden = !yaml;
};
$("#share-copy").onclick = async () => {
  const draft = shareDraft, output = $("#share-yaml"), value = output.value;
  if (!draft || !value) return;
  try {
    await navigator.clipboard.writeText(value);
    if (shareDraft === draft && value === output.value) announce("#share-status", "Copied.");
  } catch {
    if (shareDraft !== draft || value !== output.value) return;
    output.focus();
    output.select();
    announce("#share-status", "Use Copy on the selected text.");
  }
};

function scanAccess(v, row) {
  let message, control = "";
  if (data.Readonly) message = "Scanning is unavailable in read-only mode.";
  else if (row?.Mode === "review") message = "Use Review drive above to check its identity. Scans stay off until you allow them again.";
  else if (data.Discovery?.Offline) message = "The storage reader is offline. Use Retry reader above to reconnect.";
  else if (unavailable(v)) message = row?.ScanBlock === "access" ? scanReason(row) : "Wait for a current drive reading before scanning.";
  else if (!row?.CanInspect) {
    message = scanReason(row);
    if (row?.ScanBlock === "conflict" || row?.ScanBlock === "waiting")
      control = btn("retry-storage", data.Discovery?.Checking ? "Checking storage…" : "Refresh storage", "refresh", "secondary scope-action");
    else if (row?.ScanBlock !== "unsupported")
      control = `<details id="scan-sharing"><summary>Show sharing instructions</summary>
        <p>Use the standard stack with its read-only reader. It shares /mnt, /media and /srv where accessible. Keep private folders outside these shares.</p>
        <p>In Portainer, check that the reader has <code>-folder-insights</code> and, for the system drive, <code>-system-folders</code>. Give the reader read access only to the folders you intend to share. Adding a different host location requires a stack update. Never share the host root.</p></details>`;
  } else if (scanPause(v)) {
    message = scanPause(v);
    control = reviewLimits(v);
  }
  else {
    message = row.System
      ? "See large files and folders in shared locations on this drive. Other system files stay private."
      : "Find large files across this drive or choose folders. Only file metadata is read.";
    control = `<small>Allow access first, then choose what to scan.</small><div class="actions">${btn("allow-scans", "Allow scans", "folder", "primary")}</div>`;
  }
  return `<section class="card stack"><h2>What’s using space?</h2><p>${esc(message)}</p>${control}${sharingAction(v)}</section>`;
}

function scanSummary(v, s, rows) {
  // Only top-level groups are disjoint. A report can be partial, capped,
  // older than the capacity reading or contain shared extents.
  const bytes = rows.reduce((total, f) => total + f.Bytes, 0);
  const drive = unavailable(v) ? "" : ` · ${size(v.Used)} used now on drive`;
  const scope = s.Scope === "All shared system folders" ? " · shared folders only" : "";
  const label = rows.length === 100 ? " in 100 groups" : " in listed groups";
  const total = rows.length ? `${size(bytes)} reported${label}` : "No groups reported";
  const parts = rows.filter(f => f.Bytes > 0);
  const bar = parts.length > 1
    ? `<div aria-hidden="true" class="bands">${parts.map(f => `<span style="flex:${f.Bytes};background:${f.color}"></span>`).join("")}</div>`
    : "";
  return `<div id="scan-summary"><p>${total}${scope}${drive}</p>${bar}</div>`;
}

function folders(v, action = "") {
  const s = driveEntry(data.Scans, v.ID);
  const paused = scanPause(v);
  const rowInfo = v.Managed && data.Management?.Rows?.find(row => row.ID === v.ID);
  const system = rowInfo?.System;
  const pick = v.Managed && !paused && !data.Scanning && !data.Readonly ?
    btn("pick-folders", "Choose folders") : "";
  const all = pick && rowInfo.Selected ? `<details id="scan-everything"><summary>${system ? "All shared folders" : "Whole drive"}</summary>
    <p>This scan replaces your saved selection.</p>${btn("scan-all", system ? "Scan all shared" : "Scan whole drive", "scan")}</details>` : "";
  const controls = action || pick ? `<div class="actions scan-actions">${action}${pick}</div>${all}` : reviewLimits(v);
  const coverage = v.Managed
    ? `${sharingAction(v)}<details id="scan-coverage"><summary>What’s included?</summary><p>${system ? "Only folders shared with the reader on the system drive are included. Other system files stay private. Use Choose folders to see eligible shares." : "Scan the shared drive or choose folders within it."} Capacity includes the entire filesystem and reserved space. Scans estimate space allocated to files, skip links to other locations, other mounts and private or unreadable entries, and count hard links once. Totals can differ.</p></details>`
    : "";
  if (!s || data.Scanning === v.ID) {
    const saved = rowInfo?.Selected;
    const scope = saved ? `${saved} saved ${saved === 1 ? "folder" : "folders"}`
      : system ? "shared folders on this drive" : "the monitored location";
    const progress = data.ScanEntries ? data.ScanEntries.toLocaleString() + " entries checked. " : "";
    const message = data.Scanning === v.ID
      ? `Scanning folders… ${progress}Capacity checks continue during the scan.`
      : paused || `Ready to scan ${scope}. Scans run only when you ask and read file metadata only.`;
    const previous = s ? `<small>Last report · ${stamp(s.At)}${s.Partial ? " · Incomplete" : ""}</small>` : "";
    return `<section class="card stack"><h2>What’s using space?</h2><p role="status">${esc(message)}</p>${previous}${controls}${coverage}</section>`;
  }
  const colors = ["#4a85df", "#9576da", "#0bb89d", "#eeae4d", "#d17485", "#798ea2"];
  const rows = (s.Folders || []).filter((f) => !s.Partial || f.Bytes > 0).map((f, i) => ({ ...f, index: i, color: colors[i % colors.length] }));
  if (sortGrowth)
    rows.sort(
      (a, b) =>
        (b.Previous === null ? -Infinity : b.Bytes - b.Previous) -
        (a.Previous === null ? -Infinity : a.Bytes - a.Previous),
    );
  const row = explorer(v, s);
  return `<section class="card stack"><div class="spread"><h2>What’s using space?</h2><small>${stamp(s.At)} · ${s.Entries.toLocaleString()} entries</small></div>
 ${paused ? `<p class="note">${paused}</p>` : ""}
 ${s.Scope ? `<small>${esc(s.Scope)} · Metadata only</small>` : ""}
 ${s.Partial ? `<p class="note">Scan incomplete · ${s.Skipped} skipped. ${esc(s.Message || "Some items may be private, unreadable or on another mount.")}</p>` : ""}
 ${scanSummary(v, s, rows)}
 ${
   rows.length
     ? `<div><div class="folder muted"><span>Folder</span>${btn("size", "Size" + (!sortGrowth ? " ↓" : ""), "", "link", !sortGrowth)}${btn("growth", "Change" + (sortGrowth ? " ↓" : ""), "", "link", sortGrowth)}</div>
 ${rows.slice(0, 6).map(row).join("")}${rows.length > 6 ? `<details id="more"><summary>Show ${rows.length - 6} more</summary>${rows.slice(6).map(row).join("")}</details>` : ""}</div>`
     : s.Partial
       ? "<p>Some locations could not be checked. The last complete scan is kept for comparison.</p>"
       : "<p>No allocated files found in the scanned locations.</p>"
 }
 ${s.Branches?.length || s.Clipped ? `<small>Expand folders to see saved subfolders and files from the largest ten.${s.Clipped ? " Detail limit reached. Some subfolders are omitted." : ""}</small>` : ""}
 ${s.Files?.length ? `<details id="largest-files"><summary>Largest files</summary>
   <ul class="file-sizes">${s.Files.map(f => `<li><bdi>${esc(f.Name)}</bdi><b>${size(f.Bytes)}${f.Previous != null ? `<small>${scanChange(f)}</small>` : ""}</b></li>`).join("")}</ul></details>` : ""}
 <small>Allocated size estimates for up to 100 groups. ${s.Partial ? "Only complete scans are compared." : !s.Compared || s.Compared.startsWith("0001") ? "Changes appear after two comparable scans." : "Compared with " + stamp(s.Compared) + ". A dash means no matching earlier size."}</small>${controls}${coverage}</section>`;
}
function activity(v) {
  const events = data.Events.filter((e) => e.ID === v.ID);
  const row = (e) =>
    `<div class="data-row"><b>${esc(e.State === "Normal" ? "Recovered" : e.Reason || e.State)}</b>${pill(e.State === "Normal" ? "Recovered" : e.State)}<small>${stamp(e.Time)}</small></div>`;
  return `<section class="card stack"><div class="spread"><h2>Recent activity</h2>${icon("activity")}</div>${events.length ? events.slice(0, 5).map(row).join("") : "<p>No incidents recorded for this drive.</p>"}${events.length > 5 ? `<details id="older"><summary>Earlier activity</summary>${events.slice(5).map(row).join("")}</details>` : ""}</section>`;
}
function warningSwitch(v, setup = false) {
  const name = setup ? `<bdi>${esc(v.Name)}</bdi>` : "Low-space warnings";
  const limits = `Warn at ${limit(v, v.Rules.Warning)} · Critical at ${limit(v, v.Rules.Critical)}`;
  return `<label class="warning-choice"><span>${name}
    ${setup ? `<small>${unavailable(v) ? "Waiting for a reading" : v.WarningsOff ? "Off" : esc(limits)}</small>` : ""}</span>
    <input type="checkbox" role="switch" ${setup ? `data-warning="${esc(v.ID)}" aria-label="Low-space warnings for ${esc(v.Name)}"` : 'id="space-warnings"'}
      ${v.WarningsOff ? "" : "checked"} ${setup && unavailable(v) ? "disabled" : ""}></label>`;
}
function rules(v) {
  const r = v.Rules;
  const field = (k, name, min = 1, max = 86400) =>
    `<label>${name}<input required type="number" step="1" min="${min}" max="${max}" name="${k}" value="${r[k]}"></label>`;
  return `<form id="rules" class="card form" data-revision="${esc(v.RulesRevision || "")}" data-drive="${esc(v.ID)}">
 <h2><bdi>${esc(v.Name)}</bdi></h2>
 ${warningSwitch(v)}
 <div id="quiet-info" ${v.WarningsOff ? "" : "hidden"}>
 <p>Keep tracking space and history without low-space or inode alerts. Drive outages stay visible. Saved limits still protect scans${v.Managed ? "" : " and downloads"}.</p>
 <button type="button" class="link" id="show-limits" aria-controls="rule-fields">Edit limits and timing</button></div>
 <fieldset id="rule-fields" class="stack" aria-label="Warning limits" ${v.WarningsOff ? "disabled hidden" : ""}>
 <label>Unit<select name="Unit"><option ${r.Unit === "%" ? "selected" : ""}>%</option><option ${r.Unit === "GB" ? "selected" : ""}>GB</option></select></label>
 <div class="fields">${field("Critical", "Critical", 1, Number.MAX_SAFE_INTEGER)}${field("Warning", "Warning", 1, Number.MAX_SAFE_INTEGER)}${field("Recovery", "Recovery", 1, Number.MAX_SAFE_INTEGER)}</div>
 <small id="limit-preview" aria-live="polite"></small>
 <div class="fields two">${field("Interval", "Check every (seconds)", 5)}${field("Dwell", "Recovery wait (seconds)")}</div>
 <details id="limits-guide"><summary>How do limits work?</summary>
 ${v.Total >= 1e12 && !unavailable(v) ? '<p>Example for a large drive in GB · 10 critical, 15 warning, 20 recovery. Allow enough room for your workload.</p>' : ""}
 <p>Warnings start at or below your limits. Recovery needs continuous readings at or above the recovery limit. Low inode counts can also trigger a warning.</p>
 <p>Changing units keeps the numbers you entered. Saved limits apply to scans${v.Managed ? "" : " and download protection"}. Scans stop at critical, including 2% free inodes. After that, available space must exceed the warning limit and free inodes must exceed 5% when measured.</p></details>
 </fieldset>
 <p class="error" role="alert"></p>
 <div id="rules-conflict" hidden><p>Rules changed elsewhere. Reload to review the saved settings and discard this draft.</p>${btn("rules", "Reload rules")}</div>
 <div class="actions"><button class="primary">Save rules</button>${btn("overview", "Cancel")}</div></form>`;
}

function previewLimits(form, v) {
  const keys = ["Critical", "Warning", "Recovery"];
  const values = keys.map(k => form.elements[k].valueAsNumber);
  const valid = form.elements.Unit.value === "%" && v.Total && !unavailable(v) && rulesCurrent(form, v) &&
    values.every((n, i) => Number.isInteger(n) && n > (values[i-1] || 0) && n <= 100);
  const approx = values.map((n, i) => {
    const gb = v.Total * n / 1e11;
    return keys[i] + " " + (gb < 0.01 ? "<0.01" : gb.toLocaleString(undefined, {maximumFractionDigits:2})) + " GB";
  });
  announce("#limit-preview", valid ? "Approx. " + approx.join(" · ") : "");
}
function rulesCurrent(form, v) {
  return form.dataset.drive === v.ID && form.dataset.revision === (v.RulesRevision || "");
}
function checkDraft(v) {
  const form = $("#rules");
  if (!form) return;
  const stale = !rulesCurrent(form, v);
  previewLimits(form, v);
  $("#rules-conflict").hidden = !stale;
  form.querySelector(".primary").disabled = stale || data.Degraded;
}
async function saveRules(form) {
  const v = vol();
  if (!v || !rulesCurrent(form, v) || data.Degraded) return;
  const enabled = $("#space-warnings").checked;
  const body = { ID: v.ID, Revision: v.RulesRevision, Enabled: enabled };
  if (!$("#rule-fields").disabled) {
    const limits = Object.fromEntries(new FormData(form));
    for (const k in limits) if (k !== "Unit") limits[k] = Number(limits[k]);
    if (Object.keys(limits).some(k => limits[k] !== v.Rules[k])) body.Rules = limits;
  }
  const changed = enabled !== !v.WarningsOff;
  if (body.Rules || changed) {
    form.inert = true;
    $("#rail").inert = true;
    try {
      if (await request("settings/warnings", body) !== true) throw Error();
    } catch (error) {
      if (error === superseded || !data) return;
      if (error.status === 400) throw error;
      await refresh(true);
      if (data) throw Error(error.status ? error.message : "Save unconfirmed. Check the current rules before trying again.");
      return;
    } finally {
      form.inert = false;
      if (data && !$("#panel").inert) $("#rail").inert = false;
    }
  }
  page = "overview";
  await refresh(true);
  if (data) notice("Drive rules saved");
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
 <p><b>Dry run</b> shows which active jobs would pause. <b>Pause only</b> holds eligible downloads when they no longer fit. <b>Auto queue</b> also sends files queued here once they fit for the drive’s recovery wait. Use trusted files only. Automatic NZB submissions skip repair and unpack. Existing processing can still use space. After three smaller jobs pass a waiting file, new starts on either constrained drive may wait up to two minutes. Other drives can keep working.</p>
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
let editor;
const connectionPath = "settings/connection";
const eventNames = { Warning: "Low space", Critical: "Critical space", Unavailable: "Drive unavailable", Normal: "Recovered" };

function nextTopicName() {
  const used = new Set((data.Topics || []).map(t => t.Name.toLowerCase()));
  for (let i = 1; i <= 8; i++) {
    const name = i === 1 ? "Alerts" : "Alerts " + i;
    if (!used.has(name.toLowerCase())) return name;
  }
  return "";
}

function topicCard(t) {
  const targets = (t.Drives || []).map(id => data.Volumes.find(v => v.ID === id));
  const drives = targets.map(v => v?.Name || "Missing drive");
  const events = t.Events.map(key => key === "NewStorage" ? "New storage detected" : eventNames[key]);
  const pressure = key => key === "Warning" || key === "Critical";
  // A stopped watch blocks re-enabling the topic, but the other drives
  // on an active route still follow their own warning preferences.
  const missing = targets.some(v => !v);
  const review = t.Review || missing;
  const muted = !t.Disabled && !t.Review && t.Events.some(pressure) ? targets.filter(v => v?.WarningsOff) : [];
  const allMuted = muted.length && muted.length === targets.length && t.Events.every(pressure);
  const status = t.Disabled ? "Disabled" : review ? "Review needed" :
    allMuted ? "Low-space alerts off" : muted.length ? "Some alerts off" : "Enabled";
  const links = muted.map(v => btn("alert-rules:" + t.ID + ":" + v.ID, "Review rules for " + v.Name, "", "link")).join("");
  const recent = t.Status ? `<small>${esc(t.Status)} · ${esc(stamp(t.Last))}</small>` : "";
  return `<section class="card stack topic-card" role="group" aria-labelledby="name-${esc(t.ID)}">
    <div class="spread"><h2 id="name-${esc(t.ID)}">${esc(t.Name)}</h2>${pill(status)}</div>
    <small>ntfy · ${esc(t.Server)} · Topic saved</small>
    <div><b>${esc(drives.join(", ") || "Storage discovery")}</b>
      <p>${esc(events.join(" · "))}</p></div>
    ${missing ? "<small>Resume monitoring missing drives or edit this topic to remove them.</small>" : ""}
    ${links ? `<div class="note">${allMuted ? "Tests can still be sent." : "Low-space alerts are off for the drives below."}
      ${muted.length > 1 ? `<details id="muted-${esc(t.ID)}"><summary>Review ${muted.length} drives</summary>${links}</details>` : links}</div>` : ""}
    ${recent}
    <div class="actions">${btn("topic:edit:"+t.ID,"Edit")}
      ${!t.Review ? btn("topic:probe:"+t.ID,"Send test") : ""}
      ${!t.Disabled ? btn("topic:disable:"+t.ID,"Disable") : !review ? btn("topic:enable:"+t.ID,"Enable") : ""}</div>
  </section>`;
}

async function topicAction(k) {
  clearNotice();
  const [, action, id] = k.split(":");
  const t = data.Topics?.find(row => row.ID === id);
  if (!t && action !== "add") throw Error("Reopen Connections to refresh the topic.");
  const post = { Kind: "ntfy", ID: id, Revision: t?.Revision, Action: action };
  if (action === "edit" || action === "add") {
    const opened = await request(connectionPath, {...post, Action:"open"});
    names = { ntfy: "ntfy" };
    choice = "ntfy";
    editor = opened;
    render();
    $("#service [name=Name]")?.focus();
    return;
  }
  if (action === "probe" && !confirm("Send one test notification to “"+t.Name+"” on "+t.Server+"?")) return;
  if (action === "disconnect") {
    if (t.Revision !== editor?.Revision) throw Error("This topic changed. Reopen it before removing.");
    if (!confirm("Remove “"+t.Name+"” and its saved credentials from DiskBeacon?")) return;
  }
  await request(connectionPath,post);
  if (action === "disconnect") { editor = choice = null; options = []; }
  await refresh(true);
  notice(({probe:"Test accepted by the server. Check your device.",disable:"Alerts disabled",enable:"Topic enabled. Drive rules still apply.",disconnect:"Topic removed"})[action]);
}

function connectionEditor() {
  const f = editor.Fields || {};
  const notify = choice === "ntfy", qb = choice === "qb";
  const drives = data.Volumes;
  const saved = notify && editor.ID && editor.Fields;
  const credentialLabel = {qb: "Web UI password", sab: "API key"}[choice];
  const canKeep = !notify && editor.Fields && editor.CanKeep;
  const missing = (f.Drives || []).filter(id => !drives.some(v => v.ID === id)).length;
  const input = (label, key, placeholder = "", type = "text", required = true) =>
    `<label>${label}<input type="${type}" name="${key}" value="${esc(f[key] || "")}"
      placeholder="${esc(placeholder)}" ${required ? "required" : ""} autocomplete="off" spellcheck="false"
      ${type === "number" ? 'min="0" max="1000000" step="1"' : ""}></label>`;
  const check = (key, value, label, checked) =>
    `<label class="row"><input type="checkbox" name="${key}" value="${esc(value)}" ${checked ? "checked" : ""}>${esc(label)}</label>`;
  const volumes = (key, list, blank) =>
    `<select name="${key}" ${key === "Volume" ? "required" : ""}>
      <option value="">${blank}</option>${list.map(v =>
        `<option value="${esc(v.ID)}" ${(f[key] || (!editor.Fields && list.length === 1 && key === "Volume" ? list[0].ID : "")) === v.ID ? "selected" : ""}>${esc(v.Name)}</option>`).join("")}</select>`;
  const marked = drives.filter(v => editor.Protected?.includes(v.ID));
  const address = `<label>Server URL<input type="url" required name="URL" spellcheck="false" autocomplete="off"
    value="${esc(f.URL || (notify ? "https://ntfy.sh" : ""))}" placeholder="https://service.example"></label>`;
  const title = `<h2>${saved ? "Edit ntfy topic" : esc(names[choice])}</h2>`;
  if (!saved && !drives.length && !(notify && data.Discovery))
    return `<section class="card stack">${title}<p>Choose a drive to monitor first.</p><div>${btn("back", "Back")}</div></section>`;
  return `<section class="card stack service-editor">${title}
    <form method="post" id="service" class="stack" autocomplete="off">
    <fieldset id="service-fields" class="stack">
    ${notify ? `
      ${editor.ID ? `<label>Display name<input name="Name" value="${esc(editor.Name || nextTopicName())}" maxlength="80" placeholder="Drive alerts" autocomplete="off" required></label>` : ""}
      ${saved ? `<div class="stack"><small>Topic saved · ${esc(editor.Disabled ? "Alerts disabled" : "Alerts enabled")}</small>
       <label class="row"><input type="checkbox" name="Replace">Replace topic, server or token</label>
       <small id="keep-hint">The saved topic and token stay private. Replace them together to change the destination.</small></div>` : ""}
      <div id="topic-entry" class="stack" ${saved ? "hidden" : ""}>
      ${input("Topic", "Topic", "Your private topic", "password")}
      <small>Subscribe in ntfy. On public servers, use a protected or hard-to-guess topic.</small>
      <details id="notify-options" ${f.URL && f.URL !== "https://ntfy.sh" ? "open" : ""}><summary>Server and access token · <span id="notify-host"></span></summary>
       <div class="stack">${address}${input("Access token (optional)", "Secret", "", "password", false)}
       <small>Use an approved URL for your own ntfy server, or keep ntfy.sh. Leave the token blank for anonymous delivery.</small></div>
      </details>
      </div>
      ${saved ? `<small id="saved-host">Server · <span></span></small>` : ""}
      <details id="notify-filter" ${saved ? "open" : ""}><summary>Drives and alerts · <span id="notify-summary"></span></summary>
       <div class="stack"><div ${drives.length ? "" : "hidden"}><h3>Drives</h3>${drives.map(v => check("Drives", v.ID, v.Name, f.Drives ? f.Drives.includes(v.ID) : v.ID === selected || drives.length === 1)).join("")}</div>
       <div><h3>Alerts</h3>${drives.length ? Object.entries(eventNames).map(([v,label]) => check("Events", v, label, !f.Events || f.Events.includes(v))).join("") : ""}
       ${data.Discovery || f.Events?.includes("NewStorage") ? check("Events", "NewStorage", "New storage detected", f.Events?.includes("NewStorage")) : ""}</div>
       ${missing ? `<label class="row"><input type="checkbox" name="Drop" required>Remove ${missing} missing drive assignment${missing === 1 ? "" : "s"} on save</label>` : ""}
       <small>Only new events are sent. Low-space alerts follow each drive’s warning settings.</small></div>
      </details>` : `
      ${address}
      ${qb ? input("Username", "Username") : ""}
      ${canKeep ? `<fieldset class="credential-choice">
        <legend>Saved ${credentialLabel}</legend>
        <div class="actions">
          <label class="row"><input type="radio" name="Credential" value="keep" checked>Keep</label>
          <label class="row"><input type="radio" name="Credential" value="replace">Replace</label>
        </div>
        <small role="status" id="credential-reason"></small>
      </fieldset>` : editor.Fields ? "<small>Review the drive mapping and enter the credential again.</small>" : ""}
      <div id="client-secret" ${canKeep ? "hidden" : ""}>${input(editor.Fields ? "New " + credentialLabel : credentialLabel, "Secret", "", "password")}</div>
      <label>Download drive${volumes("Volume", drives, "Choose a drive")}</label>
      ${input("Download folder in the client", "Prefix", "/downloads")}
      ${marked.length ? `<details id="service-protection" ${f.BufferGB ? "open" : ""}><summary>Protection options</summary>
       <div class="stack"><small>Only verified mounts qualify. Leave the buffer empty for monitoring alone. Saving never enables commands.</small>
       ${input("Safety buffer (GB)", "BufferGB", "", "number", false)}
       <label>Temporary drive${volumes("TempVolume", marked, "Same folder")}</label>
       ${input("Temporary folder in the client", "TempPrefix", "", "text", false)}
       ${qb ? "" : input("Repair allowance (GB)", "RepairGB", "", "number", false) + input("Unpack allowance (GB)", "UnpackGB", "", "number", false)}</div>
       </details>` : "<small>Monitor only. Download commands need a verified storage mapping.</small>"}`}
    </fieldset>
    ${saved ? "<small>Changes take effect only after you test and save. Saving keeps the current enabled or disabled state.</small>" : editor.Fields ? "<small>Your current connection stays active until you test and save.</small>" : ""}
    <small id="service-hint" role="status"></small>
    <div id="service-step" class="stack"></div>
    </form>
    <p class="error" role="alert"></p>
    <div class="actions">${btn("back","Back")}${saved ? btn("topic:disconnect:"+editor.ID,"Remove topic","","danger") : ""}</div>
    </section>`;
}

// Forget a typed replacement whenever its destination changes. Recheck
// before submission too, in case the browser filled a field without input.
function clientCredential(form) {
  const fields = form.elements;
  const identity = JSON.stringify([fields.URL.value, fields.Username?.value]);
  if (editor.identity !== undefined && editor.identity !== identity) fields.Secret.value = "";
  editor.identity = identity;
  if (!fields.Credential) return;
  const changed = fields.URL.value !== editor.Fields.URL ||
    (fields.Username?.value || "") !== (editor.Fields.Username || "");
  fields.Credential[0].disabled = changed;
  if (changed) fields.Credential.value = "replace";
  const keep = fields.Credential.value === "keep";
  if (keep) fields.Secret.value = "";
  fields.Secret.disabled = keep;
  $("#client-secret").hidden = keep;
  $("#credential-reason").textContent = changed
    ? "Enter a new " + (choice === "qb" ? "password for this server or username." : "API key for this server.")
    : "";
}

function serviceSummary() {
  const form = $("#service");
  if (!form) return;
  if (choice !== "ntfy") clientCredential(form);
  const replace = form.elements.Replace;
  const keep = replace && !replace.checked;
  if (replace) {
    $("#topic-entry").hidden = keep;
    $("#keep-hint").hidden = !keep;
    $("#saved-host").hidden = !keep;
    for (const field of $("#topic-entry").querySelectorAll("input")) field.disabled = keep;
    if (keep) {
      form.elements.URL.value = editor.Fields.URL;
      form.elements.Topic.value = form.elements.Secret.value = "";
    }
  }
  const url = form.elements.URL.value;
  let host = "";
  try { host = new URL(url).host; } catch {}
  if (choice === "ntfy") {
    const count = key => form.querySelectorAll("input[name="+key+"]:checked").length;
    if (replace) $("#saved-host span").textContent = host;
    $("#notify-host").textContent = host || "Check address";
    $("#notify-summary").textContent = count("Drives") + (count("Drives") === 1 ? " drive" : " drives")
      + ", " + count("Events") + (count("Events") === 1 ? " event" : " events");
  }
  if (!editor.Ticket) $("#service-hint").textContent =
    location.protocol === "http:" || /^http:/i.test(url)
      ? "HTTP sends credentials in plain text. Use a trusted network."
      : "Use a trusted service address.";
}
$("#panel").addEventListener("input", e => {
  if (e.target.closest("#service")) serviceSummary();
});
function serviceStep(stage = "") {
  const form = $("#service");
  if (!form) return;
  const notify = choice === "ntfy", send = notify && stage === "tested";
  $("#service-fields").disabled = !!stage;
  $("#service-hint").textContent = stage
    ? send ? "Send one test to this topic on " + $("#notify-host").textContent + "." : notify ? "Test accepted. Check your device before you save." : "Queue verified. Saving starts in monitor-only mode."
    : "Use a trusted server. HTTP sends credentials in plain text.";
  $("#service-step").innerHTML = `<div class="actions">${stage
    ? btn(send ? "send" : "saveLink", send ? "Send test notification" : "Save connection", "", "primary") + btn("adjust-link","Change")
    : btn("test","Test connection","activity","primary")}</div>`;
  if (stage) $("#service-step button").focus();
  else serviceSummary();
}

async function editService(op) {
  const form = $("#service");
  const owner = editor;
  const post = { Kind: choice, ID: owner.ID, Revision: owner.Revision, Action: op, Ticket: owner.Ticket };
  const error = $(".service-editor .error");
  error.textContent = "";
  if (op === "test") {
    if (choice !== "ntfy") clientCredential(form);
    for (const field of form.querySelectorAll("input,select")) {
      if (!field.disabled && !field.validity.valid) {
        const details = field.closest("details");
        if (details) details.open = true;
        field.reportValidity();
        return;
      }
    }
    const values = new FormData(form);
    const keep = choice === "ntfy" ? form.elements.Replace && !form.elements.Replace.checked
      : values.get("Credential") === "keep";
    const fields = { URL: keep ? owner.Fields.URL : values.get("URL").trim().replace(/\/+$/, "") };
    if (keep) post.Keep = true;
    else post.Secret = values.get("Secret");
    if (choice === "ntfy") {
      if (owner.ID) post.Name = values.get("Name").trim();
      if (!keep) post.Topic = values.get("Topic").trim();
      fields.Drives = values.getAll("Drives");
      fields.Events = values.getAll("Events");
      if (!fields.Events.length || (!fields.Drives.length && fields.Events.some(e => e !== "NewStorage"))) {
        $("#notify-filter").open = true;
        throw Error(data.Volumes.length ? "Select at least one drive and one alert." : "Choose an alert.");
      }
    } else {
      for (const key of ["Username", "Volume", "Prefix", "TempVolume", "TempPrefix"])
        if (values.has(key)) fields[key] = values.get(key).trim();
      for (const key of ["BufferGB", "RepairGB", "UnpackGB"]) fields[key] = Number(values.get(key));
    }
    post.Fields = fields;
  }
  $("#service-fields").disabled = true;
  $("#service-step").inert = true;
  $("#service-hint").textContent = op === "test" ? "Checking connection…" : op === "send" ? "Sending test…" : "Saving…";
  try {
    const reply = await request(connectionPath, post);
    if (owner !== editor || !form.isConnected) return;
    if (op === "save") {
      editor = choice = null;
      options = [];
      form.reset();
      await refresh(true);
      notice("Connection saved");
      return;
    }
    if (op === "test") {
      if (!reply?.Ticket) throw Error("Test unconfirmed. Try again.");
      owner.Ticket = reply.Ticket;
    }
    $("#service-step").inert = false;
    serviceStep(op === "test" ? "tested" : "sent");
  } catch (e) {
    if (owner === editor && form.isConnected) {
      $("#service-step").inert = false;
      delete owner.Ticket;
      serviceStep();
    }
    throw e;
  }
}

function connections() {
  if (choice) {
    if (editor) return connectionEditor();
    const p = options.find((p) => p.Kind === choice);
    return `<section class="card stack"><h2>${esc(names[choice])}</h2><p>${p ? esc(p.URL) : "Connection settings unavailable. Reopen this service."}</p>
 ${p ? `<div class="actions">${btn("test", "Test connection", "activity", "primary")}${tested ? pill(choice === "ntfy" && tested !== "sent" ? "Reachable" : "Verified") : ""}</div>` : ""}
 ${
   tested
     ? `<div class="note">${choice === "ntfy" ? (tested === "sent" ? "The server accepted the test. Save to enable alerts." : "Send a test notification to check this topic before saving.") : "Monitor only. No queue controls are enabled. Mapped drive · " + esc(p.Volume)}</div>
 <div class="actions">${choice === "ntfy" ? btn("send", "Send test notification") : ""}${choice !== "ntfy" || tested === "sent" ? btn("saveLink", "Save connection", "", "primary") : ""}</div>`
     : ""
 }
 <p class="error" role="alert"></p><div>${btn("back", "Back")}</div></section>`;
  }
  if (options.length || options.picker) {
    return `<section class="card stack"><h2>Add connection</h2><p>Test a service before you save it.</p>
 <div class="actions">${Object.keys(names)
   .filter((k) => !data.Connections.some((c) => c.Kind === k))
   .map((k) => btn("choose-" + k, names[k], "plus"))
   .join("")}</div>
 <div>${btn("back", "Cancel")}</div></section>`;
  }
  const topics = data.Topics || [];
  const services = data.Connections.filter(c => !topics.length || c.Kind !== "ntfy");
  const addTopic = topics.length && topics.length < 8 ? btn("topic:add:new","Add topic","plus") : "";
  return `${topics.map(topicCard).join("")}<section class="card stack">
 ${data.Pending ? '<p class="note" role="status">Connection checks incomplete. Some readings or controls may be unavailable.</p>' : ""}
 ${services.length ? services.map((c, i) => `<div class="data-row" role="group" aria-labelledby="connection-${i}"><b id="connection-${i}">${esc(c.Kind === "ntfy" ? "ntfy" : c.Kind === "qb" ? "qBittorrent" : "SABnzbd")}</b><span>${esc(modeLabel[data.Protection?.Modes[c.Kind]] || c.Status)}</span><div class="actions">${data.WebLinks?.[c.Kind] ? btn("edit-" + c.Kind, "Edit") : ""}${btn("off-" + c.Kind, "Disconnect", "", "danger")}</div></div>`).join("") : data.Pending || topics.length ? "" : `<div class="blank"><span class="bubble">${icon("drive")}</span><div><h2>Storage only</h2><p>Your drive checks and local alerts work independently.</p></div></div>`}
 <div class="actions">${addTopic}${data.Connections.length < 3 ? btn("add", "Add connection", "plus", topics.length ? "secondary" : "primary") : ""}</div><p class="error" role="alert"></p></section>${protection()}`;
}
function renderHost() {
  document.title = title[page] + " · " + data.Server + " · DiskBeacon";
  const name = `<span dir="auto">${esc(data.Server)}</span>`;
  $("#host").innerHTML = data.Readonly ? icon("server") + name :
    `<button type="button" data-action="server-settings" aria-haspopup="dialog" title="Server settings"
      aria-label="${esc(data.Server)} · Server settings">${name}${icon("edit")}</button>`;
}

// Keep the dialog independent of the current drive and any unsaved rules.
// A poll can change the header, never the draft or its starting revision.
let serverProfile;
const serverDialog = $("#server-dialog");
const serverName = $("#server-name");
$(".server-mark").innerHTML = icon("server");
function serverControls(enabled) {
  $("#server-save").disabled = $("#server-reset").disabled = !enabled || !serverProfile;
}
function closeServerSettings(restoreFocus = true) {
  if (serverDialog.open) serverDialog.close();
  serverProfile = null;
  serverName.value = "";
  $("#server-default bdi").textContent = "";
  $("#server-default").hidden = true;
  announce("#server-status", "");
  announce("#server-error", "");
  if (restoreFocus) $("#host button")?.focus();
}
function validProfile(p) {
  return typeof p?.Name === "string" && p.Name && typeof p.Default === "string" && p.Default &&
    typeof p.Custom === "boolean" && typeof p.Revision === "string" && p.Revision.length === 64;
}
async function openServerSettings() {
  if (!data || data.Readonly || $("#host").inert) return;
  let p;
  try {
    p = await request("settings/server");
  } catch (error) {
    if (error === superseded || error.status) throw error;
    throw Error("Couldn’t load server settings. Check the connection and try again.");
  }
  if (!validProfile(p)) throw Error("Server settings are unavailable. Try again.");
  serverProfile = p;
  serverName.value = p.Name;
  $("#server-default bdi").textContent = p.Default;
  $("#server-default").hidden = !p.Custom;
  serverControls(true);
  serverDialog.showModal();
  serverName.focus();
  serverName.select();
}
const nameLengthHint = "Enter a name up to 120 bytes. Accented letters and emoji can use several bytes.";
const validNameLength = (name) => name && new TextEncoder().encode(name).length <= 120;

// The account already exists. Keep this optional step separate from proof
// of ownership. Only the authenticated dashboard can resume it.
// Keep drafts out of the polling dashboard. Never replay a write after
// losing the response. A new menu revision needs a fresh review.
const folderDialog = $("#folder-dialog");
let folderDraft;
function closeFolderPicker(focus = true) {
  if (folderDialog.open) folderDialog.close();
  folderDraft = null;
  $("#folder-list").replaceChildren();
  $("#folder-context").textContent = "";
  $("#folder-status").textContent = "";
  if (focus) $('[data-action="pick-folders"]')?.focus();
}
function checkFolderPicker() {
  if (!folderDraft) return;
  const row = data.Management?.Rows.find(r => r.ID === folderDraft.id);
  if (selected !== folderDraft.id || !row?.Insights || data.Degraded || data.Readonly ||
      data.Scanning || data.Management.Revision !== folderDraft.revision ||
      !vol() || unavailable(vol()) || vol().State === "Critical") {
    closeFolderPicker(false);
    notice("Storage changed. Review the drive before scanning.");
  }
}
function pickerCount() {
  const { picked, pending, failed, message } = folderDraft;
  const count = picked.size;
  let length = 0;
  let conflict = false;
  for (const id of picked) {
    length += id.length + 3;
    if ([...picked].some(parent => id.startsWith(parent + "."))) conflict = true;
  }
  for (const box of folderDialog.querySelectorAll("input")) {
    box.checked = picked.has(box.value);
    const inside = [...picked].filter(id => id.startsWith(box.value + ".")).length;
    box.indeterminate = inside > 0;
    box.disabled = inside > 0;
    box.closest("label").querySelector("small").textContent = inside ? ` · ${inside} selected inside` : "";
    const open = box.closest(".folder-option").querySelector("button");
    if (open) open.disabled = box.checked;
  }
  const problem = count > 32 ? "Choose up to 32 folders." :
    length > 3200 ? "Too many nested folders. Remove a few to continue." :
    conflict ? "Choose a folder or its subfolders separately." : "";
  const start = $("#folder-start");
  start.disabled = pending || failed || !count || !!problem;
  start.textContent = count ? `Scan selected (${count})` : "Scan selected";
  $("#folder-clear").hidden = !count || pending;
  $("#folder-retry").hidden = !failed;
  $("#folder-up").disabled = pending;
  announce("#folder-status", problem || message);
}
async function loadFolderLevel(backTo = "") {
  const draft = folderDraft;
  if (!draft || draft.pending) return;
  const parent = draft.levels.at(-1)?.ID;
  const list = $("#folder-list");
  draft.pending = true;
  draft.failed = false;
  draft.message = "Finding folders…";
  $("#folder-context").textContent = parent ? draft.levels.map(o => o.Name).join(" › ") :
    "Select folders to include their contents. Use › to open a folder. Your choices are saved after scanning.";
  $("#folder-up").hidden = !parent;
  $("#folder-title").focus();
  list.replaceChildren();
  pickerCount();
  try {
    const reply = await request("settings/drives", {
      Action: "folder-list", IDs: [draft.id], Revision: draft.revision, ...(parent ? { Parent: parent } : {}),
    });
    if (draft !== folderDraft) return;
    if (!draft.loaded) {
      draft.picked = new Set(reply.Saved || []);
      draft.loaded = true;
    }
    const items = reply.Options || [];
    list.innerHTML = items.map(o => `<div class="folder-option">
      <label><input type="checkbox" value="${esc(o.ID)}"><span><bdi>${esc(o.Name)}</bdi><small></small></span></label>
      ${draft.levels.length < 4 ? `<button type="button" class="link" aria-label="Open ${esc(o.Name)}">›</button>` : ""}
    </div>`).join("");
    for (const [i, option] of list.querySelectorAll(".folder-option").entries()) {
      const open = option.querySelector("button");
      if (open) open.onclick = () => run(() => {
        if (draft !== folderDraft || draft.pending || draft.picked.has(items[i].ID)) return;
        draft.levels.push(items[i]);
        return loadFolderLevel();
      });
    }
    const missing = [...draft.picked].some(id => (!parent || id.startsWith(parent + ".")) &&
      !items.some(o => o.ID === id || id.startsWith(o.ID + ".")));
    draft.message = missing ? "A saved folder isn’t listed. Clear the selection and choose again." : reply.Partial ? "Some folders are unavailable or the list reached its limit." :
      !items.length ? "No eligible folders here. Check sharing and permissions." :
      draft.levels.length === 4 ? "Selection limit reached. Scanning includes subfolders." : "";
    if (backTo) {
      const box = [...list.querySelectorAll("input")].find(el => el.value === backTo);
      box?.closest(".folder-option").querySelector("button")?.focus();
    }
  } catch {
    if (draft !== folderDraft) return;
    draft.failed = true;
    draft.message = "Couldn’t load folders. Check access or go back and choose again.";
  } finally {
    if (draft === folderDraft) {
      draft.pending = false;
      pickerCount();
    }
  }
}
function openFolderPicker() {
  const row = data.Management?.Rows.find(r => r.ID === selected && r.Insights);
  if (!row || folderDraft || !vol() || scanPause(vol()) || data.Readonly || data.Scanning) return;
  folderDraft = { id: selected, revision: data.Management.Revision, levels: [], picked: new Set() };
  folderDialog.showModal();
  return loadFolderLevel();
}
$("#folder-list").onchange = e => {
  const draft = folderDraft, box = e.target;
  if (!draft || !box.matches("input") || draft.pending) return;
  if (box.checked) draft.picked.add(box.value);
  else draft.picked.delete(box.value);
  pickerCount();
};
$("#folder-up").onclick = () => run(() => {
  if (!folderDraft || folderDraft.pending) return;
  const level = folderDraft.levels.pop();
  if (level) return loadFolderLevel(level.ID);
});
$("#folder-clear").onclick = () => {
  if (!folderDraft || folderDraft.pending) return;
  folderDraft.picked.clear();
  pickerCount();
  $("#folder-title").focus();
};
$("#folder-retry").onclick = () => run(() => loadFolderLevel());
$("#folder-back").onclick = () => closeFolderPicker();
folderDialog.oncancel = e => { e.preventDefault(); closeFolderPicker(); };
$("#folder-start").onclick = () => run(async () => {
  checkFolderPicker();
  const draft = folderDraft;
  if (!draft || draft.pending || draft.failed || !draft.picked.size || $("#folder-start").disabled) return;
  const Pick = [...draft.picked];
  closeFolderPicker(false);
  try {
    await request("settings/drives", { Action: "inspect-picked", IDs: [draft.id], Revision: draft.revision, Pick });
  } catch (e) {
    if (e === superseded || !data) return;
    notice(e.status ? e.message : "Scan unconfirmed. Check the latest report before trying again.");
  }
  await refresh(true);
});

const driveDialog = $("#drive-dialog");
let driveDraft;
function closeDrives(focus = true) {
  const back = focus && driveDraft?.reviewID && data && driveDraft.reviewID === vol()?.ID && $('[data-action="review-drive"]');
  if (driveDialog.open) driveDialog.close();
  driveDraft = null;
  $("#drive-choices").replaceChildren();
  announce("#drive-feedback", "");
  announce("#drive-status", "");
  if (focus) (welcomeDraft ? $("#welcome-manage") : back || $('[data-action="manage"]'))?.focus();
}
function updateDriveDialog(offline = false) {
  if (!driveDraft) return;
  if (!data.Management || !data.Discovery || data.Readonly) return closeDrives(false);
  driveDraft.offline = offline;
  const stale = data.Management.Revision !== driveDraft.Revision;
  const blocked = offline || data.Degraded || stale || driveDraft.saving;
  $("#drive-choices").inert = !!blocked;
  $("#drive-review").hidden = !stale || offline || data.Degraded || driveDraft.saving;
  announce("#drive-status", offline ? "Connection lost. Waiting for the dashboard…" :
    data.Degraded ? "Local storage unavailable. Changes are suspended." :
    driveDraft.saving ? "Checking your changes…" :
    stale ? "The drive list changed. Review it before saving." : "");
}
function driveCount() {
  const button = $("#drive-monitor");
  if (!button) return;
  const all = $("#drive-all");
  const count = driveDialog.querySelectorAll("[name=pick]:checked").length;
  const extras = $("#folder-choice");
  if (extras) {
    const picks = Array.from(driveDialog.querySelectorAll("[name=pick]:checked"));
    extras.hidden = !count || picks.some(box => box.dataset.folders !== "true");
    if (extras.hidden) $("#allow-folders").checked = false;
  }
  button.disabled = !count;
  button.textContent = "Monitor selected" + (count ? " (" + count + ")" : "");
  if (all) {
    all.checked = count === driveDialog.querySelectorAll("[name=pick]").length;
    all.indeterminate = count > 0 && !all.checked;
  }
}
function openDrives(reviewID) {
  if (!data.Management || !data.Discovery || data.Readonly) return;
  driveDraft = { ...data.Management, reviewID: typeof reviewID === "string" ? reviewID : "" };
  const group = mode => driveDraft.Rows.filter(row => row.Mode === mode);
  const available = group("available"), watched = group("watch"), locked = group("access");
  const label = row => `<bdi>${esc(row.Name)}</bdi><small>${row.Name !== row.Relative ?
    "<bdi>" + esc(row.Relative) + "</bdi> · " : ""}${esc(row.Filesystem)}${row.Available ? "" : " · Unavailable"}</small>`;
  const button = (row, key, text, style = "") =>
    `<button type="button" class="${style}" data-edit="${key}" data-drive="${esc(row.ID)}"
       aria-label="${text} · ${esc(row.Name)}">${text}</button>`;
  const choose = row => `<div class="drive-choice">
    <label class="row"><input type="checkbox" name="pick" data-folders="${!!row.CanInspect}" value="${esc(row.ID)}" ${row.Available ? "" : "disabled"}>
    <span>${row.New ? '<small class="fresh">New storage</small>' : ""}${label(row)}</span></label>
    ${row.New ? button(row,"later","Remind tomorrow") : ""}${row.Available ? button(row, "ignore", "Ignore") : ""}</div>`;
  const moved = row => {
    if (!row.Movable) return "";
    const options = available.filter(x => x.Available && x.Filesystem === row.Filesystem && x.Relative !== "System drive");
    if (!options.length) return "";
    return `<details class="drive-move"><summary>Did this drive move?</summary>
      <form class="stack" data-reconnect="${esc(row.ID)}">
        <label>New location for <bdi>${esc(row.Name)}</bdi><select name="destination" required>
          <option value="">Choose a location</option>
          ${options.map(x => `<option value="${esc(x.ID)}">${esc(x.Relative)}</option>`).join("")}
        </select></label>
        <bdi class="move-path" hidden></bdi>
        <small>Choose the original drive only. A copy can look identical. We’ll check before restoring its rules and history. Folder scans stay off.</small>
        <button class="secondary" disabled>Confirm and reconnect</button>
      </form></details>`;
  };
  const watch = row => `<details class="drive-edit"><summary>${label(row)}</summary>
    ${moved(row)}
    ${row.CanInspect ? `<p>${row.Insights ? `${row.Selected ? row.Selected + " selected" : row.System ? "All shared folders" : "Whole drive"} · On demand. Turning scans off clears the report and selection.` : "Scans off. Allow scans to see large folders and files."}</p>
    ${button(row,row.Insights ? "capacity" : "folders",row.Insights ? "Turn off scans" : "Allow folder scans","secondary")}${row.Granted && !row.Insights ? button(row,"capacity","Turn off scans","secondary") : ""}` :
    data.Discovery.Host ? `<p>Capacity only. ${scanReason(row)}</p>${row.Granted ? button(row,"capacity","Turn off scans","secondary") : ""}` : ""}
    <form class="stack" data-rename="${esc(row.ID)}" method="post">
      <label>Display name<input name="label" required autocomplete="off" dir="auto" value="${esc(row.Name)}"></label>
      <div class="spread">${button(row,"stop","Stop monitoring")}<button class="secondary">Save name</button></div>
    </form></details>`;
  const paused = row => `<details class="drive-edit"><summary>${label(row)}</summary>
    ${row.Available ? `<p>Only confirm the original drive. A copy can look identical. We’ll check before restoring its rules, history and alert settings. Folder scans stay off.</p>
    ${button(row,"resume",row.Mode === "review" ? "Confirm original drive" : "Resume monitoring","secondary")}
    ${row.Mode === "review" ? button(row,"stop","Stop monitoring") : ""}
    <details><summary>Is this a replacement?</summary>
    <p>Start with fresh history and warnings off. Alerts and folder scans stay off. Your old records stay archived.</p>
    ${button(row,"new","Monitor as new","secondary")}</details>` : "<p>Reconnect this drive and refresh storage.</p>"}${moved(row)}</details>`;
  const ignored = group("ignored"), stopped = group("paused"), review = group("review");
  const configured = data.Volumes.filter(v => !v.Managed);
  const stale = data.Discovery.Unavailable;
  $("#drive-choices").innerHTML = `
    ${stale ? '<p class="note">Storage list unavailable. Refresh storage on the dashboard before adding drives.</p>' : ""}
    ${review.length ? `<section id="drive-review-list"><h3>Check drive identity</h3>${review.map(paused).join("")}</section>` : ""}
    ${available.length ? `<section>
      <div class="spread"><h3>Available</h3>${available.length > 1 && !stale ?
      '<label class="row"><input type="checkbox" id="drive-all">Select all</label>' : ""}</div>
      ${available.map(choose).join("")}
      ${available.some(row => row.CanInspect) ? '<div id="folder-choice" hidden><label class="row"><input type="checkbox" id="allow-folders" aria-describedby="scan-help">Allow folder scans</label><small id="scan-help">See large folders and file names when you choose Scan folders. No automatic scans.</small></div>' : ""}
      ${stale ? "" : '<button type="button" class="primary" id="drive-monitor">Monitor selected</button>'}
      </section>` : !stale && !locked.length && !watched.length && !review.length ? "<p>No additional drives available. Check which mounts are shared with DiskBeacon.</p>" : ""}
    ${locked.length ? `<details id="drive-access" ${available.length || watched.length ? "" : "open"}><summary>Needs access (${locked.length})</summary>
      ${locked.map(row => `<div class="spread"><bdi>${esc(row.Name)}</bdi><small>${esc(row.Filesystem)}</small></div>`).join("")}
      <p>The host can see this storage. Its capacity isn’t available to the reader yet.</p>
      <p>${data.Discovery.Refreshing ? "Preparing storage automatically. Review the list when it updates." : "Try Refresh after mounting a drive. Locations outside the shared folders need a read-only mapping."}</p></details>` : ""}
    ${watched.length ? `<section><h3>Monitoring</h3>${watched.map(watch).join("")}</section>` : ""}
    ${stopped.length ? `<details id="drive-stopped"><summary>Stopped (${stopped.length})</summary>${stopped.map(paused).join("")}</details>` : ""}
    ${ignored.length ? `<details id="drive-ignored"><summary>Ignored (${ignored.length})</summary>
      ${ignored.map(row => `<div class="drive-choice"><span>${label(row)}</span>${button(row,"restore","Restore")}</div>`).join("")}</details>` : ""}
    ${configured.length ? `<details><summary>Configured at startup (${configured.length})</summary>
      <p>These drives are managed in your installation. You can still edit their limits in Rules.</p>
      ${configured.map(v => `<div><bdi>${esc(v.Name)}</bdi></div>`).join("")}</details>` : ""}
    <details><summary>What does monitoring include?</summary>
    <p>New drives start with capacity and history. Turn on low-space warnings in Rules whenever you like.</p>
    <p>Stopping keeps your settings and history. Phone alerts and download control stay off. ${data.Discovery.Insights ? "To allow manual scans, select only shared local data drives or expand a monitored drive. System scans cover only explicitly shared folders." : "Folder scans stay off for drives added here."}</p></details>`;
  driveCount();
  announce("#drive-feedback", "");
  updateDriveDialog();
  if (!driveDialog.open) driveDialog.showModal();
  driveDialog.scrollTop = $("#drive-choices").scrollTop = 0;
  if (reviewID) {
    const button = Array.from(driveDialog.querySelectorAll('#drive-review-list [data-edit="resume"]'))
      .find(b => b.dataset.drive === reviewID);
    const row = button?.closest("details");
    if (row) {
      row.open = true;
      row.querySelector("summary").focus();
      return;
    }
  }
  $("#drive-title").focus();
}
function driveMessage(message) {
  announce("#drive-feedback", message);
  $("#drive-feedback").focus();
}
function editDrives(Action, IDs, Name) {
  const draft = driveDraft;
  if (!draft || busy || $("#drive-choices").inert) return;
  run(async () => {
    draft.saving = true;
    updateDriveDialog();
    let saved = false, message;
    try {
      saved = await request("settings/drives", { Action, IDs, Name, Revision: draft.Revision }) === true;
    } catch (e) {
      if (e === superseded || driveDraft !== draft) return;
      if (e.status) message = e.message;
    }
    if (driveDraft !== draft) return;
    await refresh(true);
    if (driveDraft !== draft) return;
    draft.saving = false;
    if (saved && data.Management.Revision !== draft.Revision) {
      if (["monitor", "monitor-folders", "resume", "new", "reconnect"].includes(Action)) {
        // Open the drive the administrator just picked, even if a different
        // drive was selected while this one was stopped.
        const first = draft.Rows.find(row => row.ID === IDs[0]);
        const target = data.Management.Rows.find(row => row.Mode === "watch" &&
          (Action === "reconnect" ? row.ID === first?.ID : row.Relative === first?.Relative));
        if (!welcomeDraft && target && page === "overview") {
          selected = target.ID;
          jobPage = 0;
          sortGrowth = false;
          render();
        }
        closeDrives();
        if (!welcomeDraft) notice("Monitoring started");
      } else {
        openDrives();
        driveMessage(({ later: "Reminder set for 24 hours from now.", ignore: "Drive ignored.", restore: "Drive restored to the list.",
          folders: "Manual scans allowed.", capacity: "Folder scans turned off.",
          stop: "Monitoring stopped. Your history is saved.", rename: "Name saved." })[Action]);
      }
    } else {
      updateDriveDialog(draft.offline);
      driveMessage(message || "Save unconfirmed. Check the current drive list before trying again.");
    }
  });
}
driveDialog.addEventListener("change", e => {
  if (e.target.name === "destination") {
    const form = e.target.form;
    const path = form.querySelector(".move-path");
    const text = e.target.selectedOptions[0]?.textContent || "";
    path.hidden = !e.target.value || text.length <= 18;
    path.textContent = path.hidden ? "" : text;
    form.querySelector("button").disabled = !e.target.value;
    return;
  }
  if (e.target.id !== "allow-folders" && $("#allow-folders")) $("#allow-folders").checked = false;
  if (e.target.id === "drive-all") {
    for (const box of driveDialog.querySelectorAll("[name=pick]")) box.checked = e.target.checked;
  }
  driveCount();
});
driveDialog.addEventListener("click", e => {
  const b = e.target.closest("button");
  if (!b) return;
  if (b.id === "drive-done") return closeDrives();
  if (b.id === "drive-review") return openDrives();
  if (b.id === "drive-monitor") return editDrives($("#allow-folders")?.checked ? "monitor-folders" : "monitor",
    Array.from(driveDialog.querySelectorAll("[name=pick]:checked"), box => box.value));
  if (b.dataset.edit) editDrives(b.dataset.edit, [b.dataset.drive]);
});
driveDialog.addEventListener("submit", e => {
  e.preventDefault();
  if (e.target.dataset.reconnect) {
    const location = e.target.elements.destination.value;
    if (location) editDrives("reconnect", [e.target.dataset.reconnect, location]);
    return;
  }
  const name = e.target.elements.label.value.trim();
  if (!validNameLength(name)) return driveMessage(nameLengthHint);
  editDrives("rename", [e.target.dataset.rename], name);
});
driveDialog.oncancel = e => { e.preventDefault(); closeDrives(); };
$("#welcome-manage").onclick = event => {
  if (event.currentTarget.type === "button") openDrives();
};

const welcome = $("#welcome");
const quickWarnings = $("#welcome-limits");
function focusWarning(id) {
  const box = Array.from(quickWarnings.querySelectorAll("input")).find(x => x.dataset.warning === id);
  box?.focus({ preventScroll: true });
}
quickWarnings.onchange = event => {
  const box = event.target;
  const v = data?.Volumes.find(x => x.ID === box.dataset.warning);
  if (!v) return;
  const enabled = box.checked;
  box.checked = !v.WarningsOff;
  if (busy || !welcomeDraft || $("#welcome-open").disabled || unavailable(v)) return;
  run(async () => {
    quickWarnings.inert = true;
    announce("#welcome-error", "");
    let problem = "";
    try {
      if (await request("settings/warnings", { ID: v.ID, Revision: v.RulesRevision, Enabled: enabled }) !== true)
        throw Error();
    } catch (error) {
      if (error === superseded || !welcomeDraft) return;
      problem = error.status ? error.message : "Save unconfirmed. Review this drive before trying again.";
    } finally {
      quickWarnings.inert = false;
    }
    await refresh(true);
    if (!welcomeDraft) return;
    if (problem) {
      announce("#welcome-error", problem);
      $("#welcome-error").focus();
    } else {
      focusWarning(v.ID);
    }
  });
};

const displayName = $("#welcome-name");
let welcomeDraft;
function clearWelcome() {
  welcome.hidden = true;
  welcomeDraft = null;
  welcome.reset();
  displayName.value = "";
  $("#welcome-help").open = false;
  $("#welcome-more").setAttribute("aria-expanded", "false");
  announce("#welcome-more", "");
  announce("#welcome-attention", "");
  $("#welcome-manage").hidden = true;
  announce("#welcome-discovery", "");
  $("#welcome-drives").replaceChildren();
  $("#welcome-found").replaceChildren();
  $("#welcome-limits").replaceChildren();
  announce("#welcome-status", "");
  announce("#welcome-error", "");
}
function welcomeControls(offline = false) {
  const stale = welcomeDraft.revision !== data.Welcome;
  $("#welcome-manage").disabled = offline || stale;
  quickWarnings.inert = offline || stale;
  $("#welcome-reload").hidden = offline || !stale;
  $("#welcome-skip").hidden = displayName.value === welcomeDraft.name;
  $("#welcome-skip").disabled = $("#welcome-open").disabled = $("#welcome-rules").disabled = offline || stale;
  $("#welcome-rules").hidden = !data.Volumes.length;
  announce("#welcome-status", offline ? "Connection lost. Readings may be out of date. Reconnecting…" :
    stale ? "Server settings changed elsewhere. Load the current name before continuing." : "");
}
function loadWelcomeName() {
  welcomeDraft = { name: data.Server, revision: data.Welcome };
  displayName.value = data.Server;
  announce("#welcome-error", "");
  welcomeControls();
}
// Inventory can include inaccessible, stopped or ignored mounts. Only offer
// the primary selection action for drives the current menu actually allows.
function welcomeStorage(found) {
  const choosing = found?.Host && !data.Volumes.length;
  const items = choosing && !found.Unavailable && !found.Offline ? found.Items : [];
  const eligible = new Set(data.Management?.Rows.filter(r => r.Mode === "available" && r.Available)
    .map(r => r.Relative));
  const ready = items.filter(item => eligible.has(item.Name));
  const preview = ready.concat(items.filter(item => !eligible.has(item.Name))).slice(0, 3);
  const choose = ready.length > 0;
  const list = $("#welcome-found");
  const manage = $("#welcome-manage");
  const open = $("#welcome-open");
  list.hidden = !preview.length;
  list.innerHTML = preview.map(detectedRow).join("");
  announce("#welcome-storage", choosing ? "Your drives" : "Monitored storage");
  announce("#welcome-manage", choose ? "Choose drives" : "Manage drives");
  manage.className = choose ? "primary" : "secondary";
  open.className = choose ? "secondary" : "primary";
  announce("#welcome-open", choose ? "Decide later" : "Open dashboard");
  manage.type = choose ? "submit" : "button";
  let summary = found ? discoverySummary(found) : "";
  if (choosing) {
    if (found.Offline || found.Unavailable) summary += ". Check the reader in Portainer. We’ll retry automatically.";
    else if (!found.Refreshing && !found.Checking) {
      if (choose) summary += ". Choose what to monitor. Warnings start off.";
      else if (items.some(accessNeeded)) summary += ". Check access in Manage drives.";
      else if (items.length) summary += ". Review these in Manage drives.";
      else summary += ". We’ll check again every 10 minutes.";
    }
  } else if (found && !data.Volumes.length) summary = "Monitoring is off. " + summary;
  announce("#welcome-discovery", summary);
}
function showWelcome() {
  const first = welcome.hidden;
  if (first) {
    $("#session").hidden = $("#login").hidden = $("#reconnect").hidden = true;
    $("#entry").hidden = welcome.hidden = false;
    document.title = "Your server · DiskBeacon";
    loadWelcomeName();
    $("#welcome-title").focus();
    window.scrollTo(0, 0);
  }
  welcomeControls();
  $("#welcome-empty").hidden = !!data.Volumes.length || !!data.Discovery;
  const found = data.Discovery;
  $("#welcome-manage").hidden = !found || !data.Management;
  welcomeStorage(found);
  $("#welcome-drives").hidden = $("#welcome-help").hidden = !data.Volumes.length;
  const attention = data.Volumes.filter(v => ["bad", "warn"].includes(tone(displayState(v)))).length;
  announce("#welcome-attention", data.Volumes.length > 3 && attention ?
    attention + (attention === 1 ? " drive needs attention" : " drives need attention") : "");
  // Keep the draft, keyboard focus and disclosures on polls.
  const drives = data.Volumes.map(v => {
    const free = unavailable(v) ? "" : `<small>${size(v.Available)} free of ${size(v.Total)}</small>`;
    return `<li class="spread"><div class="row">${icon("drive")}<div><bdi>${esc(v.Name)}</bdi>${free}</div></div>${pill(displayState(v))}</li>`;
  });
  const active = document.activeElement.dataset.warning;
  const limits = data.Volumes.map(v => `<li>${warningSwitch(v, true)}</li>`);
  for (const [list, rows] of [[$("#welcome-drives"), drives], [$("#welcome-limits"), limits]]) {
    const html = rows.join("");
    if (list.innerHTML !== html) list.innerHTML = html;
  }
  if (active) focusWarning(active);
  expandWelcome($("#welcome-more").getAttribute("aria-expanded") === "true");
}
function expandWelcome(expanded) {
  const button = $("#welcome-more");
  button.hidden = data.Volumes.length <= 3;
  button.setAttribute("aria-expanded", String(expanded));
  announce("#welcome-more", expanded ? "Show fewer" : "Show all " + data.Volumes.length);
  for (const list of ["#welcome-drives", "#welcome-limits"]) {
    $(list).classList.toggle("collapsed", !expanded);
  }
}
function finishWelcome(action) {
  if (!welcomeDraft || $("#welcome-open").disabled) return;
  run(async () => {
    const body = { Action: "finish", Revision: welcomeDraft.revision };
    if (action !== "skip" && displayName.value !== welcomeDraft.name) {
      body.Name = displayName.value.trim();
      if (!validNameLength(body.Name)) {
        announce("#welcome-error", nameLengthHint);
        displayName.focus();
        return;
      }
    }
    displayName.readOnly = true;
    announce("#welcome-error", "");
    try {
      const saved = await request("settings/server", body);
      if (!validProfile(saved) || saved.Revision === body.Revision ||
          saved.Name !== (body.Name ?? welcomeDraft.name)) throw Error();
      if (action === "rules" && vol()) page = "rules";
    } catch (error) {
      if (error === superseded || !welcomeDraft) return;
      if (error.status === 400) {
        announce("#welcome-error", error.message);
        displayName.focus();
        return;
      }
      // A lost response can still mean a committed write. Read back once,
      // never send another command on reconnect.
      announce("#welcome-error", "Couldn’t confirm the save. Checking your settings…");
    } finally {
      displayName.readOnly = false;
    }
    await refresh(true);
    if (welcomeDraft && $("#welcome-error").textContent) {
      announce("#welcome-error", "Save unconfirmed. Review your settings before trying again.");
    }
  });
}
displayName.oninput = () => {
  if (!welcomeDraft) return;
  $("#welcome-skip").hidden = displayName.value === welcomeDraft.name;
  announce("#welcome-error", "");
};
$("#welcome-more").onclick = event => expandWelcome(event.currentTarget.getAttribute("aria-expanded") !== "true");
$("#welcome-reload").onclick = () => {
  loadWelcomeName();
  displayName.focus();
};
$("#welcome-logout").onclick = signOut;
$("#welcome-skip").onclick = () => finishWelcome("skip");
welcome.onsubmit = event => {
  event.preventDefault();
  if (event.submitter?.id === "welcome-manage") return openDrives();
  finishWelcome(event.submitter?.id === "welcome-rules" ? "rules" : "open");
};

function saveServerName(reset) {
  if (!serverProfile || $("#server-save").disabled) return;
  run(async () => {
    const body = { Action: reset ? "reset" : "rename", Revision: serverProfile.Revision };
    if (!reset) {
      body.Name = serverName.value.trim();
      if (!validNameLength(body.Name)) {
        announce("#server-error", nameLengthHint);
        serverName.focus();
        return;
      }
      if (body.Name === serverProfile.Name) return closeServerSettings();
    }
    serverControls(false);
    serverName.readOnly = true;
    announce("#server-error", "");
    try {
      const saved = await request("settings/server", body);
      if (!validProfile(saved) || saved.Custom === reset ||
          saved.Name !== (reset ? serverProfile.Default : body.Name)) throw Error();
      data.Server = saved.Name;
      renderHost();
      closeServerSettings();
      notice(reset ? "Using the configured name" : "Server name saved");
    } catch (error) {
      if (!serverProfile || error === superseded) return;
      // Only a rejected input is safe to correct against the same snapshot.
      // After an uncertain reply require a fresh read before another save.
      if (error.status !== 400) serverProfile = null;
      announce("#server-error", error.status ? error.message :
        "Couldn’t confirm the save. Reopen settings to check the current name.");
      $("#server-error").focus();
    } finally {
      serverName.readOnly = false;
      serverControls(true);
    }
  });
}
$("#server-form").onsubmit = (event) => {
  event.preventDefault();
  saveServerName(false);
};
$("#server-reset").onclick = () => saveServerName(true);
$("#server-cancel").onclick = () => { if (!busy) closeServerSettings(); };
serverDialog.oncancel = (event) => {
  event.preventDefault();
  if (!busy) closeServerSettings();
};

function cancelDraft() {
  if (editor?.Ticket) {
    const { ID, Revision, Ticket } = editor;
    delete editor.Ticket;
    // Abandon only this receipt. Expiry is the backstop on a lost reply.
    request(connectionPath, { Kind: choice, ID, Action: "cancel", Revision, Ticket }).catch(() => {});
  }
}
function navigate(p) {
  cancelDraft();
  clearNotice();
  jobPage = 0;
  pendingFile = null;
  page = p;
  editor = choice = null;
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
    const el = $("#entry").hidden ? $("#panel .error") : $("#auth-error");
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
let fileRead = 0;
// A manual edit, even one the user later erases, supersedes a pending file.
$("#code").addEventListener("input", () => {
  fileRead++;
  announce("#pair-status", "");
});
$("#pair-check").onclick = () => { if (!polling) refresh(true); };
$("#pair-choose").onclick = () => { if (!busy) $("#pair-file").click(); };
$("#pair-file").onchange = async (e) => {
  const file = e.target.files[0];
  const id = ++fileRead;
  e.target.value = "";
  if (!file || busy || $("#pair-choose").hidden) return;
  const started = sequence;
  const input = $("#code");
  input.value = "";
  announce("#pair-status", "");
  let text = "";
  try { if (file.size === 65) text = await file.text(); } catch {}
  if (id !== fileRead || started !== sequence || input.value || busy || $("#pair-choose").hidden) return;
  if (!/^[0-9a-f]{64}\n$/.test(text)) {
    $("#auth-error").textContent = "Choose the original setup.txt from Portainer.";
    input.focus();
    return;
  }
  input.value = text.trim();
  announce("#pair-status", "File loaded. Delete your download after setup.");
  $("#auth-error").textContent = "";
  $("#code-help").open = $("#pair-manual").open = false;
  $("#login").elements.username.focus();
};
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
  if (e.target.id === "space-warnings") {
    const off = !e.target.checked;
    // A changed threshold must remain visible for review until saved.
    const edited = Array.from($("#rule-fields").querySelectorAll("[name]")).some(
      input => input.value !== String(vol().Rules[input.name]));
    $("#rule-fields").hidden = $("#rule-fields").disabled = off && !edited;
    $("#quiet-info").hidden = !off;
    $("#show-limits").hidden = edited;
  }
  if (e.target.id === "picker") {
    jobPage = 0;
    selected = e.target.value;
    render();
  }
});
$("#panel").addEventListener("input", e => {
  if (e.target.closest("#rule-fields")) previewLimits($("#rules"), vol());
});
$("#panel").addEventListener("submit", (e) => {
  e.preventDefault();
  if (e.target.id === "service" && !editor?.Ticket) return run(() => editService("test"));
  if (e.target.id !== "rules") return;
  run(() => saveRules(e.target));
});
$("#session").addEventListener("click", (e) => {
  const b = e.target.closest("button");
  if (!b || busy) return;
  const { page: p, id, action: k } = b.dataset;
  if (k === "more-shares" && canGuideSharing(vol())) {
    shareDraft = { id: selected, revision: data.Management.Revision };
    shareDialog.showModal();
    $("#share-paths").focus();
    return;
  }
  if (b.id === "show-limits" || k === "review-limits") {
    if (k === "review-limits") navigate("rules");
    $("#show-limits").hidden = true;
    $("#rule-fields").hidden = $("#rule-fields").disabled = false;
    $("#rules").elements.Unit.focus();
    return;
  }
  if (k === "reading-low" || k === "reading-high" || k === "reading-pin") {
    const plot = $("#timeline"), points = historyView.points;
    if (k !== "reading-pin") {
      const best = points.reduce((at, p, j) =>
        (k === "reading-low" ? p.free < points[at].free : p.free > points[at].free) ? j : at, 0);
      pickPoint(plot, best);
      return;
    }
    const i = Number(plot.getAttribute("aria-valuenow"));
    historyView.anchor = historyView.anchor ? null : points[i];
    b.textContent = historyView.anchor ? "Clear comparison" : "Compare from here";
    return pickPoint(plot, i);
  }
  if (k === "reading-prev" || k === "reading-next") {
    if (b.getAttribute("aria-disabled") === "true") return;
    const plot = $("#timeline");
    return pickPoint(plot, Number(plot.getAttribute("aria-valuenow")) + (k === "reading-prev" ? -1 : 1));
  }
  if (k?.startsWith("range-")) {
    const days = Number(k.slice(6));
    if (!historyView || historyView.days === days || !periods.some(([n]) => n === days)) return;
    historyView = { id: selected, days, loading: days > 7 && data.Trend?.ID !== selected };
    if (historyView.loading) {
      // Retire the old interactive plot before the dashboard request.
      render();
      return refresh(true);
    }
    return render();
  }
  if (k === "manage") return openDrives();
  if (k?.startsWith("alert-rules:")) {
    // Discovered drives have a web: prefix. Keep the entire opaque ID.
    const [, topic, ...parts] = k.split(":");
    const drive = parts.join(":");
    if (page !== "connections" || data.Readonly || !data.Topics?.some(t => t.ID === topic && t.Drives?.includes(drive)) ||
        !data.Volumes.some(v => v.ID === drive)) return;
    selected = drive;
    sortGrowth = false;
    navigate("rules");
    $("#space-warnings").focus();
    return;
  }
  if (k === "review-drive") return openDrives(vol()?.ID);
  if (k === "server-settings") return run(openServerSettings);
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
    if (k === "discover" || k === "retry-storage") {
      if (!data.Discovery || data.Discovery.Checking) return;
      try {
        await request("discovery/refresh", {});
        notice("Storage refresh requested");
      } catch (error) {
        if (error === superseded || !data) return;
        notice(error.status === 429 ? error.message : "Refresh unconfirmed. Checking the current list.");
      }
      return refresh(true);
    }
    if (k === "protection") return navigate("connections");
    if (k.startsWith("guard:")) return controlAction(k);
    if (k === "rules" || k === "overview") {
      navigate(k);
      return;
    }
    if (k === "allow-scans") {
      const row = data.Management?.Rows.find(r => r.ID === selected);
      if (!row?.CanInspect || row.Insights || !vol() || scanPause(vol()) || data.Readonly || data.Scanning) return;
      let saved = false;
      try {
        saved = await request("settings/drives", { Action: "folders", IDs: [row.ID], Revision: data.Management.Revision }) === true;
      } catch (e) {
        if (e === superseded || !data) return;
        notice(e.status ? e.message : "Save unconfirmed. Check scan access before trying again.");
      }
      await refresh(true);
      if (saved && selected === row.ID && data?.Management?.Rows.some(r => r.ID === selected && r.Insights)) {
        notice("Scans allowed. Choose what to scan.");
        $('[data-action="scan"]')?.focus();
      }
      return;
    }
    if (k === "pick-folders") return openFolderPicker();
    if (["scan", "scan-all", "scan-saved", "cancel"].includes(k)) {
      if (vol()?.Managed) {
        const row = data.Management?.Rows.find(r => r.ID === selected);
        if (!row || (k !== "cancel" && (!row.Insights || scanPause(vol()) || data.Scanning || !!row.Selected !== (k !== "scan")))) return;
        const Action = k === "cancel" ? "cancel" : k === "scan-saved" ? "inspect-saved" : "inspect";
        await request("settings/drives", { Action, IDs: [selected], Revision: data.Management.Revision });
      } else if (k === "scan" || k === "cancel") await request(k, { ID: selected });
      await refresh(true);
      return;
    }
    if (k === "growth" || k === "size") {
      sortGrowth = k === "growth";
      render();
      return;
    }
    if (k.startsWith("topic:")) return topicAction(k);
    if (k === "back") {
      navigate("connections");
      return;
    }
    if (k === "add") {
      clearNotice();
      names = { ntfy: "ntfy", qb: "qBittorrent", sab: "SABnzbd" };
      options = await request("providers");
      options.picker = true;
      render();
      return;
    }
    if (k.startsWith("choose-") || k.startsWith("edit-")) {
      names = { ntfy: "ntfy", qb: "qBittorrent", sab: "SABnzbd" };
      clearNotice();
      const kind = k.split("-")[1];
      editor = options.some(p => p.Kind === kind) ? null :
        await request(connectionPath, { Kind: kind, Action: "open",
          Revision: k.startsWith("edit-") ? data.WebLinks?.[kind] : undefined,
          ...(kind === "ntfy" && k.startsWith("choose-") ? {ID:"new"} : {}) });
      choice = kind;
      tested = false;
      render();
      $("#service input:not(:disabled)")?.focus();
      return;
    }
    if (editor && k === "adjust-link") {
      cancelDraft();
      delete editor.Ticket;
      serviceStep();
      $("#service-fields input").focus();
      return;
    }
    const op = k.startsWith("off-") ? "disconnect" : k === "saveLink" ? "save" : k;
    if (editor && op !== "disconnect") return editService(op);
    const kind = k.slice(4);
    if (op === "disconnect" && data.WebLinks?.[kind]) {
      if (!confirm("Disconnect this service and remove its saved credentials?")) return;
      await request(connectionPath, { Kind: kind, Action: op, Revision: data.WebLinks[kind] });
      await refresh(true);
      notice("Disconnected");
      return;
    }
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
    if (op === "test" || op === "send") {
      tested = op === "send";
      render();
    }
    await request("connection", { ID: op === "disconnect" ? k.slice(4) : choice, Action: op });
    if (op === "test") {
      tested = true;
      render();
      return;
    }
    if (op === "send") {
      tested = "sent";
      render();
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
