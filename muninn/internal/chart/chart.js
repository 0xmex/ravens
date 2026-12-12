// Ravens charts: draws Muninn's timeline (report.Timeline) as stacked charts on one time axis, with an event lane,
// event filters, a crosshair over all charts, zoom by dragging, and an event table. Used by the web page and by
// chart.html (muninn -chart). No libraries, no network; all text goes in with textContent.
"use strict";
(function (global) {
  const SVGNS = "http://www.w3.org/2000/svg";
  const HEIGHTS = [["small", 130], ["medium", 200], ["large", 300]]; // plot height per chart, chosen above the charts
  const LANE_ROW = 16; // height of one event row
  const PAD_L = 132; // room for the y axis labels and the event lane names
  const PAD_R = 16;
  const MAX_ROWS = 300; // event table rows
  const MAX_LINES = 150; // event lines drawn across the charts; more would hide the data

  // Colour slot (1-8, CSS --s1..--s8) per series and event kind: fixed, so a colour always means the same thing.
  const SLOT = {
    fps: 1, cx_fps: 2, hgn_fps: 3,
    frame_max: 1, frame_avg: 2, hgn_worst: 3,
    players: 1, cx_players: 2,
    ai: 1, ai_char: 2, vehicles: 3,
    entities: 1, cx_entities: 2, hgn_entities: 3,
    ev_spawn: 1, ev_left: 2, ev_pspawn: 3, ev_edit: 7, ev_join: 6, ev_death: 8,
    msg_warning: 4, msg_exception: 7, msg_error: 8,
    memory: 1,
    loss_worst: 1, loss_mean: 2, loss_clients: 3,
    together_lag: 1, together_loss: 2,
    // client FPS: one colour per pseudonym in report order, the shared line of the rest last
    client_A: 1, client_B: 2, client_C: 3, client_D: 4, client_E: 5, client_F: 6, client_G: 7, client_other: 8,
  };
  // A series' colour slot: fixed per id; a connection's round trip line (rtt_c<n>) by its index, so it keeps its colour.
  // A player's line beyond G (client_H, client_AB, ...) by the letters of the pseudonym; a platform group by its index.
  function slot(id) {
    if (SLOT[id]) return SLOT[id];
    if (/^rtt_c(\d+)$/.test(id)) return (Number(id.slice(5)) % 8) + 1;
    if (/^client_[A-Z]+$/.test(id)) {
      let n = 0;
      for (const ch of id.slice(7)) n = n * 26 + (ch.charCodeAt(0) - 64);
      return ((n - 1) % 8) + 1;
    }
    if (/^grp_(\d+)$/.test(id)) return (Number(id.slice(4)) % 8) + 1;
    return 1;
  }
  // groupSeries folds the lines of each group into one: per minute the median of its players.
  function groupSeries(series, groups) {
    return groups.map((g, i) => {
      const members = series.filter((s) => s.group === g);
      const byMin = new Map();
      for (const s of members) for (const p of s.points) {
        const m = Math.floor(p[0] / 60000) * 60000;
        if (!byMin.has(m)) byMin.set(m, []);
        byMin.get(m).push(p[1]);
      }
      const points = [...byMin.entries()].sort((a, b) => a[0] - b[0]).map(([m, vs]) => {
        vs.sort((a, b) => a - b);
        const mid = vs.length >> 1;
        return [m + 30000, vs.length % 2 ? vs[mid] : (vs[mid - 1] + vs[mid]) / 2];
      });
      const n = members.length;
      return { id: `grp_${i}`, chart: members[0] ? members[0].chart : "", label: `${g}: median of ${n} ${n === 1 ? "player" : "players"}`,
        points, gap: gapOf(points) };
    });
  }
  const MANY = 8; // from this many series a panel lists them compactly and the tooltip shows the highest only
  const KINDS = [
    ["hitch", "Huginn hitch", 8],
    ["alert", "CryneX alert", 2],
    ["budget", "over budget", 4],
    ["exception", "script exceptions", 7],
    ["error", "errors", 8],
    ["warning", "warnings", 4],
    ["spawn", "spawns", 1],
    ["death", "deaths", 8],
    ["edit", "editable entities", 7],
    ["pspawn", "player spawns", 3],
    ["join", "joins", 6],
    ["left", "leaves", 2],
    ["client", "client stutter", 5],
    ["netwide", "players lagging at once", 3],
    ["disc_timeout", "connection timed out", 8],
    ["disc_server", "ended by the server (kick, ban, error)", 2],
    ["disc_left", "player left", 9],
  ];
  const KIND = Object.fromEntries(KINDS.map(([id, label, slot]) => [id, { label, slot }]));

  function el(tag, cls, text) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  }
  function svg(tag, attrs, cls) {
    const e = document.createElementNS(SVGNS, tag);
    for (const k in attrs) e.setAttribute(k, attrs[k]);
    if (cls) e.setAttribute("class", cls);
    return e;
  }

  // Times are the server's clock stored as UTC milliseconds: format them with the UTC getters.
  const p2 = (n) => String(n).padStart(2, "0");
  function clock(t, withDate, withSec) {
    const d = new Date(t);
    let s = `${p2(d.getUTCHours())}:${p2(d.getUTCMinutes())}`;
    if (withSec) s += `:${p2(d.getUTCSeconds())}`;
    if (withDate) s = `${d.getUTCFullYear()}-${p2(d.getUTCMonth() + 1)}-${p2(d.getUTCDate())} ${s}`;
    return s;
  }
  function num(v) {
    if (v === null || v === undefined || Number.isNaN(v)) return "–";
    const a = Math.abs(v);
    if (a >= 10000) return Math.round(v).toLocaleString("en-US");
    if (a >= 100) return String(Math.round(v));
    return String(Math.round(v * 10) / 10);
  }
  function tickLabel(v, top) {
    if (v === 0) return "0";
    if (top >= 10000) return v % 1000 === 0 ? `${v / 1000}K` : `${(v / 1000).toFixed(1)}K`;
    return String(Math.round(v * 100) / 100);
  }
  // niceTicks returns about n round tick values from 0 to at least max.
  function niceTicks(max, n) {
    if (!(max > 0)) max = 1;
    const raw = max / n;
    const mag = Math.pow(10, Math.floor(Math.log10(raw)));
    const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw);
    const top = Math.ceil(max / step) * step;
    const out = [];
    for (let v = 0; v <= top + step / 2; v += step) out.push(Math.round(v * 1e6) / 1e6);
    return out;
  }
  function timeTicks(t0, t1, width) {
    const steps = [1, 2, 5, 10, 15, 30, 60, 120, 180, 360, 720, 1440].map((m) => m * 60000);
    const want = Math.max(2, Math.floor(width / 90));
    const step = steps.find((s) => (t1 - t0) / s <= want) || steps[steps.length - 1];
    const out = [];
    for (let t = Math.ceil(t0 / step) * step; t <= t1; t += step) out.push(t);
    return out;
  }
  // valueAt returns the series value at time t: the nearest point within maxGap, else null.
  function valueAt(points, t, maxGap) {
    let lo = 0, hi = points.length - 1;
    if (hi < 0) return null;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (points[mid][0] < t) lo = mid + 1; else hi = mid;
    }
    let best = lo;
    if (lo > 0 && Math.abs(points[lo - 1][0] - t) < Math.abs(points[lo][0] - t)) best = lo - 1;
    return Math.abs(points[best][0] - t) <= maxGap ? points[best][1] : null;
  }
  // gapOf is three times the median distance between points: farther apart, the line breaks.
  function gapOf(points) {
    const d = [];
    for (let i = 1; i < points.length; i++) d.push(points[i][0] - points[i - 1][0]);
    if (d.length === 0) return 60000;
    d.sort((a, b) => a - b);
    return Math.max(d[d.length >> 1] * 3, 1000);
  }

  let clipSeq = 0; // ids of the clip paths, unique on the page

  // Impact on players (timeline.impact): coloured background of some charts, by level. Two colour schemes, the
  // reader picks one (kept in localStorage): red to green, and one hue getting stronger for red-green weakness.
  const SCHEMES = [["rg", "red – green"], ["cb", "colour-blind safe"]];
  const SCHEME_KEY = "ravens-impact-colours";
  function savedScheme(fallback) {
    try {
      const v = global.localStorage && global.localStorage.getItem(SCHEME_KEY);
      if (SCHEMES.some(([id]) => id === v)) return v;
    } catch (e) { /* storage may be blocked (file://, privacy settings) */ }
    return fallback;
  }
  // spanAt returns the impact span at time t, or null.
  function spanAt(spans, t) {
    let lo = 0, hi = spans.length - 1;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      if (spans[mid].e < t) lo = mid + 1;
      else if (spans[mid].s > t) hi = mid - 1;
      else return spans[mid];
    }
    return null;
  }

  function render(root, tl, opts) {
    opts = opts || {};
    root.textContent = "";
    root.classList.add("rv-chart");
    if (!tl || (!tl.series.length && !tl.events.length)) {
      root.append(el("p", "rv-empty", "No timeline: the log has no timestamps, or nothing with a time was found."));
      return;
    }
    const multiDay = new Date(tl.start).getUTCDate() !== new Date(tl.end).getUTCDate() || tl.end - tl.start > 86400000;
    const state = { t0: tl.start, t1: Math.max(tl.end, tl.start + 60000), kinds: new Set(), mod: "", minN: 0, lines: true,
      hidden: new Set(), h: 200, grouped: new Set(), offGroups: new Set(), scheme: savedScheme(opts.colors === "cb" ? "cb" : "rg") };
    const imp = tl.impact && tl.impact.spans && tl.impact.spans.length ? tl.impact : null;
    const impBands = new Set(imp ? imp.bands : []);
    for (const s of tl.series) s.gap = gapOf(s.points);
    const present = KINDS.filter(([id]) => tl.events.some((e) => e.kind === id));
    // Messages and minute counts are many: start with the rare, telling kinds on.
    for (const [id] of present) if (["hitch", "alert", "budget", "exception", "disc_timeout", "disc_server"].includes(id)) state.kinds.add(id);
    const mods = [...new Set(tl.events.map((e) => e.mod).filter(Boolean))].sort((a, b) => a.localeCompare(b));

    // Controls, one row above the charts.
    const controls = el("div", "rv-controls");
    const range = el("div", "rv-group");
    const rangeText = el("span", "rv-range");
    const reset = el("button", "rv-button", "Show all");
    reset.type = "button";
    reset.addEventListener("click", () => { state.t0 = tl.start; state.t1 = Math.max(tl.end, tl.start + 60000); draw(); });
    range.append(rangeText, reset);
    const kindBox = el("fieldset", "rv-group rv-kinds");
    kindBox.append(el("legend", "", "Events"));
    for (const [id, label] of present) {
      const lab = el("label", "rv-kind");
      const box = el("input");
      box.type = "checkbox";
      box.checked = state.kinds.has(id);
      box.addEventListener("change", () => { box.checked ? state.kinds.add(id) : state.kinds.delete(id); draw(); });
      const key = el("span", `rv-key k${KIND[id].slot}`);
      lab.append(box, key, document.createTextNode(label));
      kindBox.append(lab);
    }
    const filt = el("div", "rv-group");
    if (mods.length > 0) {
      const lab = el("label", "", "Mod ");
      const sel = el("select");
      sel.add(new Option("all mods", ""));
      for (const m of mods) sel.add(new Option(m, m));
      sel.addEventListener("change", () => { state.mod = sel.value; draw(); });
      lab.append(sel);
      filt.append(lab);
    }
    const minLab = el("label", "", "at least ");
    const minIn = el("input");
    minIn.type = "number"; minIn.min = "0"; minIn.value = "0"; minIn.className = "rv-num";
    minIn.title = "for minute counts (messages, spawns, deaths, ...): only minutes with at least this many";
    minIn.addEventListener("input", () => { state.minN = Math.max(0, Number(minIn.value) || 0); draw(); });
    minLab.append(minIn, document.createTextNode(" per minute"));
    const linesLab = el("label");
    const linesBox = el("input");
    linesBox.type = "checkbox"; linesBox.checked = true;
    linesBox.addEventListener("change", () => { state.lines = linesBox.checked; draw(); });
    linesLab.append(linesBox, document.createTextNode(" event lines in the charts"));
    const hLab = el("label", "", "chart height ");
    const hSel = el("select");
    for (const [name, px] of HEIGHTS) hSel.add(new Option(name, String(px), false, px === state.h));
    hSel.addEventListener("change", () => { state.h = Number(hSel.value); draw(); });
    hLab.append(hSel);
    filt.append(minLab, linesLab, hLab);
    if (imp) {
      const cLab = el("label", "", "impact colours ");
      const cSel = el("select");
      for (const [id, name] of SCHEMES) cSel.add(new Option(name, id, false, id === state.scheme));
      cSel.addEventListener("change", () => {
        state.scheme = cSel.value;
        try { global.localStorage && global.localStorage.setItem(SCHEME_KEY, state.scheme); } catch (e) { /* blocked */ }
        draw();
      });
      cLab.append(cSel);
      filt.append(cLab);
    }
    controls.append(range, filt, kindBox);
    root.append(controls);
    if (tl.notes) for (const n of tl.notes) root.append(el("p", "rv-note", n));
    root.append(el("p", "rv-hint", "Drag across a chart to zoom in; hover for the values of every chart at that time; click a line's name to hide or show it."));

    const stack = el("div", "rv-stack");
    root.append(stack);
    const tip = el("div", "rv-tip");
    tip.hidden = true;
    root.append(tip);
    const table = el("div", "rv-events");
    root.append(table);

    function shown() {
      return tl.events.filter((e) => state.kinds.has(e.kind) && (!state.mod || e.mod === state.mod) &&
        (!e.n || e.n >= state.minN) && e.t >= state.t0 && e.t <= state.t1);
    }

    let geo = null; // geometry of the last draw, for hover and zoom
    function draw() {
      stack.textContent = "";
      // the content width: the root's padding and the stack's border are not drawing room
      const cs = getComputedStyle(root);
      const inner = root.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight) - 2;
      const width = Math.max(320, inner || 800);
      const plotW = width - PAD_L - PAD_R;
      const x = (t) => PAD_L + ((t - state.t0) / (state.t1 - state.t0)) * plotW;
      rangeText.textContent = `${clock(state.t0, multiDay)} – ${clock(state.t1, multiDay)} (server time)`;
      reset.disabled = state.t0 === tl.start && state.t1 === Math.max(tl.end, tl.start + 60000);
      const evs = shown();
      const panels = [];

      // Event lane: one row per kind that is switched on.
      const laneKinds = present.filter(([id]) => state.kinds.has(id));
      if (laneKinds.length > 0) {
        const h = laneKinds.length * LANE_ROW + 8;
        const s = svg("svg", { width, height: h, role: "img", "aria-label": "events" }, "rv-svg");
        const maxN = {};
        for (const e of evs) maxN[e.kind] = Math.max(maxN[e.kind] || 0, e.n || 0);
        laneKinds.forEach(([id, label], i) => {
          const y = 4 + i * LANE_ROW;
          const t = svg("text", { x: PAD_L - 6, y: y + LANE_ROW - 4, "text-anchor": "end" }, "rv-axis");
          t.textContent = label;
          s.append(t);
          s.append(svg("line", { x1: PAD_L, x2: width - PAD_R, y1: y + LANE_ROW - 0.5, y2: y + LANE_ROW - 0.5 }, "rv-grid"));
          for (const e of evs) {
            if (e.kind !== id) continue;
            const frac = e.n && maxN[id] ? 0.35 + 0.65 * (e.n / maxN[id]) : 1;
            const hh = (LANE_ROW - 3) * frac;
            s.append(svg("rect", { x: x(e.t) - 1, y: y + LANE_ROW - 1 - hh, width: 2, height: hh, rx: 1 }, `rv-tick f${KIND[id].slot}`));
          }
        });
        stack.append(s);
        panels.push({ svg: s, top: 0, h, lane: true, kinds: laneKinds.map(([id]) => id) });
      }

      for (const c of tl.charts) {
        const raw = tl.series.filter((s) => s.chart === c.id);
        // lines with a group (players by platform): groups can be switched off, and folded into one line each
        const groups = [...new Set(raw.map((s) => s.group).filter(Boolean))];
        const grouped = groups.length > 0 && state.grouped.has(c.id);
        const inGroup = raw.filter((s) => !s.group || !state.offGroups.has(s.group));
        const all = grouped ? groupSeries(inGroup, groups.filter((g) => !state.offGroups.has(g))) : inGroup;
        const series = all.filter((s) => !state.hidden.has(s.id));
        const box = el("div", "rv-panel");
        const head = el("div", "rv-head");
        head.append(el("span", "rv-title", c.title), el("span", "rv-sub", `(${c.unit})`));
        if (groups.length > 0) {
          const gl = el("label", "rv-sub", "lines ");
          const gs = el("select");
          gs.add(new Option("each player", "", false, !grouped));
          gs.add(new Option("median per platform", "1", false, grouped));
          gs.addEventListener("change", () => { gs.value ? state.grouped.add(c.id) : state.grouped.delete(c.id); draw(); });
          gl.append(gs);
          head.append(gl);
          for (const g of groups) {
            const n = raw.filter((s) => s.group === g).length;
            const off = state.offGroups.has(g);
            const b = el("button", "rv-legend rv-toggle rv-platform" + (off ? " rv-off" : ""), `${g} (${n})`);
            b.type = "button";
            b.setAttribute("aria-pressed", String(!off));
            b.title = off ? "show this platform" : "hide this platform";
            b.addEventListener("click", () => { off ? state.offGroups.delete(g) : state.offGroups.add(g); draw(); });
            head.append(b);
          }
        }
        if (all.length > 1) {
          // every line can be hidden and shown again; with many lines also all at once
          if (all.length >= MANY) {
            head.append(el("span", "rv-sub", `${series.length} of ${all.length} lines; hover for the highest`));
            for (const [label, hide] of [["all", false], ["none", true]]) {
              const b = el("button", "rv-button rv-small", label);
              b.type = "button";
              b.addEventListener("click", () => { for (const s of all) hide ? state.hidden.add(s.id) : state.hidden.delete(s.id); draw(); });
              head.append(b);
            }
          }
          for (const s of all) {
            const item = el("button", "rv-legend rv-toggle" + (state.hidden.has(s.id) ? " rv-off" : ""));
            item.type = "button";
            item.setAttribute("aria-pressed", String(!state.hidden.has(s.id)));
            item.title = state.hidden.has(s.id) ? "show this line" : "hide this line";
            item.append(el("span", `rv-line k${slot(s.id)}`), document.createTextNode(s.label));
            item.addEventListener("click", () => { state.hidden.has(s.id) ? state.hidden.delete(s.id) : state.hidden.add(s.id); draw(); });
            head.append(item);
          }
        } else if (all.length === 1) {
          head.append(el("span", "rv-sub", all[0].label));
        }
        box.append(head);
        const banded = imp && impBands.has(c.id);
        if (banded) {
          // the legend of the background, on every chart that has it: readable without knowing the others
          const leg = el("div", "rv-implegend");
          leg.append(el("span", "rv-sub", "background: impact on players"));
          imp.levels.forEach((name, i) => {
            const it = el("span", "rv-legend");
            const sw = el("span", `rv-swatch rv-imp ${state.scheme} l${i}`);
            it.append(sw, document.createTextNode(name));
            leg.append(it);
          });
          const note = el("span", "rv-sub", imp.estimated ? "(estimated)" : "");
          note.title = imp.weight;
          leg.append(note);
          box.append(leg);
        }
        // A lone burst (a flood at shutdown, say) would flatten everything else: above four times the 99th
        // percentile the axis stops there and the cut values get a mark at the top.
        const vals = [];
        for (const s of series) {
          for (const p of s.points) if (p[0] >= state.t0 - s.gap && p[0] <= state.t1 + s.gap) vals.push(p[1]);
        }
        vals.sort((a, b) => a - b);
        let top = vals.length ? vals[vals.length - 1] : 0;
        let cut = false;
        const p99 = vals.length ? vals[Math.floor((vals.length - 1) * 0.99)] : 0;
        if (vals.length >= 20 && p99 > 0 && top > 4 * p99) { top = p99 * 1.5; cut = true; }
        const ticks = niceTicks(top, 3);
        const yTop = ticks[ticks.length - 1];
        const H = state.h;
        const y = (v) => 6 + H - (Math.min(v, yTop) / yTop) * H;
        const s = svg("svg", { width, height: H + 12, role: "img", "aria-label": c.title }, "rv-svg");
        for (const v of ticks) {
          s.append(svg("line", { x1: PAD_L, x2: width - PAD_R, y1: y(v), y2: y(v) }, v === 0 ? "rv-base" : "rv-grid"));
          const t = svg("text", { x: PAD_L - 6, y: y(v) + 4, "text-anchor": "end" }, "rv-axis");
          t.textContent = tickLabel(v, yTop);
          s.append(t);
        }
        if (cut) {
          head.append(el("span", "rv-note", `values above ${tickLabel(yTop, yTop)} are cut (▲), hover for them`));
        }
        // everything inside the plot is clipped to it, so a zoomed line does not run into the axis
        const clipId = `rv-clip-${++clipSeq}`;
        const defs = svg("defs", {});
        const clip = svg("clipPath", { id: clipId });
        clip.append(svg("rect", { x: PAD_L, y: 0, width: plotW, height: H + 12 }));
        defs.append(clip);
        s.append(defs);
        const plot = svg("g", { "clip-path": `url(#${clipId})` });
        s.append(plot);
        if (banded) {
          const hatchId = `rv-hatch-${clipSeq}`;
          const pat = svg("pattern", { id: hatchId, width: 6, height: 6, patternUnits: "userSpaceOnUse", patternTransform: "rotate(45)" });
          pat.append(svg("line", { x1: 0, y1: 0, x2: 0, y2: 6 }, "rv-hatchline"));
          defs.append(pat);
          for (const sp of imp.spans) {
            if (sp.e < state.t0 || sp.s > state.t1) continue;
            const x0 = x(Math.max(sp.s, state.t0)), x1 = x(Math.min(sp.e, state.t1));
            const w = Math.max(1, x1 - x0);
            plot.append(svg("rect", { x: x0, y: 6, width: w, height: H }, `rv-imp ${state.scheme} l${sp.level}`));
            if (sp.level === 3) plot.append(svg("rect", { x: x0, y: 6, width: w, height: H, fill: `url(#${hatchId})` }, "rv-hatch"));
          }
        }
        if (banded && c.unit === "ms") {
          // frame-time thresholds, labelled, where they fit on the axis
          // labels at the right end; one too close to the one above moves left of it
          let lastY = -1e9, lastX = width - PAD_R - 4;
          for (const ln of [...imp.lines].sort((p, q) => q.ms - p.ms)) {
            if (ln.ms > yTop) continue;
            plot.append(svg("line", { x1: PAD_L, x2: width - PAD_R, y1: y(ln.ms), y2: y(ln.ms) }, "rv-threshold"));
            const lx = y(ln.ms) - lastY < 13 ? lastX : width - PAD_R - 4;
            const t = svg("text", { x: lx, y: y(ln.ms) - 3, "text-anchor": "end" }, "rv-axis rv-threshlabel");
            t.textContent = ln.label;
            plot.append(t);
            lastY = y(ln.ms);
            lastX = lx - ln.label.length * 6.6 - 14;
          }
          const hidden = imp.lines.filter((ln) => ln.ms > yTop).map((ln) => ln.label);
          if (hidden.length) head.append(el("span", "rv-note", `above the axis: ${hidden.join(", ")}`));
        }
        if (state.lines && evs.length <= MAX_LINES) {
          for (const e of evs) plot.append(svg("line", { x1: x(e.t), x2: x(e.t), y1: 6, y2: 6 + H }, `rv-evline k${KIND[e.kind].slot}`));
        }
        for (const ser of series) {
          let d = "", prev = null;
          for (const p of ser.points) {
            if (p[0] < state.t0 - ser.gap || p[0] > state.t1 + ser.gap) { prev = null; continue; }
            const px = x(p[0]).toFixed(1), py = y(p[1]).toFixed(1);
            if (prev === null || p[0] - prev[0] > ser.gap) d += `M${px},${py}`;
            else if (ser.step) d += `H${px}V${py}`;
            else d += `L${px},${py}`;
            prev = p;
          }
          if (d) plot.append(svg("path", { d }, `rv-series k${slot(ser.id)}`));
          if (cut) {
            for (const p of ser.points) {
              if (p[1] <= yTop || p[0] < state.t0 || p[0] > state.t1) continue;
              const px = x(p[0]);
              plot.append(svg("path", { d: `M${px - 5},12L${px + 5},12L${px},4Z` }, `f${slot(ser.id)}`));
            }
          }
          // a single point would be invisible as a path
          if (ser.points.length === 1) {
            const p = ser.points[0];
            plot.append(svg("circle", { cx: x(p[0]), cy: y(p[1]), r: 4 }, `rv-dot f${slot(ser.id)}`));
          }
        }
        s.append(svg("rect", { x: PAD_L, y: 6, width: plotW, height: H }, "rv-hit"));
        box.append(s);
        stack.append(box);
        panels.push({ svg: s, chart: c, series, y, H });
      }

      // time axis
      const ax = svg("svg", { width, height: 22 }, "rv-svg");
      for (const t of timeTicks(state.t0, state.t1, plotW)) {
        ax.append(svg("line", { x1: x(t), x2: x(t), y1: 0, y2: 5 }, "rv-base"));
        const lab = svg("text", { x: x(t), y: 17, "text-anchor": "middle" }, "rv-axis");
        lab.textContent = clock(t, false);
        ax.append(lab);
      }
      stack.append(ax);
      geo = { x, plotW, panels, evs, width };
      drawTable(evs);
    }

    function drawTable(evs) {
      table.textContent = "";
      const head = el("h3", "", `${evs.length} events in the shown range`);
      table.append(head);
      if (evs.length === 0) return;
      const t = el("table");
      const tr = el("tr");
      for (const h of ["time", "kind", "mod", "count", "ms", "message or details", "line"]) tr.append(el("th", "", h));
      const thead = el("thead");
      thead.append(tr);
      t.append(thead);
      const body = el("tbody");
      for (const e of evs.slice(0, MAX_ROWS)) {
        const r = el("tr");
        const k = el("td");
        k.append(el("span", `rv-key k${KIND[e.kind].slot}`), document.createTextNode(KIND[e.kind].label));
        r.append(el("td", "rv-t", clock(e.t, multiDay, true)), k, el("td", "", e.mod || ""), el("td", "rv-n", e.n ? String(e.n) : ""),
          el("td", "rv-n", e.ms ? num(e.ms) : ""), el("td", "rv-msg", e.text || ""), el("td", "rv-n", e.line ? String(e.line) : ""));
        body.append(r);
      }
      t.append(body);
      table.append(t);
      if (evs.length > MAX_ROWS) table.append(el("p", "rv-note", `${evs.length - MAX_ROWS} more; zoom in or filter to see them.`));
    }

    // Hover: one crosshair over all charts, one tooltip with every series at that time.
    let drag = null;
    const cross = [];
    function clearCross() {
      for (const c of cross) c.remove();
      cross.length = 0;
      tip.hidden = true;
    }
    function timeAt(ev) {
      const r = stack.getBoundingClientRect();
      const px = ev.clientX - r.left;
      return { px, t: state.t0 + ((px - PAD_L) / geo.plotW) * (state.t1 - state.t0) };
    }
    stack.addEventListener("pointermove", (ev) => {
      if (!geo) return;
      const { px, t } = timeAt(ev);
      clearCross();
      if (px < PAD_L || px > geo.width - PAD_R) return;
      for (const p of geo.panels) {
        const h = Number(p.svg.getAttribute("height"));
        const l = svg("line", { x1: px, x2: px, y1: 0, y2: h }, "rv-cross");
        p.svg.append(l);
        cross.push(l);
      }
      if (drag) {
        const a = Math.min(drag.px, px), b = Math.max(drag.px, px);
        for (const p of geo.panels) {
          const r = svg("rect", { x: a, y: 0, width: b - a, height: Number(p.svg.getAttribute("height")) }, "rv-sel");
          p.svg.append(r);
          cross.push(r);
        }
        return;
      }
      tip.textContent = "";
      tip.append(el("div", "rv-tip-time", clock(t, multiDay, true)));
      if (imp) {
        const sp = spanAt(imp.spans, t);
        if (sp) {
          const row = el("div", "rv-tip-row");
          let txt = ` impact ${num(sp.impact)} % (${imp.levels[sp.level]})`;
          if (sp.world) txt += ` · game speed ${sp.world.toFixed(2)}`;
          txt += ` · ${num(sp.fps)} FPS · longest frame ${num(sp.worst_ms)} ms`;
          if (sp.ai >= 0) txt += ` · ${sp.ai} AI`;
          if (imp.estimated) txt += " (estimated)";
          row.append(el("span", `rv-swatch rv-imp ${state.scheme} l${sp.level}`), el("span", "", txt));
          tip.append(row);
        }
      }
      for (const p of geo.panels) {
        if (p.lane) continue;
        let any = false;
        let rows = [];
        for (const s of p.series) {
          const v = valueAt(s.points, t, s.gap);
          if (v !== null) rows.push([s, v]);
        }
        const more = p.series.length >= MANY ? Math.max(0, rows.length - 5) : 0;
        if (more) rows = rows.sort((a, b) => b[1] - a[1]).slice(0, 5);
        for (const [s, v] of rows) {
          const row = el("div", "rv-tip-row");
          row.append(el("span", `rv-line k${slot(s.id)}`), el("strong", "", num(v)), el("span", "rv-tip-label", ` ${s.label}`));
          tip.append(row);
          any = true;
        }
        if (more) tip.append(el("div", "rv-tip-row", `and ${more} lower`));
        if (!any) continue;
      }
      // events within 4 px
      const near = geo.evs.filter((e) => Math.abs(geo.x(e.t) - px) <= 4).slice(0, 6);
      for (const e of near) {
        const row = el("div", "rv-tip-row");
        let txt = KIND[e.kind].label;
        if (e.n) txt = `${e.n} ${txt}`;
        if (e.ms) txt += ` ${num(e.ms)} ms`;
        if (e.mod) txt += ` · ${e.mod}`;
        row.append(el("span", `rv-key k${KIND[e.kind].slot}`), el("span", "", txt));
        tip.append(row);
      }
      if (tip.childElementCount <= 1) return;
      tip.hidden = false;
      const rr = root.getBoundingClientRect();
      const sr = stack.getBoundingClientRect();
      let left = ev.clientX - rr.left + 14;
      if (left + tip.offsetWidth > rr.width) left = ev.clientX - rr.left - tip.offsetWidth - 14;
      tip.style.left = `${Math.max(0, left)}px`;
      tip.style.top = `${ev.clientY - rr.top + 12}px`;
      void sr;
    });
    stack.addEventListener("pointerleave", () => { if (!drag) clearCross(); });
    stack.addEventListener("pointerdown", (ev) => {
      if (!geo || ev.button !== 0) return;
      const { px, t } = timeAt(ev);
      if (px < PAD_L || px > geo.width - PAD_R) return;
      drag = { px, t };
      stack.setPointerCapture(ev.pointerId);
      ev.preventDefault();
    });
    stack.addEventListener("pointerup", (ev) => {
      if (!drag) return;
      const { px, t } = timeAt(ev);
      const a = drag;
      drag = null;
      clearCross();
      if (Math.abs(px - a.px) < 6) return;
      const t0 = Math.max(tl.start, Math.min(a.t, t)), t1 = Math.min(Math.max(tl.end, tl.start + 60000), Math.max(a.t, t));
      if (t1 - t0 >= 10000) { state.t0 = t0; state.t1 = t1; draw(); }
    });

    // the width is taken before drawing: the drawing may add the page's scroll bar and so narrow the root
    let w = root.clientWidth;
    draw();
    if (root.rvObserver) root.rvObserver.disconnect(); // render again on the same root: one observer only
    root.rvObserver = new ResizeObserver(() => {
      if (root.clientWidth !== w) { w = root.clientWidth; draw(); }
    });
    root.rvObserver.observe(root);
  }

  global.RavensChart = { render };
})(globalThis);
