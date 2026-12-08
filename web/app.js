// Muninn web page: loads the WebAssembly build, collects console.log files from pickers or drag and drop, and shows
// the report. Files are read as streams inside the browser; nothing is uploaded.
"use strict";

const $ = (id) => document.getElementById(id);
let ready = null; // Promise resolved when muninn is loaded
let sessions = []; // [{name, file}]
let initcosts = []; // initcost.json files, [{name, file}]
let configs = []; // server configs (config.json), [{name, mods}]: only their mod lists are kept
let measureAddon = null; // muninn-web.json says muninn-measure is connected (behind muninn-web only)
let mods = []; // files of the picked mod folder, [{path, file}]
let cache = new Map(); // view key -> {report, findings, timeline}; findings and timeline only for single sessions
let tab = "report"; // "report", "charts" or "budget"
let drawn = null; // the result whose charts are in #charts
let budgeted = null; // the result whose script budget is in #budget
let graphed = null; // the result whose dependency graph is in #deps

async function sha256(bytes) {
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, "0")).join("");
}

async function load() {
  const res = await fetch("muninn.wasm");
  if (!res.ok) throw new Error("muninn.wasm: " + res.status);
  const bytes = await res.arrayBuffer();
  const hash = await sha256(bytes);
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  go.run(instance);
  const build = $("build");
  build.textContent = "";
  build.append(`Muninn ${muninn.version} · `);
  const a = document.createElement("a");
  a.href = `https://github.com/ravens-arma/ravens/tree/${muninn.commit}`;
  a.textContent = `commit ${muninn.commit.slice(0, 7)}`;
  build.append(a, ` · built with ${muninn.go} · muninn.wasm SHA-256 ${hash}`);
  $("verify-hash").textContent = hash.slice(0, 12);
}

// addFiles keeps what Muninn would read: console.log files inside folders, any file picked on its own; .json files
// go to initcosts (initcost.json of muninn initcost).
function addFiles(list) {
  const found = [];
  initcosts = [];
  budgeted = null;
  graphed = null;
  for (const { path, file } of list) {
    if (file.name.toLowerCase().endsWith(".json")) {
      initcosts.push({ name: path, file });
      continue;
    }
    const inFolder = path.includes("/");
    if (inFolder && file.name !== "console.log") continue;
    found.push({ name: path, file });
  }
  const byName = (a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0);
  found.sort(byName);
  initcosts.sort(byName);
  return found;
}

function fromInput(input) {
  return Array.from(input.files, (f) => ({ path: f.webkitRelativePath || f.name, file: f }));
}

// Drag and drop: walk dropped folders through the entries API.
async function fromDrop(items) {
  const out = [];
  const walk = async (entry) => {
    if (entry.isFile) {
      const file = await new Promise((ok, fail) => entry.file(ok, fail));
      out.push({ path: entry.fullPath.replace(/^\//, ""), file });
    } else if (entry.isDirectory) {
      const reader = entry.createReader();
      for (;;) {
        const batch = await new Promise((ok, fail) => reader.readEntries(ok, fail));
        if (batch.length === 0) break;
        for (const e of batch) await walk(e);
      }
    }
  };
  const entries = Array.from(items, (i) => (i.webkitGetAsEntry ? i.webkitGetAsEntry() : null)).filter(Boolean);
  for (const e of entries) await walk(e);
  return out;
}

function status(text, error = false) {
  $("status").textContent = text;
  $("status").classList.toggle("error", error);
}

async function start(list) {
  // picking only initcost.json files adds them to the logs already open (and only logs keeps the initcost.json
  // files), so a log and its measurement can be picked one after the other
  const json = list.filter((x) => x.file.name.toLowerCase().endsWith(".json"));
  const keepSessions = json.length === list.length && sessions.length > 0;
  const keepInitcosts = json.length === 0 && initcosts.length > 0;
  const oldSessions = sessions, oldInitcosts = initcosts, oldView = $("view").value;
  sessions = addFiles(list);
  if (keepSessions) {
    sessions = oldSessions;
    initcosts = [...oldInitcosts.filter((o) => !initcosts.some((n) => n.name === o.name)), ...initcosts];
  } else if (keepInitcosts) {
    initcosts = oldInitcosts;
  }
  // .json files: a server config (game.mods) goes to the Measure modset view, anything else is an initcost.json
  const found = [];
  for (const f of initcosts) {
    const parsed = RavensMeasure.fromConfig(await f.file.text().catch(() => ""));
    if (parsed) found.push({ name: f.name, mods: parsed.mods });
  }
  if (found.length) {
    configs = found;
    initcosts = initcosts.filter((f) => !found.some((c) => c.name === f.name));
  } else if (!keepSessions) {
    configs = [];
  }
  if (!keepSessions) cache = new Map();
  document.body.classList.add("has-result");
  $("result").hidden = false;
  $("report").textContent = "";
  const view = $("view");
  view.textContent = "";
  if (sessions.length === 0 && initcosts.length === 0 && configs.length === 0) {
    status("No console.log found. Pick a session folder, a logs folder, console.log files, an initcost.json or a server's config.json.", true);
    return;
  }
  if (sessions.length > 1) view.add(new Option(`Comparison of ${sessions.length} sessions`, "compare"));
  sessions.forEach((s, i) => view.add(new Option(`#${i + 1} ${s.name}`, String(i))));
  initcosts.forEach((s, i) => view.add(new Option(`Init cost: ${s.name}`, `ic${i}`)));
  configs.forEach((s, i) => view.add(new Option(`Measure modset: ${s.name}`, `mc${i}`)));
  if (keepSessions && found.length) {
    view.value = `mc${configs.length - 1}`;
    await show(view.value);
    return;
  }
  if (keepSessions && [...view.options].some((o) => o.value === oldView) && !oldView.startsWith("ic")) {
    view.value = oldView; // stay on the session: the Script budget tab now uses the added measurement
    await show(view.value);
    status(`Added ${json.map((x) => x.file.name).join(", ")}: the Script budget tab uses it if it measured this modset; the menu above shows it on its own.`);
    return;
  }
  await show(view.value);
}

function hideViews() {
  for (const id of ["report", "charts", "tabs", "budget", "findings-tools", "report-tools", "server", "initcost", "measure"]) $(id).hidden = true;
}

async function showMeasure(key) {
  const c = configs[Number(key.slice(2))];
  hideViews();
  const box = $("measure");
  box.hidden = false;
  if (measureAddon === null) {
    measureAddon = await fetch("muninn-web.json", { cache: "no-cache" }).then((r) => (r.ok ? r.json() : null))
      .then((j) => !!(j && j.measure)).catch(() => false);
  }
  RavensMeasure.render(box, c.mods, `Measure modset: ${c.name}`, measureAddon);
  status("");
}

async function showInitcost(key) {
  const f = initcosts[Number(key.slice(2))];
  $("report").hidden = true;
  $("charts").hidden = true;
  $("tabs").hidden = true;
  $("budget").hidden = true;
  $("findings-tools").hidden = true;
  $("report-tools").hidden = true;
  $("server").hidden = true;
  const box = $("initcost");
  box.hidden = false;
  try {
    status(`Reading ${f.name}…`);
    RavensInitcost.render(box, JSON.parse(await f.file.text()), f.name);
    status("");
  } catch (err) {
    box.textContent = "";
    status(`${f.name}: ${err.message || err}`, true);
  }
}

async function show(key) {
  $("initcost").hidden = true;
  $("measure").hidden = true;
  $("report-tools").hidden = false;
  if (key.startsWith("ic")) return showInitcost(key);
  if (key.startsWith("mc")) return showMeasure(key);
  const chosen = key === "compare" ? sessions : [sessions[Number(key)]];
  const size = chosen.reduce((n, s) => n + s.file.size, 0);
  status(`Reading ${(size / 1048576).toFixed(1)} MB…`);
  $("report").textContent = "";
  $("findings-tools").hidden = true;
  $("tabs").hidden = true;
  $("charts").hidden = true;
  $("budget").hidden = true;
  $("report").hidden = false;
  try {
    await ready;
    let result = cache.get(key);
    if (result === undefined) {
      result =
        key === "compare"
          ? await muninn.compare(sessions)
          : await muninn.analyse(sessions[Number(key)], {}, mods);
      cache.set(key, result);
    }
    $("report").textContent = result.report;
    showServer(result);
    $("findings-tools").hidden = !result.findings;
    $("limits").hidden = key === "compare"; // the lengths are for a single session's lists
    $("tab-charts").hidden = !result.timeline;
    $("tab-budget").hidden = !result.findings; // single sessions only
    $("tab-authors").hidden = !result.findings;
    $("tab-deps").hidden = !result.findings;
    $("tabs").hidden = !result.timeline && !result.findings;
    showTab(tab, result);
    status("");
  } catch (err) {
    status(String(err.message || err), true);
  }
}

// showTab shows the report or the charts of result; the charts are drawn when first shown.
function showTab(which, result) {
  if (which === "charts" && !result.timeline) which = "report";
  if ((which === "budget" || which === "authors" || which === "deps") && !result.findings) which = "report";
  for (const t of ["report", "charts", "budget", "deps", "authors"]) {
    $(t).hidden = which !== t;
    $(`tab-${t}`).setAttribute("aria-selected", String(which === t));
  }
  $("report-tools").hidden = which === "budget" || which === "authors" || which === "deps";
  if (which === "deps" && graphed !== result) {
    graphed = result;
    RavensDeps.render($("deps"), result.findings, result.modreports, mods.length > 0);
  }
  if (which === "authors") RavensReports.render($("authors"), result.modreports, mods.length > 0);
  if (which === "budget" && budgeted !== result) {
    budgeted = result;
    // initcost.json files picked with the log: a measurement of the whole modset gives the exact room
    Promise.all(initcosts.map((s) => s.file.text().then(JSON.parse).catch(() => null)))
      .then((list) => RavensBudget.render($("budget"), JSON.parse(result.findings), list.filter(Boolean)));
  }
  if (which === "charts" && drawn !== result) {
    RavensChart.render($("charts"), JSON.parse(result.timeline));
    drawn = result;
  }
}

function download(name, text, type) {
  const url = URL.createObjectURL(new Blob([text], { type }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function init() {
  ready = load().catch((err) => {
    $("build").textContent = "Muninn could not be loaded: " + (err.message || err);
    throw err;
  });

  $("pick-files").addEventListener("change", (e) => start(fromInput(e.target)));
  $("pick-folder").addEventListener("change", (e) => start(fromInput(e.target)));
  $("view").addEventListener("change", (e) => show(e.target.value));
  for (const which of ["report", "charts", "budget", "deps", "authors"]) {
    $(`tab-${which}`).addEventListener("click", () => {
      tab = which;
      const result = cache.get($("view").value);
      if (result) showTab(tab, result);
    });
  }
  $("pick-mods").addEventListener("change", async (e) => {
    mods = Array.from(e.target.files, (f) => ({ path: f.webkitRelativePath || f.name, file: f }));
    const packages = new Set(mods.filter((m) => /\.gproj$/.test(m.path)).map((m) => m.path.replace(/[^/]*$/, ""))).size; // any <name>.gproj, one per folder
    $("mods-status").textContent = `${packages} mod packages in the folder`;
    cache = new Map();
    if (sessions.length > 0) await show($("view").value);
  });

  const drop = $("drop");
  for (const t of ["dragenter", "dragover"]) {
    document.addEventListener(t, (e) => {
      e.preventDefault();
      drop.classList.add("over");
    });
  }
  document.addEventListener("dragleave", (e) => {
    if (e.target === document.documentElement || !e.relatedTarget) drop.classList.remove("over");
  });
  document.addEventListener("drop", async (e) => {
    e.preventDefault();
    drop.classList.remove("over");
    await start(await fromDrop(e.dataTransfer.items));
  });

  $("copy").addEventListener("click", async () => {
    await navigator.clipboard.writeText($("report").textContent);
    status("Copied.");
  });
  $("save").addEventListener("click", () => download("report.txt", $("report").textContent, "text/plain"));
  $("save-findings").addEventListener("click", async () => {
    const key = $("view").value;
    const result = cache.get(key);
    if (!result || !result.findings) return;
    const limits = {
      intervals: Number($("lim-intervals").value),
      hitches: Number($("lim-hitches").value),
      messages: Number($("lim-messages").value),
    };
    if (key === "compare" || (limits.intervals === 10 && limits.hitches === 10 && limits.messages === 10)) {
      download("findings.json", result.findings, "application/json");
      return;
    }
    try {
      status("Writing findings.json …");
      const custom = await muninn.analyse(sessions[Number(key)], limits, mods); // reads the log again
      download("findings.json", custom.findings, "application/json");
      status("");
    } catch (e) {
      status(String(e.message || e), true);
    }
  });
}

document.addEventListener("DOMContentLoaded", init);

// Wrap lines: the report keeps its columns, long lines wrap instead of scrolling; remembered in this browser.
{
  const wrap = $("wrap");
  let on = false;
  try { on = localStorage.getItem("muninn.wrap") === "1"; } catch (e) { /* storage blocked */ }
  wrap.checked = on;
  $("report").classList.toggle("wrap", on);
  wrap.addEventListener("change", () => {
    $("report").classList.toggle("wrap", wrap.checked);
    try { localStorage.setItem("muninn.wrap", wrap.checked ? "1" : "0"); } catch (e) { /* storage blocked */ }
  });
}

// showServer shows the server's name from Huginn (in the timeline, never in findings.json) next to the session.
function showServer(result) {
  let name = "";
  try {
    name = (result.timeline && JSON.parse(result.timeline).server) || "";
  } catch (e) { /* no timeline */ }
  $("server").textContent = name;
  $("server").title = name ? "server name, from Huginn" : "";
  $("server").hidden = !name;
}
