// Muninn web page: the script budget of a session's modset. The modset comes from findings.json (Muninn's analysis
// of the log, in the browser); what each mod takes comes from the community data (ravens-data, measured with
// muninn initcost -alone -limits). Only the public index is downloaded, nothing is uploaded.
"use strict";

const RavensBudget = (() => {
  // the community data on GitHub, the single source of truth; a muninn-web container serves its own copy instead and
  // says so in muninn-web.json (same origin, so the page's connect-src 'self' holds)
  let DATA = "https://ravens-arma.github.io/ravens-data/";
  let INDEX = DATA + "data/index.json";
  let SOURCE = null; // muninn-web.json's state: commit, date, source, verified
  const OUTDATED_DAYS = 7;
  const GUIDE = "https://github.com/ravens-arma/ravens/blob/main/docs/ADMIN.md#script-limits-too-many-instructions-per-function-and-crashes-in-initglobals";
  const WHOLE = "https://github.com/ravens-arma/ravens/blob/main/docs/ADMIN.md#the-script-budget-on-muninns-page-added-up-or-measured";
  // what a server over each limit logs (docs/DESIGN.md "Script limits"; Muninn's findings script_limit_crash and
  // init_budget_exceeded)
  const LIMITS = [
    { key: "functions_types", title: "Functions and generic types",
      explain: "Every called script function and every generic type (array<…>, map<…>) of the game and all mods share one budget.",
      over: "Over it, the scripts compile, then the server crashes while setting them up:",
      error: "SCRIPT (E): Virtual Machine Exception … Function: '#InitGlobals'",
      after: "The file in the stack trace only came last; it is not the cause." },
    { key: "static_initializers", title: "Static initializers",
      explain: "Static variables with an initial value (and static arrays) of the game and all mods share a second, smaller budget.",
      over: "Over it, the Game script module does not compile and the server does not start:",
      error: "SCRIPT (E): Too many instructions per function",
      after: "The files these lines name only came after the budget ran out; they are not the cause." },
  ];
  const COLORED = 7; // series colors --s1..--s7; the rest is "other mods"
  // the game's own addons (core, data, DLCs such as Rally): findings.json marks them "official" (logged from the
  // server's ./addons folder); the game loads them in every start, so their scripts are in the room the game leaves.
  // core and data by GUID too, for findings.json of Muninn before 0.11.8.
  const GAME = new Set(["58D0FB3206B6F859", "5614BBCCBB55ED1C"]);
  const official = (m) => m.official || GAME.has(m.guid);

  const el = (tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  };
  const fmt = (n) => (n === undefined || n === null ? "–" : Number(n).toLocaleString("en-US"));
  const count = (n, one, many) => `${fmt(n)} ${n === 1 ? one : many}`;
  const cmpVersion = (a, b) => {
    const x = a.split(".").map(Number), y = b.split(".").map(Number);
    for (let i = 0; i < Math.max(x.length, y.length); i++) if ((x[i] || 0) !== (y[i] || 0)) return (x[i] || 0) - (y[i] || 0);
    return 0;
  };

  let index = null; // the community index, fetched once per page
  // where: on GitHub Pages muninn-web.json does not exist and the data comes from GitHub; behind muninn-web it names
  // the container's copy.
  let where = null;
  function locate() {
    if (!where) where = fetch("muninn-web.json", { cache: "no-cache" })
      .then((r) => (r.ok ? r.json() : null))
      .then((c) => {
        if (c && c.data) {
          DATA = new URL(c.data, location.href).href;
          INDEX = DATA + "data/index.json";
          SOURCE = c.state || { missing: true };
        }
      })
      .catch(() => {});
    return where;
  }
  function loadIndex() {
    // a time stamp instead of cache: "no-cache", whose request headers would need a CORS preflight GitHub Pages
    // does not answer; Pages lets browsers keep the file 10 minutes
    if (!index) index = locate().then(() => fetch(`${INDEX}?t=${Math.floor(Date.now() / 60000)}`)).then((r) => {
      if (!r.ok) throw new Error(`community data: ${r.status}`);
      return r.json();
    }).catch((e) => { index = null; throw e; });
    return index;
  }

  // share is what a mod adds to the mods it needs (own), or its values when it needs none.
  const share = (e) => e.own || ((e.needs || []).length ? null : e.values);

  // match finds each mod of the modset in the index for game: the same mod version first, else the newest other
  // version of that game. Entries that were withdrawn do not count.
  function match(modset, idx, game) {
    const byGUID = new Map();
    for (const e of idx) {
      if (e.game_version !== game || e.status === "withdrawn" || e.guid === "vanilla") continue;
      if (!byGUID.has(e.guid)) byGUID.set(e.guid, []);
      byGUID.get(e.guid).push(e);
    }
    return modset.map((m) => {
      const all = (byGUID.get(m.guid) || []).filter((e) => share(e));
      const same = all.find((e) => e.mod_version === m.version);
      const other = all.sort((a, b) => cmpVersion(b.mod_version || "0", a.mod_version || "0"))[0];
      const e = same || other;
      return { mod: m, entry: e, values: e ? share(e) : null, exact: !!same };
    });
  }

  // whole picks the initcost.json (muninn initcost -whole -limits, or -limits without -alone) whose modset is
  // closest to the log's, with the room it measured; null when none is close (at most a fifth of the mods differ).
  function whole(list, modset) {
    const log = new Set(modset.map((m) => m.guid));
    let best = null;
    for (const r of list || []) {
      if (r.kind !== "initcost" || r.mode === "alone" || !r.modset || !r.full || !r.full.limits || !r.vanilla || !r.vanilla.limits) continue;
      const set = new Set(r.modset.map((m) => m.guid));
      const added = modset.filter((m) => !set.has(m.guid));
      const removed = r.modset.filter((m) => !log.has(m.guid));
      const d = added.length + removed.length;
      if (d * 5 > Math.max(modset.length, 5) || (best && d >= best.d)) continue;
      best = { r, added, removed, d };
    }
    return best;
  }

  function render(target, findings, initcosts) {
    target.textContent = "";
    const modset = (findings.modset || []).filter((m) => !official(m));
    const dlc = (findings.modset || []).filter((m) => official(m) && !GAME.has(m.guid)).map((m) => m.name);
    const game = findings.session && findings.session.game_version;
    const head = el("div", "ic-head");
    head.append(el("h2", "", "Script budget"));
    const intro = el("p", "ic-muted");
    intro.append("What the mods of this session take under the two script limits all scripts of a server share, from the ",
      link(DATA, "community data"), " (each mod measured with muninn initcost -alone -limits). Only that public table is downloaded. ",
      link(GUIDE, "What are the script limits?"));
    head.append(intro);
    if (dlc.length) intro.append(` The game's DLCs (${dlc.join(", ")}) are part of the game here: it loads them in every start.`);
    target.append(head);
    if (!modset.length) {
      target.append(el("p", "ic-muted", "No modset in this log (no \"Loaded addons\" list)."));
      return;
    }
    const wait = el("p", "ic-muted", "Loading the community data …");
    target.append(wait);
    loadIndex().then((idx) => {
      wait.remove();
      const note = sourceNote();
      if (note) head.append(note);
      draw(target, modset, game, idx, started(findings), whole(initcosts, modset));
    }).catch((e) => {
      wait.className = "ic-bad";
      wait.textContent = `The community data could not be loaded (${e.message || e}). It needs a connection to ${INDEX}.`;
    });
  }

  // sourceNote says where the data came from when a muninn-web container serves it: commit and date always, a
  // warning when the copy is a mirror's (not checked against GitHub) or not fetched for OUTDATED_DAYS.
  function sourceNote() {
    if (!SOURCE) return null;
    if (SOURCE.missing) return null;
    const p = el("p", "ic-muted");
    const date = SOURCE.date ? SOURCE.date.slice(0, 10) : "?";
    const commit = (SOURCE.commit || "").slice(0, 7);
    const repo = "https://github.com/ravens-arma/ravens-data";
    // outdated counts from the last fetch (a verified copy is confirmed against GitHub at every sync, even when the
    // data did not change), not from the commit date
    const days = SOURCE.fetched ? (Date.now() - Date.parse(SOURCE.fetched)) / 86400000 : 0;
    const warn = !SOURCE.verified || days > OUTDATED_DAYS;
    if (warn) p.className = "bg-estimate";
    if (SOURCE.verified) p.append(`Community data from GitHub as of ${date} (commit `);
    else p.append(`A copy of the community data from ${SOURCE.source}, as of ${date} (commit `);
    p.append(link(`${repo}/commit/${SOURCE.commit}`, commit), ")");
    if (!SOURCE.verified) p.append(", served because GitHub could not be reached. It is not checked against GitHub yet: ", link(repo, "ravens-arma/ravens-data"), " is the source.");
    else p.append(".");
    if (days > OUTDATED_DAYS) p.append(` Outdated: last fetched ${Math.floor(days)} days ago.`);
    return p;
  }

  // started: the log shows a finished start (start-up time) and no failure from a script limit, so the modset fits
  // under both limits whatever the sum of the shares says.
  function started(f) {
    const ids = new Set((f.findings || []).map((x) => x.id));
    return !!(f.startup && f.startup.ready_seconds) && !ids.has("script_limit_crash") && !ids.has("init_budget_exceeded") && !ids.has("startup_failed");
  }

  function link(href, text) {
    const a = el("a", "", text);
    a.href = href;
    a.target = "_blank";
    a.rel = "noopener";
    return a;
  }

  function draw(target, modset, game, idx, ok, w) {
    const games = [...new Set(idx.filter((e) => e.guid === "vanilla" && e.status !== "withdrawn").map((e) => e.game_version))].sort(cmpVersion);
    let used = game;
    const note = el("p", "ic-muted ic-small");
    if (!games.length) {
      target.append(el("p", "ic-bad", "The community data has no measurement without mods yet."));
      return;
    }
    if (!game || !games.includes(game)) {
      used = games[games.length - 1];
      note.textContent = game
        ? `This server runs game ${game}; the community data has no values for it yet, so the values of ${used} are shown.`
        : `The log does not say the game version; the values of game ${used} are shown.`;
    } else {
      note.textContent = `Game ${game}.`;
    }
    const vanilla = idx.find((e) => e.guid === "vanilla" && e.game_version === used).values;
    const rows = match(modset, idx, used);
    const measured = rows.filter((r) => r.values);
    // colors follow the mod: the mods that take the most functions/types get one each, the same in both bars
    const top = measured.filter((r) => r.values.functions_types > 0 || r.values.static_initializers > 0)
      .sort((a, b) => b.values.functions_types - a.values.functions_types || b.values.static_initializers - a.values.static_initializers)
      .slice(0, COLORED);
    const color = new Map(top.map((r, i) => [r.mod.guid, i + 1]));

    const meters = el("div", "ic-meters");
    let wnote = null;
    if (w) {
      // the measured room, corrected by the own shares of the mods the log has and the measurement had not (and back)
      const shareOf = new Map(rows.map((r) => [r.mod.guid, r.values]));
      const unknown = w.added.filter((m) => !shareOf.get(m.guid));
      const versions = w.r.modset.filter((m) => { const x = modset.find((y) => y.guid === m.guid); return x && x.version && m.version && x.version !== m.version; });
      wnote = el("div", "ic-muted ic-small bg-whole");
      const p = el("p", "");
      p.append(link(WHOLE, "Measured as a whole"), `: initcost.json of ${w.r.date}, game ${w.r.game_version || "?"}, ${count(w.r.modset.length, "mod", "mods")}. `);
      if (!w.d) p.append("Same modset as this log: the free room below is measured, not added up.");
      else {
        const parts = [];
        if (w.added.length) parts.push(`${count(w.added.length, "mod", "mods")} more in this log (${names(w.added)})`);
        if (w.removed.length) parts.push(`${count(w.removed.length, "mod", "mods")} fewer (${names(w.removed)})`);
        p.append(`This log's modset differs: ${parts.join(", ")}. The free room is the measured one with their own shares from the community data taken off or added back, an estimate.`);
        if (unknown.length) p.append(` ${count(unknown.length, "mod is", "mods are")} not in the community data and not counted (${names(unknown)}).`);
      }
      wnote.append(p);
      if (w.r.game_version && game && w.r.game_version !== game) wnote.append(el("p", "ic-bad", `Measured on game ${w.r.game_version}, this server runs ${game}: measure again.`));
      if (versions.length) wnote.append(el("p", "", `${count(versions.length, "mod has", "mods have")} another version now (${names(versions)}): measure again for the exact room.`));
      for (const l of LIMITS) {
        let free = w.r.full.limits[l.key];
        for (const m of w.added) free -= (shareOf.get(m.guid) || {})[l.key] || 0;
        for (const m of w.removed) {
          const e = idx.find((x) => x.guid === m.guid && x.game_version === used && x.status !== "withdrawn" && share(x));
          free += e ? share(e)[l.key] || 0 : 0;
        }
        l.whole = { free, room: w.r.vanilla.limits[l.key], exact: !w.d };
        // the static probes ran into the functions/types limit first: the measured figure is a lower bound, the
        // static initializers add up well, so the sum is shown for them
        if (l.key === "static_initializers" && w.r.full.limits.statics_blocked) l.whole = null;
        l.blocked = l.key === "static_initializers" && !!w.r.full.limits.statics_blocked;
        l.viaInt = l.key === "static_initializers" && w.r.full.limits.statics_int > 0;
      }
    } else for (const l of LIMITS) { l.whole = null; l.blocked = false; l.viaInt = false; }
    for (const l of LIMITS) meters.append(meter(l, vanilla[l.key], measured, color, ok));
    target.append(note);
    if (wnote) target.append(wnote);
    else {
      // without a measurement of the whole modset the bars are a sum, and the sum overstates: say so before the bars
      const est = el("div", "bg-estimate");
      const p = el("p", "");
      p.append(el("strong", "", "Estimate. "), "The bars add up each mod's share from the community data. The server most likely uses ",
        "less room than shown: code that several mods share (generic types above all) counts once there, here once per mod. ",
        "For the exact figure, measure the modset as a whole and pick the ", el("code", "", "initcost.json"),
        " together with the log (see \"Exact room for your server\" below).");
      est.append(p);
      const lacking = rows.filter((r) => !r.values);
      if (lacking.length) {
        // mods without a measurement take room too, and are in no bar: this pulls the other way, and can be the larger part
        const q = el("p", "");
        q.append(el("strong", "", `${count(lacking.length, "mod", "mods")} of this modset ${lacking.length > 1 ? "are" : "is"} not in the community data. `),
          "They are not in the bars, so the room they take is missing from the sum: the real free room is smaller than shown ",
          `by what ${lacking.length > 1 ? "they take" : "it takes"}. The list is below; `, link(`${DATA}#help`, "measure and submit them"), ".");
        est.append(q);
      }
      target.append(est);
    }
    target.append(meters);

    const legend = el("ul", "bg-legend");
    for (const r of top) legend.append(legendItem(`s${color.get(r.mod.guid)}`, r.mod.name));
    if (measured.length > top.length) legend.append(legendItem("other", count(measured.length - top.length, "other measured mod", "other measured mods")));
    legend.append(legendItem("free", "free"));
    target.append(legend);

    const missing = rows.filter((r) => !r.values);
    const other = rows.filter((r) => r.values && !r.exact && r.mod.version);
    const unknown = rows.filter((r) => r.values && !r.mod.version);
    const notes = el("div", "ic-muted ic-small bg-notes");
    const p1 = el("p", "", `${count(measured.length, "mod", "mods")} of ${fmt(rows.length)} found in the community data.`);
    if (missing.length && w && !w.d) {
      p1.append(` ${count(missing.length, "mod is", "mods are")} not in the community data, so not in the colored parts; the measured room includes ${missing.length > 1 ? "them" : "it"}.`);
    } else if (missing.length) {
      p1.append(` ${count(missing.length, "mod is", "mods are")} not measured yet and not in the bars, so the free room is less than shown. `,
        link(`${DATA}#help`, "Measure and submit them"), " (muninn initcost -alone -limits -skip-known).");
    }
    notes.append(p1);
    // mods without values, and mods measured only in another version: request exactly the versions of this server
    const want = rows.filter((r) => !r.values || (!r.exact && r.mod.version)).map((r) => ({ guid: r.mod.guid, version: r.mod.version || "", name: r.mod.name }));
    if (want.length && typeof RavensMeasure !== "undefined") {
      const ask = el("p", "");
      ask.append(RavensMeasure.requestButton(want, `Have GitHub measure ${count(want.length, "version", "versions")}`),
        " ", el("span", "", `the ${want.length > 1 ? "versions" : "version"} of this server the data lacks; you submit the filled-in request with your GitHub account.`));
      notes.append(ask);
    }
    if (other.length) notes.append(el("p", "", `${count(other.length, "mod uses", "mods use")} the values of another version of that mod (marked ≈ in the table).`));
    if (unknown.length) notes.append(el("p", "", `The log does not name the versions of ${count(unknown.length, "mod", "mods")}, so the newest measured version is used (marked ≈). Pick the server's mod folder above for the exact versions.`));
    if (!w) notes.append(el("p", "", "The bars add up each mod's own share (what it adds to the mods it needs); a mod with a negative share replaces vanilla scripts and frees room. The sum is an estimate: for functions and generic types it comes out too high (shared generic types count once on the server; with 146 mods by about 200), static initializers add up closely. For the exact room run muninn initcost -whole -limits on the modset and pick its initcost.json together with the log."));
    target.append(notes);
    if (!w) target.append(explainWhole(rows.length));
    target.append(table(rows, color));
  }

  // explainWhole: why and how to measure the modset as a whole, shown while the page only adds up.
  function explainWhole(n) {
    const box = el("details", "bg-explain");
    box.open = n >= 40; // a large modset is where the sum is furthest off
    box.append(el("summary", "", "Exact room for your server: measure the modset as a whole"));
    const add = (t) => { const p = el("p", "", ""); p.append(...t); box.append(p); return p; };
    add(["The bars above add up what each mod takes on its own. That shows which mods are heavy, but for functions and generic ",
      "types the sum comes out too high: mods that use the same generic types count them each, the server creates them once. ",
      "On a server with 146 mods the sum was 4,749 of 4,557, measured as a whole the mods took 4,556: 1 left, not \"192 over\". ",
      "Static initializers add up closely."]);
    add(["For the real reserve, measure your modset in one piece on any machine with the dedicated server ",
      "(the game without mods and your full modset, 15 to 30 minutes, no start per mod):"]);
    box.append(el("pre", "", "muninn initcost -config config.json -whole -limits -runs 1"));
    add(["Then pick its ", el("code", "", "initcost.json"), " together with this ", el("code", "", "console.log"),
      ". This tab then shows the measured free room: whether the next mod fits, before you install it."]);
    add(["Nothing to keep track of: the file names the measured mods, their versions and the game version, and the page ",
      "compares them with the mods in the log. A few mods more or fewer are estimated from the measurement and named; a new ",
      "game version or mod updates ask for a new measurement. It stays on your computer: a whole modset fits only your ",
      "server, so it is not part of the community data. ", link(WHOLE, "More in the admin guide")]);
    return box;
  }

  function legendItem(cls, text) {
    const li = el("li");
    li.append(el("span", `bg-swatch bg-${cls}`), text);
    return li;
  }

  // meter: one limit as a bar, vanilla's room split into the colored mods, the other mods and what is free.
  function meter(l, room, measured, color, ok) {
    const box = el("div", "ic-meter");
    box.append(el("h3", "", l.title), el("p", "ic-muted", l.explain));
    const over = el("p", "ic-muted ic-small bg-over");
    over.append(l.over, " ", el("code", "", l.error), ". ", l.after);
    box.append(over);
    const take = measured.map((r) => ({ r, v: r.values[l.key] || 0 }));
    let sum = take.reduce((a, t) => a + t.v, 0);
    let free = room - sum;
    let scaled = 1;
    const line = el("p", "ic-figure");
    if (l.whole) {
      // measured: the server's own count; the mods' shares only split what the modset takes
      room = l.whole.room;
      free = l.whole.free;
      const pos = take.reduce((a, t) => a + Math.max(0, t.v), 0);
      if (pos > 0) scaled = Math.max(0, room - free) / pos;
      line.append(el("strong", "", fmt(free)), ` free of ${fmt(room)} that the game leaves, ${l.whole.exact ? "measured" : "estimated from the measurement"}; the mods take ${fmt(room - free)} (${Math.round((100 * (room - free)) / room)} %)`);
    } else if (free < 0 && ok) {
      line.append(el("strong", "", "under the limit"), ` (this server started), although the shares add up to ${fmt(sum)} of ${fmt(room)}`);
    } else {
      line.append(el("strong", "", `≈ ${fmt(free)}`), ` free of ${fmt(room)} that the game leaves, added up; the measured mods take ${fmt(sum)} (${Math.round((100 * sum) / room)} %)`);
    }
    box.append(line);
    const bar = el("div", "bg-bar");
    bar.setAttribute("role", "img");
    if (l.whole) sum = room - free;
    bar.setAttribute("aria-label", `${l.title}: mods take ${fmt(sum)} of ${fmt(room)}, ${fmt(free)} free`);
    const scale = Math.max(room, scaled * take.reduce((a, t) => a + Math.max(0, t.v), 0));
    let other = 0;
    for (const t of take.filter((t) => t.v > 0).sort((a, b) => b.v - a.v)) {
      const c = color.get(t.r.mod.guid);
      if (!c) { other += t.v; continue; }
      bar.append(segment(`bg-s${c}`, (100 * scaled * t.v) / scale, `${t.r.mod.name}: own share ${fmt(t.v)} (${pct(t.v, room)})`));
    }
    if (other) bar.append(segment("bg-other", (100 * scaled * other) / scale, `other measured mods: own shares ${fmt(other)} (${pct(other, room)})`));
    if (free > 0) bar.append(segment("bg-free", (100 * free) / scale, `free: ${fmt(free)} (${pct(free, room)})`));
    box.append(bar);
    if (l.blocked) {
      box.append(el("p", "ic-muted ic-small", "Added up, not measured: in the measurement the functions/types limit ran out " +
        "before this one (every static variable takes room there too), so it could not be measured to its end. Static " +
        "initializers add up closely, so the sum is shown."));
    } else if (l.whole) {
      if (l.viaInt) box.append(el("p", "ic-muted ic-small", "Measured with plain int statics and converted: the usual probes " +
        "(static ref arrays) ran into the functions/types limit first, because every static ref object takes room there too."));
      if (free < 0) box.append(el("p", "ic-bad", `${fmt(-free)} over the limit.`));
      else if (free < room * 0.02) box.append(el("p", "ic-bad", `Almost full: a mod update or a new mod that adds ${free < 10 ? "a few" : "some"} ${l.key === "functions_types" ? "functions or generic types" : "static initializers"} can stop this server from starting (${l.error}).`));
      if (Math.abs(scaled - 1) >= 0.005) box.append(el("p", "ic-muted ic-small", `The colored parts are the mods' own shares, scaled to ${Math.round(100 * scaled)} % so they fill what the modset takes as a whole (mods count shared generic types each, the server once).`));
    } else if (free < 0 && ok) {
      box.append(el("p", "ic-muted ic-small", "The sum is too high: mods that use the same generic types or share code count them each in their own share, " +
        "the server only once. This modset is close to the limit; measure it as a whole (muninn initcost -whole -limits) and pick its initcost.json with the log for the exact room."));
    } else if (free < 0) {
      box.append(el("p", "ic-bad", `By this sum the modset is ${fmt(-free)} over the limit. The sum is a little high (shared generic types count once on the server); measure the modset as a whole (muninn initcost -whole -limits) to be sure.`));
    }
    return box;
  }

  const names = (ms) => {
    const n = ms.map((m) => m.name || m.guid);
    return n.length > 5 ? `${n.slice(0, 5).join(", ")} and ${n.length - 5} more` : n.join(", ");
  };

  const pct = (v, room) => `${((100 * v) / room).toFixed(1)} %`;

  function segment(cls, width, tip) {
    const s = el("span", `bg-seg ${cls}`);
    s.style.width = `${width}%`;
    s.title = tip;
    return s;
  }

  function table(rows, color) {
    const wrap = el("details", "bg-all");
    wrap.append(el("summary", "", `All ${fmt(rows.length)} mods`));
    const box = el("div", "ic-table-wrap");
    const t = el("table", "ic-table");
    const head = el("tr");
    for (const [h, num] of [["Mod", false], ["Version", false], ["Functions/types", true], ["Static init.", true], ["Data", false]]) head.append(el("th", num ? "num" : "", h));
    const thead = el("thead");
    thead.append(head);
    const body = el("tbody");
    const sorted = [...rows].sort((a, b) => (b.values ? b.values.functions_types : -1e9) - (a.values ? a.values.functions_types : -1e9) || a.mod.name.localeCompare(b.mod.name));
    for (const r of sorted) {
      const tr = el("tr");
      const name = el("td", "ic-name");
      const c = color.get(r.mod.guid);
      if (c) name.append(el("span", `bg-swatch bg-s${c}`));
      name.append(link(`https://reforger.armaplatform.com/workshop/${r.mod.guid}`, r.mod.name));
      tr.append(name, el("td", "", r.mod.version || "–"));
      for (const k of ["functions_types", "static_initializers"]) tr.append(el("td", "num", r.values ? (r.exact ? "" : "≈ ") + fmt(r.values[k]) : "–"));
      tr.append(el("td", "ic-muted", !r.values ? "not measured" : r.exact ? r.entry.status : `${r.entry.status}, values of ${r.entry.mod_version}`));
      body.append(tr);
    }
    t.append(thead, body);
    box.append(t);
    wrap.append(box);
    return wrap;
  }

  return { render };
})();
