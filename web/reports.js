"use strict";
// The Mod authors tab: per mod with errors its state and a template to copy. Muninn sends nothing.
const RavensReports = (() => {
  function el(tag, cls, text) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  }

  // render fills box from the JSON of muninn.analyse's modreports ("null": nothing to report or no mod folder).
  function render(box, json, haveMods) {
    box.textContent = "";
    const data = json ? JSON.parse(json) : null;
    const head = el("div", "ic-head");
    head.append(el("h2", "", "Reports for mod authors"));
    box.append(head);
    if (!data) {
      head.append(el("p", "ic-muted", haveMods
        ? "No mod of the modset logged exceptions or errors in this session."
        : "Pick the mod folder above (the server's addons): without the packages Muninn cannot tell which mod a message comes from."));
      return;
    }
    head.append(el("p", "ic-muted", "Muninn sends nothing. Before you pass a report on:"));
    const list = el("ol", "mr-before");
    for (const line of data.before.trim().split("\n")) list.append(el("li", "", line.replace(/^\d+\.\s*/, "")));
    head.append(list);
    head.append(el("p", "ic-muted ic-small",
      "The page cannot ask the Workshop for the newest versions; muninn -workshop on the command line does, and marks the mods to update first."));
    for (const m of data.mods) {
      const card = el("section", "mr-card mr-" + m.state);
      const top = el("div", "mr-top");
      top.append(el("span", "mr-state", m.label));
      const name = el("h3", "", m.name + (m.version ? " " + m.version : ""));
      top.append(name);
      top.append(el("span", "ic-muted ic-small", m.count));
      card.append(top);
      card.append(el("p", "mr-why", m.why));
      const tools = el("div", "mr-tools");
      if (m.link) {
        const a = el("a", "", "Workshop page");
        a.href = m.link;
        a.target = "_blank";
        a.rel = "noopener";
        tools.append(a);
      }
      const copy = el("button", "", "Copy template");
      copy.type = "button";
      copy.addEventListener("click", async () => {
        try {
          await navigator.clipboard.writeText(m.template);
          copy.textContent = "Copied";
        } catch (e) {
          copy.textContent = "Select the text and copy it";
        }
        setTimeout(() => (copy.textContent = "Copy template"), 2000);
      });
      tools.append(copy);
      card.append(tools);
      const d = el("details");
      d.append(el("summary", "", "Template"));
      d.append(el("pre", "mr-template", m.template));
      card.append(d);
      box.append(card);
    }
  }
  return { render };
})();
