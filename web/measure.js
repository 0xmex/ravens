// Muninn web page: measure a modset. From a server's config.json (or the mods of a log the community data lacks) it
// builds a measurement request for ravens-data, the muninn initcost command, and (behind muninn-web with the
// muninn-measure add-on) a measurement on the unit's own server. Only the mod list is read from config.json, never
// stored or sent: the file holds the server's passwords.
"use strict";

const RavensMeasure = (() => {
  const REPO = "https://github.com/ravens-arma/ravens-data";
  const MAX_URL = 8000; // what browsers and GitHub take reliably
  const ADDON = "https://github.com/ravens-arma/ravens/blob/main/docs/DESIGN.md#muninn-measure-add-on-to-muninn-web";

  const el = (tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  };
  const link = (href, text) => {
    const a = el("a", "", text);
    a.href = href;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    return a;
  };
  const GUID = /^[0-9A-Fa-f]{16}$/;
  const VERSION = /^[0-9A-Za-z][0-9A-Za-z.+_-]{0,31}$/;

  // fromConfig reads a server config's mod list; null when the text is no server config (no game.mods).
  function fromConfig(text) {
    let c;
    try {
      c = JSON.parse(text);
    } catch {
      return null;
    }
    const list = c && c.game && Array.isArray(c.game.mods) ? c.game.mods : null;
    if (!list) return null;
    const mods = [];
    const seen = new Set();
    for (const m of list) {
      const guid = m && typeof m.modId === "string" ? m.modId.trim().toUpperCase() : "";
      if (!GUID.test(guid) || seen.has(guid)) continue;
      seen.add(guid);
      const version = typeof m.version === "string" && VERSION.test(m.version.trim()) ? m.version.trim() : "";
      const name = typeof m.name === "string" ? m.name.replace(/[\r\n#|]/g, " ").trim().slice(0, 80) : "";
      mods.push({ guid, version, name });
    }
    return { mods, scenario: typeof c.game.scenarioId === "string" ? c.game.scenarioId : "" };
  }

  const line = (m, named) => `${m.guid}${m.version ? " " + m.version : ""}${named && m.name ? "   # " + m.name : ""}`;

  // requestURL opens ravens-data's request form filled in. Names go along while the link stays short enough; ok is
  // false when even the bare list is too long (then the list is copied and the form opened empty).
  function requestURL(mods) {
    const make = (named) => {
      const q = new URLSearchParams({ template: "request.yml", title: `Measurement request: ${mods.length} mods`,
        mods: mods.map((m) => line(m, named)).join("\n") });
      return `${REPO}/issues/new?${q}`;
    };
    for (const named of [true, false]) {
      const u = make(named);
      if (u.length <= MAX_URL) return { url: u, ok: true };
    }
    return { url: `${REPO}/issues/new?template=request.yml`, ok: false };
  }

  const command = (mods) => `muninn initcost -mods ${mods.map((m) => m.guid + (m.version ? "@" + m.version : "")).join(",")} -alone -limits -skip-known`;

  // requestButton is the "Have GitHub measure it" link for mods (used by the Script budget tab, too).
  function requestButton(mods, label = "Have GitHub measure it") {
    const r = requestURL(mods);
    const a = link(r.url, label);
    a.className = "button";
    if (!r.ok) {
      a.addEventListener("click", () => navigator.clipboard && navigator.clipboard.writeText(mods.map((m) => line(m, true)).join("\n")));
      a.title = "The list is too long for a link: it is copied, paste it into the form's Mods field.";
    }
    return a;
  }

  // render shows the modset and the ways to get it measured. measure: muninn-web reports a connected muninn-measure.
  function render(target, mods, title, measure) {
    target.textContent = "";
    target.append(el("h2", "", title));
    const intro = el("p", "ic-muted");
    intro.append("Only the mod list was read from this file: no passwords, no addresses, nothing else, and nothing left your browser. ",
      "Each mod is measured alone with what it needs; versions the ", link(`${REPO}`, "community data"), " holds already are answered at once.");
    target.append(intro);
    if (!mods.length) {
      target.append(el("p", "ic-bad", "The config lists no mods."));
      return;
    }
    const noVersion = mods.filter((m) => !m.version).length;

    const ways = el("div", "ms-ways");
    const gh = el("div", "ms-way");
    gh.append(el("h3", "", "GitHub measures it"), el("p", "", "Opens a request in ravens-data, filled in with this list. You submit it with your GitHub account; the reply says per mod when it is measured."));
    gh.append(requestButton(mods));
    const self = el("div", "ms-way");
    self.append(el("h3", "", "Measure it yourself"));
    if (measure) {
      self.append(el("p", "", "On this server's muninn-measure add-on: the password is the one set for it (MUNINN_MEASURE_TOKEN)."));
      const pw = el("input", "ms-pw");
      pw.type = "password";
      pw.placeholder = "Password";
      pw.autocomplete = "current-password";
      pw.addEventListener("change", () => poll()); // the status and the result need the password too
      pwField = pw;
      const b = el("button", "primary", "Measure on this server");
      b.addEventListener("click", () => start(pw.value, mods));
      self.append(pw, b);
    } else {
      const p = el("p", "");
      p.append("Needs the ", link(ADDON, "muninn-measure"), " add-on next to muninn-web on your own server.");
      const b = el("button", "", "Measure on this server");
      b.disabled = true;
      b.title = "Not connected: run muninn-web with muninn-measure";
      self.append(p, b);
    }
    const cli = el("div", "ms-way");
    cli.append(el("h3", "", "With Muninn on a computer"), el("p", "", "On a machine with the dedicated server; at the end Muninn offers to submit the result."));
    const cmd = command(mods);
    const copy = el("button", "", "Copy the command");
    copy.addEventListener("click", () => navigator.clipboard.writeText(cmd).then(() => { copy.textContent = "Copied"; }));
    cli.append(copy);
    ways.append(gh, self, cli);
    target.append(ways);
    if (measure) {
      progress = el("div", "ms-progress");
      target.append(progress);
      poll();
    }

    if (noVersion) target.append(el("p", "ic-muted", `${noVersion} of ${mods.length} mods have no version in the config: the newest version is measured for them.`));
    const table = el("table", "ic-table");
    const head = el("tr");
    for (const h of ["Mod", "GUID", "Version"]) head.append(el("th", "", h));
    table.append(head);
    for (const m of mods) {
      const tr = el("tr");
      const td = el("td");
      td.append(link(`https://reforger.armaplatform.com/workshop/${m.guid}`, m.name || m.guid));
      tr.append(td, el("td", "", m.guid), el("td", "", m.version || "newest"));
      table.append(tr);
    }
    target.append(table);
  }

  // Measuring on this server (muninn-measure behind muninn-web's /measure/).
  let progress = null; // the box of the shown view
  let pwField = null; // its password field: every request to muninn-measure carries the password
  let timer = 0;
  const auth = () => ({ Authorization: `Bearer ${pwField ? pwField.value : ""}` });
  // the only link the status may carry: ravens-data's issue form (the add-on's answers are not trusted with others)
  const SUBMIT = "https://github.com/ravens-arma/ravens-data/issues/new?";
  const STATES = { updating: "Updating the dedicated server", measuring: "Measuring" };

  const duration = (s) => {
    if (s < 0) return "estimating…";
    const h = Math.floor(s / 3600), m = Math.round((s % 3600) / 60);
    return h ? `about ${h} h ${m} min left` : m ? `about ${m} min left` : "less than a minute left";
  };

  async function start(password, mods) {
    if (!password) return show({ error: "Enter the password of muninn-measure." });
    const body = { mods: mods.map((m) => (m.version ? { guid: m.guid, version: m.version } : { guid: m.guid })) };
    // no scenario: the community data's values are measured on the default one, so this measurement stays comparable
    try {
      const r = await fetch("measure/start", { method: "POST", headers: { "Content-Type": "application/json", ...auth() }, body: JSON.stringify(body) });
      const j = await r.json().catch(() => ({ error: r.statusText }));
      if (!r.ok) return show({ error: j.error || r.statusText });
      show(j);
      poll();
    } catch (e) {
      show({ error: String(e.message || e) });
    }
  }

  async function poll() {
    clearTimeout(timer);
    if (!progress || !progress.isConnected) return;
    if (!pwField || !pwField.value) {
      progress.textContent = "";
      progress.append(el("p", "ic-muted", "Enter the password to see this server's measurements."));
      return;
    }
    let s;
    try {
      const r = await fetch("measure/status", { cache: "no-store", headers: auth() });
      s = r.status === 401 ? { error: "Wrong password." } : await r.json();
    } catch {
      s = { error: "muninn-measure does not answer" };
    }
    show(s);
    if (s.state === "updating" || s.state === "measuring") timer = setTimeout(poll, 5000);
  }

  function show(s) {
    if (!progress) return;
    progress.textContent = "";
    if (s.error && !s.state) {
      progress.append(el("p", "ic-bad", s.error));
      return;
    }
    if (!s.state || s.state === "idle") return;
    const running = s.state === "updating" || s.state === "measuring";
    if (running) {
      const head = el("p", "");
      head.append(el("strong", "", `${STATES[s.state]}: `), s.total ? `start ${s.done + 1} of ${s.total}, ${duration(s.eta_seconds)}` : "first start, the server downloads the mods…");
      progress.append(head);
      const bar = el("div", "ms-bar");
      const fill = el("div", "");
      fill.style.width = `${s.total ? Math.round((100 * s.done) / s.total) : 2}%`;
      bar.append(fill);
      progress.append(bar);
      if (s.line) progress.append(el("p", "ic-muted ic-small", s.line));
      const stop = el("button", "", "Cancel");
      stop.addEventListener("click", async () => {
        await fetch("measure/cancel", { method: "POST", headers: auth() })
          .then((r) => (r.ok ? null : r.json().then((j) => show({ error: j.error }))));
        poll();
      });
      progress.append(stop);
      return;
    }
    if (s.state === "failed") progress.append(el("p", "ic-bad", `The measurement failed: ${s.error}`));
    if (s.state === "cancelled") progress.append(el("p", "ic-muted", "The measurement was cancelled."));
    if (s.result) {
      const p = el("p", "");
      const when = s.finished ? ` (${s.finished.slice(0, 16).replace("T", " ")} UTC)` : "";
      p.append(el("strong", "", `Measurement of this server${when}: `));
      const dl = el("button", "", "Download initcost.json");
      dl.addEventListener("click", () => result().then((j) => {
        const url = URL.createObjectURL(new Blob([JSON.stringify(j, null, 1)], { type: "application/json" }));
        const a = el("a");
        a.href = url;
        a.download = "initcost.json";
        a.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
      }).catch((e) => show({ error: String(e.message || e) })));
      p.append(dl, " Pick it together with a log for the exact Script budget.");
      progress.append(p);
      if (typeof s.submit === "string" && s.submit.startsWith(SUBMIT)) {
        const sub = link(s.submit, "Submit it to the community data");
        sub.className = "button";
        const why = el("span", "ic-muted ic-small", s.submit_fits ? " with your GitHub account; the form is filled in."
          : " with your GitHub account; the measurement is too long for the link: paste the downloaded initcost.json into the Measurement field.");
        progress.append(sub, why);
      }
      const box = el("div", "ms-result");
      progress.append(box);
      result()
        .then((j) => typeof RavensInitcost !== "undefined" && RavensInitcost.render(box, j, "initcost.json"))
        .catch(() => {});
    }
  }

  function result() {
    return fetch("measure/result", { cache: "no-store", headers: auth() }).then((r) => {
      if (!r.ok) throw new Error(r.status === 401 ? "Wrong password." : `the result: ${r.status}`);
      return r.json();
    });
  }

  return { fromConfig, requestURL, requestButton, render, command };
})();
