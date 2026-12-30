"use strict";
const WORD = { accept: "accept", flag: "flag", reject: "reject", not_checked: "not checked" };
(async () => {
  try {
    const out = await ask("api/history");
    $("say").textContent = (out.events.length ? `The last ${out.events.length}, newest first.` : "Nothing yet. Each check made on this page will show here.") + (out.unreadable ? ` ${out.unreadable} damaged line${out.unreadable > 1 ? "s" : ""} left out.` : "");
    $("log").hidden = !out.events.length;
    $("log").tBodies[0].append(...out.events.map((e) => {
      const r = document.createElement("tr");
      const did = e.did + (e.to ? `: ${e.to}` : "") + (e.role ? ` (${e.role})` : "");
      const answers = Object.entries(e.records || {}).map(([k, n]) => `${n} ${WORD[k] || k}`).join(", ");
      for (const [k, v] of [["When", new Date(e.at).toLocaleString([], { dateStyle: "medium", timeStyle: "short" })], ["Who", e.who], ["Did", did], ["Answers", answers], ["Rules", Object.keys(e.rules || {}).join(", ")]]) {
        const c = document.createElement("td"); c.textContent = v; c.dataset.label = k; if (!v) c.className = "none"; r.append(c);
      }
      return r;
    }));
  } catch (e) { $("say").textContent = problem(e); }
})();
