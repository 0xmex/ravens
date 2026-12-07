"use strict";
// The Dependencies tab: the modset as a graph, each mod a dot, an arrow from a mod to every mod it needs. Wheel or
// the buttons zoom, dragging the background pans, dragging a dot moves it and pins it there (double-click frees it).
// The layout is a small force simulation: dots push each other away, arrows pull like springs.
const RavensDeps = (() => {
  const SVG = "http://www.w3.org/2000/svg";
  let stop = null; // ends the animation of the graph drawn last

  function el(tag, cls, text) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  }
  function svg(tag, attrs) {
    const e = document.createElementNS(SVG, tag);
    for (const k in attrs || {}) e.setAttribute(k, attrs[k]);
    return e;
  }

  // render draws the modset of findings (JSON text) into box; reports is the page's modreports JSON (or "null"),
  // used to colour the mods with errors.
  function render(box, findingsJSON, reportsJSON, haveMods) {
    if (stop) stop();
    box.textContent = "";
    const f = JSON.parse(findingsJSON);
    const modset = f.modset || [];
    const head = el("div", "ic-head");
    head.append(el("h2", "", "Dependencies"));
    box.append(head);
    const linked = modset.some((m) => (m.requires || []).length > 0);
    if (modset.length === 0 || !linked) {
      head.append(el("p", "ic-muted", haveMods
        ? "The packages name no dependencies between the mods of this modset."
        : "Pick the mod folder above (the server's addons): the dependencies come from the mod packages."));
      if (modset.length === 0) return;
    } else {
      head.append(el("p", "ic-muted",
        "An arrow points from a mod to a mod it needs; the bigger the dot, the more mods need it. Point at a mod to see what it needs and what needs it."));
    }

    const state = {};
    const reports = reportsJSON && reportsJSON !== "null" ? JSON.parse(reportsJSON).mods || [] : [];
    for (const r of reports) if (r.guid) state[r.guid] = r.state;

    // controls
    const bar = el("div", "dp-bar");
    const search = el("input", "dp-search");
    search.type = "search";
    search.placeholder = "Find a mod";
    search.setAttribute("aria-label", "Find a mod");
    const official = el("label", "dp-check");
    const offBox = el("input");
    offBox.type = "checkbox";
    official.append(offBox, " game addons");
    const zoomIn = el("button", "", "+");
    const zoomOut = el("button", "", "−");
    const fit = el("button", "", "Fit");
    const reset = el("button", "", "New layout");
    for (const b of [zoomIn, zoomOut, fit, reset]) b.type = "button";
    zoomIn.setAttribute("aria-label", "Zoom in");
    zoomOut.setAttribute("aria-label", "Zoom out");
    bar.append(search, official, zoomIn, zoomOut, fit, reset);
    const legend = el("div", "dp-legend ic-small ic-muted");
    const key = (cls, text) => {
      const s = el("span", "dp-key");
      s.append(el("i", "dp-dot " + cls), text);
      legend.append(s);
    };
    key("dp-mod", "mod");
    const has = (st) => reports.some((r) => r.state === st);
    if (has("report")) key("dp-report", "errors, ready to report");
    if (has("check_first")) key("dp-check_first", "errors, check first");
    if (has("update_first")) key("dp-update_first", "errors, update first");
    if (modset.some((m) => m.official)) key("dp-official", "game addon (shown with the box)");
    bar.append(legend);
    box.append(bar);

    const wrap = el("div", "dp-wrap");
    const view = svg("svg", { class: "dp-svg", role: "img", "aria-label": "Dependency graph of the modset" });
    const defs = svg("defs");
    const marker = svg("marker", { id: "dp-arrow", viewBox: "0 0 10 10", refX: "10", refY: "5", markerWidth: "7", markerHeight: "7", orient: "auto-start-reverse" });
    marker.append(svg("path", { d: "M0,1 L10,5 L0,9 z", class: "dp-arrowhead" }));
    defs.append(marker);
    view.append(defs);
    const world = svg("g");
    const edgeLayer = svg("g", { class: "dp-edges" });
    const nodeLayer = svg("g", { class: "dp-nodes" });
    world.append(edgeLayer, nodeLayer);
    view.append(world);
    const tip = el("div", "dp-tip");
    tip.hidden = true;
    wrap.append(view, tip);
    box.append(wrap);

    // the graph
    const all = modset.map((m) => ({
      guid: m.guid, name: m.name || m.guid, version: m.version || "", official: !!m.official,
      requires: m.requires || [], needs: [], neededBy: [], x: 0, y: 0, vx: 0, vy: 0, pinned: false,
    }));
    const byGuid = new Map(all.map((n) => [n.guid, n]));
    for (const n of all) {
      for (const g of n.requires) {
        const d = byGuid.get(g);
        if (d && d !== n) {
          n.needs.push(d);
          d.neededBy.push(n);
        }
      }
    }
    let nodes = [];
    let edges = [];
    let k = 1, tx = 0, ty = 0; // zoom and pan
    let alpha = 1;
    let frame = 0;
    let drawnGrow = 0, drawnK = 0;

    const W = () => view.clientWidth || 1000;
    const H = () => view.clientHeight || 640;
    const radius = (n) => 5 + 2.2 * Math.sqrt(n.shown.neededBy);
    // zoomed out the dots grow a little and the labels keep their size on screen
    const grow = () => 1 / Math.sqrt(Math.min(1, k));

    function build() {
      const showOff = offBox.checked;
      nodes = all.filter((n) => showOff || !n.official);
      const inGraph = new Set(nodes);
      edges = [];
      for (const n of nodes) {
        n.shown = { needs: 0, neededBy: 0 };
      }
      for (const n of nodes) {
        for (const d of n.needs) {
          if (inGraph.has(d)) {
            edges.push({ from: n, to: d });
            n.shown.needs++;
            d.shown.neededBy++;
          }
        }
      }
      edgeLayer.textContent = "";
      nodeLayer.textContent = "";
      for (const e of edges) {
        e.line = svg("line", { class: "dp-edge", "marker-end": "url(#dp-arrow)" });
        edgeLayer.append(e.line);
      }
      // most needed first, so their labels are drawn below the small ones' dots
      const order = [...nodes].sort((a, b) => b.shown.neededBy - a.shown.neededBy);
      drawnK = 0; // new elements: set their sizes on the next draw
      for (const n of order) {
        const cls = n.official ? "dp-official" : state[n.guid] ? "dp-" + (state[n.guid] === "report" ? "report" : state[n.guid]) : "dp-mod";
        n.g = svg("g", { class: "dp-node " + cls, tabindex: "0" });
        n.circle = svg("circle", { r: radius(n) });
        n.label = svg("text", { dy: "0.32em" });
        n.label.textContent = n.name;
        n.g.append(n.circle, n.label);
        n.big = n.shown.neededBy >= 3;
        nodeLayer.append(n.g);
        hookNode(n);
      }
    }

    function scatter() {
      // a circle by need: the most needed in the middle
      const sorted = [...nodes].sort((a, b) => b.shown.neededBy - a.shown.neededBy);
      sorted.forEach((n, i) => {
        const r = 30 + 14 * Math.sqrt(i);
        const a = i * 2.39996; // golden angle
        n.x = Math.cos(a) * r;
        n.y = Math.sin(a) * r;
        n.vx = n.vy = 0;
        n.pinned = false;
      });
      alpha = 1;
    }

    function tick() {
      const n = nodes.length;
      const repel = 900;
      for (let i = 0; i < n; i++) {
        const a = nodes[i];
        for (let j = i + 1; j < n; j++) {
          const b = nodes[j];
          let dx = b.x - a.x, dy = b.y - a.y;
          let d2 = dx * dx + dy * dy;
          if (d2 > 160000) continue; // far apart: no push
          if (d2 < 1) { dx = Math.random() - 0.5; dy = Math.random() - 0.5; d2 = 1; }
          const force = (repel * alpha) / d2;
          const fx = dx * force, fy = dy * force;
          a.vx -= fx; a.vy -= fy;
          b.vx += fx; b.vy += fy;
        }
      }
      for (const e of edges) {
        const dx = e.to.x - e.from.x, dy = e.to.y - e.from.y;
        const d = Math.sqrt(dx * dx + dy * dy) || 1;
        const want = 50 + radius(e.to) * 2;
        // a mod that many need pulls weakly on each, so hubs do not collapse into a ball
        const s = ((d - want) / d) * 0.06 * alpha / Math.sqrt(Math.max(1, Math.min(e.from.shown.needs, e.to.shown.neededBy)));
        e.from.vx += dx * s; e.from.vy += dy * s;
        e.to.vx -= dx * s; e.to.vy -= dy * s;
      }
      for (const a of nodes) {
        a.vx -= a.x * 0.004 * alpha; // towards the middle
        a.vy -= a.y * 0.004 * alpha;
        if (a.pinned) { a.vx = a.vy = 0; continue; }
        a.vx *= 0.6; a.vy *= 0.6;
        a.x += Math.max(-40, Math.min(40, a.vx));
        a.y += Math.max(-40, Math.min(40, a.vy));
      }
      alpha *= 0.985;
    }

    function draw() {
      world.setAttribute("transform", `translate(${tx},${ty}) scale(${k})`);
      for (const e of edges) {
        const dx = e.to.x - e.from.x, dy = e.to.y - e.from.y;
        const d = Math.sqrt(dx * dx + dy * dy) || 1;
        const r1 = radius(e.from) * grow(), r2 = radius(e.to) * grow() + 2 / k;
        e.line.setAttribute("x1", e.from.x + (dx / d) * r1);
        e.line.setAttribute("y1", e.from.y + (dy / d) * r1);
        e.line.setAttribute("x2", e.to.x - (dx / d) * r2);
        e.line.setAttribute("y2", e.to.y - (dy / d) * r2);
      }
      const labels = k >= 1.6;
      const gr = grow();
      if (gr !== drawnGrow || k !== drawnK) {
        nodeLayer.style.fontSize = 11 / k + "px";
        nodeLayer.style.setProperty("--sw", 3 / k + "px");
        for (const n of nodes) n.circle.setAttribute("r", radius(n) * gr);
        drawnGrow = gr;
        drawnK = k;
      }
      for (const n of nodes) {
        n.g.setAttribute("transform", `translate(${n.x},${n.y})`);
        n.label.setAttribute("x", radius(n) * gr + 4 / k);
        n.g.classList.toggle("dp-labelled", labels || n.big);
      }
    }

    function loop() {
      if (alpha > 0.02) {
        tick();
        draw();
      }
      frame = requestAnimationFrame(loop);
    }

    function fitView() {
      if (nodes.length === 0) return;
      let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
      for (const n of nodes) {
        x0 = Math.min(x0, n.x - 10); y0 = Math.min(y0, n.y - 10);
        x1 = Math.max(x1, n.x + 110); y1 = Math.max(y1, n.y + 10);
      }
      k = Math.min(3, Math.max(0.15, Math.min(W() / (x1 - x0), H() / (y1 - y0)) * 0.95));
      tx = W() / 2 - ((x0 + x1) / 2) * k;
      ty = H() / 2 - ((y0 + y1) / 2) * k;
      draw();
    }

    function zoomAt(f, cx, cy) {
      const nk = Math.min(8, Math.max(0.1, k * f));
      tx = cx - ((cx - tx) * nk) / k;
      ty = cy - ((cy - ty) * nk) / k;
      k = nk;
      draw();
    }

    // highlighting: a mod, what it needs and what needs it
    function highlight(n) {
      view.classList.toggle("dp-focus", !!n);
      const near = new Set(n ? [n, ...n.needs, ...n.neededBy] : []);
      for (const m of nodes) m.g.classList.toggle("dp-near", near.has(m));
      for (const e of edges) {
        e.line.classList.toggle("dp-out", !!n && e.from === n);
        e.line.classList.toggle("dp-in", !!n && e.to === n);
      }
    }

    function showTip(n, ev) {
      const r = wrap.getBoundingClientRect();
      tip.textContent = "";
      tip.append(el("strong", "", n.name + (n.version ? " " + n.version : "")));
      const needs = n.needs.filter((d) => offBox.checked || !d.official);
      tip.append(el("div", "", `needs ${needs.length}, needed by ${n.neededBy.length}`));
      const list = (title, xs) => {
        if (xs.length === 0) return;
        const names = xs.map((x) => x.name).sort();
        tip.append(el("div", "ic-muted", title + ": " + names.slice(0, 8).join(", ") + (names.length > 8 ? `, … (${names.length - 8} more)` : "")));
      };
      list("needs", needs);
      list("needed by", n.neededBy);
      if (state[n.guid]) tip.append(el("div", "", "errors in this session: see Mod authors"));
      tip.hidden = false;
      const x = ev.clientX - r.left + 14, y = ev.clientY - r.top + 14;
      tip.style.left = Math.min(x, r.width - tip.offsetWidth - 8) + "px";
      tip.style.top = Math.min(y, r.height - tip.offsetHeight - 8) + "px";
    }

    // pointer handling: a dot is dragged, the background pans
    let drag = null;
    const toWorld = (ev) => {
      const r = view.getBoundingClientRect();
      return [(ev.clientX - r.left - tx) / k, (ev.clientY - r.top - ty) / k];
    };
    function hookNode(n) {
      n.g.addEventListener("pointerdown", (ev) => {
        ev.stopPropagation();
        view.setPointerCapture(ev.pointerId);
        const [wx, wy] = toWorld(ev);
        drag = { node: n, dx: n.x - wx, dy: n.y - wy, moved: false };
      });
      n.g.addEventListener("pointerenter", (ev) => { if (!drag) { highlight(n); showTip(n, ev); } });
      n.g.addEventListener("pointermove", (ev) => { if (!drag) showTip(n, ev); });
      n.g.addEventListener("pointerleave", () => { if (!drag) { highlight(null); tip.hidden = true; } });
      n.g.addEventListener("focus", () => highlight(n));
      n.g.addEventListener("blur", () => highlight(null));
      n.g.addEventListener("dblclick", (ev) => {
        ev.stopPropagation();
        n.pinned = false;
        n.g.classList.remove("dp-pinned");
        alpha = Math.max(alpha, 0.3);
      });
    }
    view.addEventListener("pointerdown", (ev) => {
      view.setPointerCapture(ev.pointerId);
      drag = { pan: true, x: ev.clientX - tx, y: ev.clientY - ty };
      view.classList.add("dp-panning");
    });
    view.addEventListener("pointermove", (ev) => {
      if (!drag) return;
      if (drag.pan) {
        tx = ev.clientX - drag.x;
        ty = ev.clientY - drag.y;
        draw();
        return;
      }
      const [wx, wy] = toWorld(ev);
      const n = drag.node;
      n.x = wx + drag.dx;
      n.y = wy + drag.dy;
      n.pinned = true;
      n.g.classList.add("dp-pinned");
      drag.moved = true;
      alpha = Math.max(alpha, 0.15); // the others make room
      draw();
    });
    const end = () => {
      drag = null;
      view.classList.remove("dp-panning");
    };
    view.addEventListener("pointerup", end);
    view.addEventListener("pointercancel", end);
    view.addEventListener("wheel", (ev) => {
      ev.preventDefault();
      const r = view.getBoundingClientRect();
      zoomAt(Math.exp(-ev.deltaY * 0.0015), ev.clientX - r.left, ev.clientY - r.top);
    }, { passive: false });
    zoomIn.addEventListener("click", () => zoomAt(1.4, W() / 2, H() / 2));
    zoomOut.addEventListener("click", () => zoomAt(1 / 1.4, W() / 2, H() / 2));
    fit.addEventListener("click", fitView);
    reset.addEventListener("click", () => {
      scatter();
      settle();
    });
    offBox.addEventListener("change", () => {
      build();
      scatter();
      settle();
    });
    search.addEventListener("input", () => {
      const q = search.value.trim().toLowerCase();
      const hits = q ? nodes.filter((n) => n.name.toLowerCase().includes(q) || n.guid.toLowerCase() === q) : [];
      for (const n of nodes) n.g.classList.toggle("dp-hit", hits.includes(n));
      view.classList.toggle("dp-searching", hits.length > 0);
      if (hits.length === 1) {
        const n = hits[0];
        k = Math.max(k, 1.6);
        tx = W() / 2 - n.x * k;
        ty = H() / 2 - n.y * k;
        draw();
      }
    });

    // the first layout is computed before it is shown, so the page does not start with a moving cloud
    function settle() {
      for (let i = 0; i < 300 && alpha > 0.02; i++) tick();
      draw();
      fitView();
    }
    build();
    scatter();
    settle();
    frame = requestAnimationFrame(loop);
    stop = () => cancelAnimationFrame(frame);
  }

  // hide stops the animation while the tab is not shown.
  function hide() {
    if (stop) stop();
    stop = null;
  }

  return { render, hide };
})();
