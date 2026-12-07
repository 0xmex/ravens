// Muninn web page: the view of an initcost.json (muninn initcost). Plain JavaScript, no WebAssembly: the file is read
// in the browser and shown as a summary of the script limits and a table per mod. Nothing is uploaded.
"use strict";

const RavensInitcost = (() => {
  const el = (tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  };
  const fmt = (n, digits = 0) =>
    n === undefined || n === null ? "–" : Number(n).toLocaleString("en-US", { maximumFractionDigits: digits });
  const signed = (n, digits = 0) => (n > 0 ? "+" : "") + fmt(n, digits);

  // check returns an error text when data is not an initcost.json Muninn can show.
  function check(data) {
    if (!data || data.kind !== "initcost") return "not an initcost.json (muninn initcost)";
    if (data.schema !== 1) return `initcost.json schema ${data.schema}: this page shows schema 1, update the page`;
    if (!Array.isArray(data.mods)) return "initcost.json without mods";
    return "";
  }

  // meter: the room vanilla leaves, split into what the mods take and what is free.
  function meter(title, explain, free, vanilla) {
    const box = el("div", "ic-meter");
    box.append(el("h3", "", title), el("p", "ic-muted", explain));
    if (free === undefined) {
      box.append(el("p", "ic-muted", "not measured (run muninn initcost with -limits)"));
      return box;
    }
    if (free < 0) {
      box.append(el("p", "ic-bad", "The full modset is over this limit already: it does not start."));
      return box;
    }
    const used = vanilla ? vanilla - free : undefined;
    const line = el("p", "ic-figure");
    if (vanilla) {
      const pct = (100 * used) / vanilla;
      line.append(el("strong", "", fmt(free)), ` free of ${fmt(vanilla)} that vanilla leaves; the mods take ${signed(used)} (${fmt(pct)} %)`);
      const bar = el("div", "ic-bar");
      const take = el("span", "ic-bar-used");
      take.style.width = `${Math.max(0, Math.min(100, pct))}%`;
      take.title = `the mods: ${signed(used)}`;
      bar.append(take);
      box.append(line, bar);
    } else {
      line.append(el("strong", "", fmt(free)), " free (the start without mods was not measured)");
      box.append(line);
    }
    return box;
  }

  function render(target, data, name) {
    target.textContent = "";
    const err = check(data);
    if (err) {
      target.append(el("p", "ic-bad", `${name}: ${err}`));
      return;
    }
    const head = el("div", "ic-head");
    const whole = data.mode === "whole";
    head.append(el("h2", "", whole ? "Modset measured as a whole" : "Init cost per mod"));
    const facts = [
      data.game_version && `game ${data.game_version}`,
      data.engine_build && `engine ${data.engine_build}`,
      data.platform && `server ${data.platform}`,
      data.date && `measured ${data.date}`,
      `${(whole && data.modset ? data.modset : data.mods).length} mods`,
      `muninn ${data.version}`,
    ].filter(Boolean);
    head.append(el("p", "ic-muted", facts.join(" · ")));
    target.append(head);

    const vl = (data.vanilla && data.vanilla.limits) || {};
    const fl = (data.full && data.full.limits) || {};
    const meters = el("div", "ic-meters");
    const tExplain = "Exceeded: the server crashes in #InitGlobals after the scripts compiled.";
    const sExplain = "Exceeded: \"Too many instructions per function\", the scripts do not compile.";
    if (data.mode === "alone") {
      meters.append(estimate("Functions and generic types", tExplain, data, "functions_types", vl.functions_types),
        estimate("Static initializers", sExplain, data, "static_initializers", vl.static_initializers));
    } else {
      meters.append(meter("Functions and generic types", tExplain, fl.functions_types, vl.functions_types),
        meter("Static initializers", sExplain, fl.static_initializers, vl.static_initializers));
    }
    if (fl.statics_int > 0) {
      target.append(el("p", "ic-muted", `Static initializers measured with plain int statics (${fmt(fl.statics_int)} of ${fmt(fl.vanilla_statics_int)} free) and converted: ` +
        "the usual probes ran into the functions/types limit first (every static ref object takes room there too)."));
    } else if (fl.statics_blocked) {
      target.append(el("p", "ic-bad", "Static initializers: not measured to their end, the functions/types limit ran out first; the figure is a lower bound."));
    }
    target.append(meters);

    if (data.mode === "alone" && data.vanilla) {
      const v = data.vanilla;
      target.append(el("p", "ic-muted",
        `Each mod measured alone, with only the mods it needs, against a start without mods (${fmt(v.script_files)} files, ` +
        `compile ${fmt(v.compile_ms)} ms, world load ${fmt(v.world_load_ms)} ms).`));
    } else if (data.full) {
      const f = data.full;
      const v = data.vanilla;
      const p = el("p", "ic-muted");
      p.textContent =
        `Full modset: ${fmt(f.script_files)} script files, ${fmt(f.classes)} classes, ${fmt(f.static_kb)} K static memory, ` +
        `compile ${fmt(f.compile_ms)} ms, world load ${fmt(f.world_load_ms)} ms` +
        (v ? ` (without mods: ${fmt(v.script_files)} files, compile ${fmt(v.compile_ms)} ms, world load ${fmt(v.world_load_ms)} ms)` : "") +
        ".";
      target.append(p);
    }
    if (whole) {
      // -whole measures no mod on its own: list the measured modset, and say where the split per mod is shown
      const hint = el("p", "ic-whole-hint");
      hint.append("This measurement has no values per mod: it is the exact room your modset leaves. Pick it together with " +
        "the server's console.log (or add the log now with the buttons above); the Script budget tab of that session then " +
        "shows this measured room and splits it into the mods with the community data.");
      target.append(hint, modsetTable(data.modset || []));
      return;
    }
    target.append(table(data));
    const note = el("p", "ic-muted");
    note.textContent = (data.mode === "alone"
      ? "Own is what the mod adds to the mods it needs (the start with them against the start with only them); with " +
        "needs is the mod with the mods it needs against no mods. These values do not depend on the rest of a modset " +
        "and are the ones the community data collects; add up the own shares to estimate a modset. The limits are counted in "
      : "Each row is what leaving the mod out saves, together with the mods that need it. The limits are counted in ") +
      "probe declarations, a full bar being all the room vanilla leaves; a negative share (green) means the mod frees " +
      "room (it replaces vanilla scripts). Times depend on " +
      "the machine (compile and load in ms); grey ones are within the noise of repeated starts. Static K is the script " +
      "module's static memory. Units and method: see the admin guide.";
    target.append(note);
  }

  function modsetTable(modset) {
    const wrap = el("details", "bg-all");
    wrap.open = true;
    wrap.append(el("summary", "", `The ${fmt(modset.length)} mods measured`));
    const box = el("div", "ic-table-wrap");
    const t = el("table", "ic-table");
    const head = el("tr");
    for (const h of ["Mod", "Version", "GUID"]) head.append(el("th", "", h));
    const thead = el("thead");
    thead.append(head);
    const body = el("tbody");
    for (const m of [...modset].sort((a, b) => (a.name || a.guid).localeCompare(b.name || b.guid))) {
      const tr = el("tr");
      tr.append(el("td", "ic-name", m.name || m.guid), el("td", "", m.version || "–"), el("td", "ic-muted", m.guid));
      body.append(tr);
    }
    t.append(thead, body);
    box.append(t);
    wrap.append(box);
    return wrap;
  }

  const columns = [
    { key: "name", label: "Mod", num: false },
    { key: "types", label: "Functions/types", num: true, bar: true, tip: "share of the limit for functions and generic types, in probe declarations" },
    { key: "statics", label: "Static init.", num: true, bar: true, tip: "share of the limit for static initializers, in probe declarations" },
    { key: "script_files", label: "Files", num: true, tip: "script files" },
    { key: "classes", label: "Classes", num: true, tip: "script classes" },
    { key: "static_kb", label: "Static K", num: true, tip: "static memory of the script module, in KB" },
    { key: "compile_ms", label: "Compile", num: true, noise: "compile_ms", tip: "script compile time, in ms" },
    { key: "world_load_ms", label: "Load", num: true, noise: "world_load_ms", tip: "world load time, in ms" },
  ];

  // estimate: with -alone the full modset's room is not measured; the own shares of the mods add up to an estimate.
  function estimate(title, explain, data, key, vanilla) {
    const box = el("div", "ic-meter");
    box.append(el("h3", "", title), el("p", "ic-muted", explain));
    if (vanilla === undefined) {
      box.append(el("p", "ic-muted", "not measured (run muninn initcost with -limits)"));
      return box;
    }
    const measured = data.mods.filter((m) => !m.not_measured && m.limits);
    const own = measured.map((m) => ownOf(m, key)).filter((v) => v !== undefined);
    const sum = own.reduce((a, b) => a + b, 0);
    const line = el("p", "ic-figure");
    line.append(`Vanilla leaves ${fmt(vanilla)}. The own shares of the measured mods add up to `,
      el("strong", "", signed(sum)), `, which leaves about ${fmt(vanilla - sum)} for this modset.`);
    box.append(line);
    const notes = ["An estimate: mods that use the same generic types pay for them once, so the sum is a little high; measure without -alone for the exact room."];
    if (own.length < measured.length) notes.unshift(`${count(measured.length - own.length, "mod has", "mods have")} no own share and ${measured.length - own.length === 1 ? "is" : "are"} not counted.`);
    const skipped = data.mods.length - measured.length;
    if (skipped) notes.unshift(`${count(skipped, "mod was", "mods were")} not measured and ${skipped === 1 ? "is" : "are"} not counted.`);
    box.append(el("p", "ic-muted ic-small", notes.join(" ")));
    if (vanilla - sum < 0) box.append(el("p", "ic-bad", "By this estimate the modset is over the limit."));
    return box;
  }

  const count = (n, one, many) => `${fmt(n)} ${n === 1 ? one : many}`;

  // ownOf is a mod's own share of one limit in a measurement with -alone, undefined when not measured
  function ownOf(m, key) {
    if (m.own && m.own.limits) return m.own.limits[key];
    if (!(m.needs && m.needs.length) && m.limits) return m.limits[key];
    return undefined;
  }

  function table(data) {
    const byGUID = new Map(data.mods.map((m) => [m.guid, m]));
    const vl = (data.vanilla && data.vanilla.limits) || {};
    const rows = data.mods.map((m) => ({
      ...m,
      types: m.limits ? m.limits.functions_types : undefined,
      statics: m.limits ? m.limits.static_initializers : undefined,
      // mode alone: what the mod adds to the mods it needs (a mod that needs nothing: its share)
      typesOwn: ownOf(m, "functions_types"),
      staticsOwn: ownOf(m, "static_initializers"),
    }));
    const alone = data.mode === "alone";
    const cols = alone ? [columns[0],
      { key: "typesOwn", label: "Functions/types own", num: true, bar: true, of: "types", tip: "what the mod adds to the mods it needs, in probe declarations" },
      { key: "types", label: "with needs", num: true, bar: true, tip: "the mod with the mods it needs, against no mods" },
      { key: "staticsOwn", label: "Static init. own", num: true, bar: true, of: "statics", tip: "what the mod adds to the mods it needs, in probe declarations" },
      { key: "statics", label: "with needs", num: true, bar: true, tip: "the mod with the mods it needs, against no mods" },
      ...columns.slice(3)] : columns;
    const max = {
      types: Math.max(1, ...rows.map((r) => Math.abs(r.types || 0))),
      statics: Math.max(1, ...rows.map((r) => Math.abs(r.statics || 0))),
    };
    const of = { types: vl.functions_types, statics: vl.static_initializers };
    let sortKey = rows.some((r) => r.types !== undefined) ? (alone ? "typesOwn" : "types") : "static_kb";
    let desc = true;

    const wrap = el("div", "ic-table-wrap");
    const t = el("table", "ic-table");
    const thead = el("thead");
    const tbody = el("tbody");
    t.append(thead, tbody);
    wrap.append(t);

    const draw = () => {
      thead.textContent = "";
      const tr = el("tr");
      for (const c of cols) {
        const th = el("th", c.num ? "num" : "");
        const b = el("button", "ic-sort", c.label + (c.key === sortKey ? (desc ? " ▾" : " ▴") : ""));
        b.type = "button";
        b.addEventListener("click", () => {
          desc = c.key === sortKey ? !desc : c.num;
          sortKey = c.key;
          draw();
        });
        if (c.tip) b.title = c.tip;
        th.setAttribute("aria-sort", c.key === sortKey ? (desc ? "descending" : "ascending") : "none");
        th.append(b);
        tr.append(th);
      }
      thead.append(tr);
      const sorted = [...rows].sort((a, b) => {
        const x = a[sortKey], y = b[sortKey];
        if (x === undefined && y === undefined) return 0;
        if (x === undefined) return 1;
        if (y === undefined) return -1;
        const d = typeof x === "string" ? x.localeCompare(y) : x - y;
        return desc ? -d : d;
      });
      tbody.textContent = "";
      for (const r of sorted) {
        const row = el("tr");
        const name = el("td", "ic-name");
        name.append(el("span", "", r.name || r.guid));
        if (r.version) name.append(el("span", "ic-muted", ` ${r.version}`));
        if (r.with && r.with.length) {
          name.append(el("div", "ic-muted ic-small", "with " + r.with.map((g) => (byGUID.get(g) || { name: g }).name).join(", ")));
        }
        if (r.needs && r.needs.length) {
          name.append(el("div", "ic-muted ic-small", "with " + r.needs.map((d) => d.name || d.guid).join(", ")));
        }
        if (r.on_fallback) name.append(el("div", "ic-muted ic-small", "measured on the fallback scenario"));
        name.title = r.guid;
        row.append(name);
        if (r.not_measured) {
          const td = el("td", "ic-muted", "not measured: " + r.not_measured);
          td.colSpan = cols.length - 1;
          row.append(td);
          tbody.append(row);
          continue;
        }
        for (const c of cols.slice(1)) {
          const v = r[c.key];
          const td = el("td", "num");
          if (v === undefined) {
            td.textContent = "–";
          } else if (c.bar) {
            const cell = el("div", "ic-cell");
            // the bar's full length is the room vanilla leaves (else the column's largest share)
            const k = c.of || c.key;
            const scale = of[k] || max[k];
            const track = el("span", "ic-track");
            if (v !== 0) {
              const bar = el("span", v < 0 ? "ic-minibar neg" : "ic-minibar");
              bar.style.width = `${Math.min(100, (100 * Math.abs(v)) / scale)}%`;
              track.append(bar);
            }
            const pct = of[k] && v !== 0 ? ` (${fmt((100 * v) / of[k], 1)} %)` : "";
            cell.append(track, el("span", "ic-val", signed(v) + pct));
            td.append(cell);
          } else {
            td.textContent = signed(v);
            const n = c.noise && data.noise && data.noise[c.noise];
            if (n && v >= n[0] && v <= n[1]) {
              td.classList.add("ic-noise");
              td.title = `within the noise (${fmt(n[0])} to ${fmt(n[1])})`;
            }
          }
          row.append(td);
        }
        tbody.append(row);
      }
    };
    draw();
    return wrap;
  }

  return { render, check };
})();
