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
      self.append(el("p", "", "On this server's muninn-measure add-on."));
      const b = el("button", "", "Measure on this server");
      b.disabled = true;
      b.title = "Coming with muninn-measure";
      self.append(b);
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

  return { fromConfig, requestURL, requestButton, render, command };
})();
