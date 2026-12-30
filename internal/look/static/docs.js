"use strict";
// Search, and examples that can be changed when Harmattan itself is serving the page.
const root = document.body.dataset.root || "", live = document.body.dataset.live === "yes";

// One list of pages serves the search box, Ask AI and the support page. It is read once, when first needed.
const q = $("q"), pagesAt = root + "docs/";
let list = null;
const load = async () => { if (!list) list = await ask(pagesAt + "search.json"); return list; };
const wordsOf = (s) => s.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean);
// A word counts where it starts one: "code" finds "codes", never "barcode".
const parts = (p) => (p.parts ||= [[6, `${p.t} ${p.u}`], [3, p.h.join(" ")], [2, p.a], [1, p.k]].map(([n, text]) => [n, " " + text.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, " ")]));
const worth = (p, w) => (parts(p).find(([, text]) => text.includes(" " + w)) || [0])[0];
// every: a search needs all its words. A question needs only its best ones: a word that few pages use says more, and a guide says more than one rule.
const rank = (words, every, most) => {
  const says = words.map((w) => (every ? 1 : Math.log((list.length + 1) / (1 + list.filter((p) => worth(p, w)).length))));
  return list.map((p) => { const n = words.map((w, i) => worth(p, w) * says[i]); return [every && n.includes(0) ? 0 : n.reduce((a, b) => a + b, 0) * (every || p.u.startsWith("rules/") ? 1 : 1.6), p]; }).filter((x) => x[0] > 0).sort((a, b) => b[0] - a[0]).slice(0, most).map((x) => x[1]);
};
const row = (p) => { const a = el("a"); a.href = pagesAt + p.u; a.append(el("strong", p.t), p.a); return a; };

if (q) {
  q.onfocus = () => { load().catch(() => {}); };
  q.oninput = async () => {
    const words = wordsOf(q.value);
    if (!words.length) { $("hits").replaceChildren(); $("found").textContent = ""; return; }
    try { await load(); } catch { $("found").textContent = "Search could not load. The documentation page lists every guide."; return; }
    const hits = rank(words, true, 12), more = el("li"), to = el("a", "Ask AI this question"); to.href = pagesAt + "#ask=" + encodeURIComponent(q.value.trim()); more.append(to);
    $("found").textContent = hits.length ? `${hits.length === 12 ? "First 12" : hits.length} result${hits.length === 1 ? "" : "s"}` : "Nothing matches. Try one shorter word.";
    $("hits").replaceChildren(...hits.map((p) => { const li = el("li"), a = el("a", p.t); a.href = pagesAt + p.u; li.append(a, el("p", p.a)); return li; }), more);
  };
  q.onkeydown = (e) => { if (e.key === "Enter") { const a = $("hits").querySelector("a"); if (a) a.click(); } };
}

const finder = $("finder"), asker = $("asker"), page = $("page");
// here is the guide or rule being read, or null.
const here = () => (page ? { t: document.querySelector("main h1").firstChild.textContent.trim(), u: [decodeURIComponent(new URL(page.dataset.file, location.href).href.slice(new URL(pagesAt, location.href).href.length, -3))] } : null);
if (finder) {
  const mac = /Mac|iPhone|iPad/.test(navigator.userAgent), small = matchMedia("(max-width:1000px)");
  // Search opens over the page. Ask AI sits beside it, and stays open from page to page in this tab until it is closed.
  const TAB = "harmattan-ask", keep = (v) => { try { if (v === null) sessionStorage.removeItem(TAB); else sessionStorage.setItem(TAB, v); } catch { /* private window */ } };
  let from = null, about = null, alone = false; // about is what the reader is asking about. alone means they took it away
  const save = (on) => keep(on ? JSON.stringify({ q: $("question").value, about: about && about.say ? about : null, alone }) : null);
  const dock = (on) => {
    asker.hidden = !on; document.documentElement.classList.toggle("asking", on);
    document.querySelectorAll("[data-open=asker][aria-expanded]").forEach((b) => b.setAttribute("aria-expanded", String(on)));
    for (const n of [document.querySelector(".sitebar"), $("main"), document.querySelector(".sitefoot"), $("contents")]) if (n) n.inert = on && small.matches; // on a phone it covers the page
    save(on); if (!on && from) from.focus();
  };
  small.addEventListener("change", () => { if (!asker.hidden) dock(true); });
  const open = (d, what) => {
    if (d === finder) { if (!finder.open) finder.showModal(); finder.dispatchEvent(new Event("opened")); return; }
    if (finder.open) finder.close();
    if (asker.hidden) from = document.activeElement; if (what) { about = what; alone = false; } else if (!about && !alone) about = here(); dock(true); asker.dispatchEvent(new Event("opened"));
  };
  document.querySelectorAll("kbd[data-key]").forEach((k) => { k.textContent = (mac ? "\u2318" : "Ctrl ") + k.dataset.key; });
  document.querySelectorAll("[data-open]").forEach((b) => { b.hidden = false; b.onclick = () => { const m = b.closest("details"); if (m) m.open = false; if (b.hasAttribute("aria-expanded") && !asker.hidden) dock(false); else open($(b.dataset.open), b.dataset.page === undefined ? null : here()); }; });
  addEventListener("ask-about", (e) => { $("question").value = ""; open(asker, e.detail); });
  finder.querySelector(".shut").onclick = () => finder.close(); finder.onclick = (e) => { if (e.target === finder) finder.close(); };
  asker.querySelector(".shut").onclick = () => dock(false); asker.addEventListener("keydown", (e) => { if (e.key === "Escape") dock(false); });
  document.addEventListener("keydown", (e) => { if (!(mac ? e.metaKey : e.ctrlKey) || e.shiftKey || e.altKey) return; const d = { k: finder, i: asker }[e.key.toLowerCase()]; if (!d) return; e.preventDefault(); if (d === finder && finder.open) finder.close(); else if (d === asker && !asker.hidden) dock(false); else open(d); });

  // Search. The arrows move, Enter opens.
  const seek = $("seek"), seen = $("seen"); let on = 0;
  const point = (n) => { const all = [...seen.querySelectorAll("a")]; if (!all.length) { seek.removeAttribute("aria-activedescendant"); return; } on = (n + all.length) % all.length; all.forEach((a, i) => { a.classList.toggle("on", i === on); a.setAttribute("aria-selected", String(i === on)); }); seek.setAttribute("aria-activedescendant", all[on].id); all[on].scrollIntoView({ block: "nearest" }); };
  const search = async () => {
    try { await load(); } catch { seen.replaceChildren(el("p", "Search could not load. The documentation page lists every guide.")); return; }
    const words = wordsOf(seek.value), hits = words.length ? rank(words, true, 20) : list.filter((p) => !p.u.startsWith("rules/"));
    seen.replaceChildren(...hits.map((p, i) => { const li = el("li"), a = el("a"); a.href = pagesAt + p.u; a.append(el("strong", p.t), el("small", p.g), el("em", p.a)); li.setAttribute("role", "none"); a.setAttribute("role", "option"); a.id = `seen-${i}`; a.tabIndex = -1; a.onmousemove = () => { if (on !== i) point(i); }; li.append(a); return li; }));
    if (!hits.length) seen.append(el("p", "Nothing matches. Try one shorter word, or ask AI."));
    $("count").textContent = words.length && !hits.length ? "" : !words.length ? "Every guide" : hits.length === 20 ? "First 20 results" : `${hits.length} result${hits.length === 1 ? "" : "s"}`; seen.scrollTop = 0;
    point(0);
  };
  seek.oninput = search; finder.addEventListener("opened", () => { seek.focus(); seek.select(); search(); });
  seek.onkeydown = (e) => { if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); point(on + (e.key === "ArrowDown" ? 1 : -1)); } else if (e.key === "Enter") { const a = seen.querySelector("a.on"); if (a) { e.preventDefault(); finder.close(); a.click(); } } };
  $("turn").onclick = () => { if (seek.value.trim()) $("question").value = seek.value; open(asker); };

  // Ask AI. The pages are found here, in the browser. The question leaves only when the reader opens their own assistant or copies it.
  const question = $("question"), base = document.body.dataset.base, SMALL = new Set("a an and are as at be by can do does for from how i in is it its me my of on or our should that the this to was we what when where which who why will with would you your harmattan about tell use using work works check checks checked record records happens mean means does not".split(" "));
  // With something to ask about, words such as "this rule" already point at it.
  const POINT = new Set("page rule rules software fix source first five points show example apply applies answer decided need start before instead should say get got".split(" "));
  const kept = new Map(); let chosen = [], turn = 0;
  const words = () => wordsOf(question.value).filter((w) => !SMALL.has(w) && !(about && POINT.has(w))).map((w) => (w.length > 4 ? w.replace(/(ing|ed|es|e|s)$/, "") : w));
  const intro = (full) => `Answer my question about Harmattan, an open-source tool that checks FHIR health records for Nigeria. Use only its documentation${full ? " below" : ""}, and name the pages you used. If they don't answer it, say so.\n\n${about ? (about.say || `I am reading the page "${about.t}".`) + "\n\n" : ""}Question: ${question.value.trim()}\n\n`;
  const links = () => chosen.map((p) => `- ${p.t}: ${base}/docs/${p.u}.md`).join("\n");
  const whole = () => intro(true) + chosen.map((p) => `# Page: ${p.t}${base ? ` (${base}/docs/${p.u})` : ""}\n\n${kept.get(p.u) || p.a}`).join("\n\n---\n\n");
  const STARTS = {
    none: ["Why was my record rejected?", "How do I check records in GitHub Actions?", "How do I connect my coding agent?"],
    page: ["What does this page say, in five points?", "What do I need before I start?", "Show me an example from this page"],
    rule: ["When does this rule apply?", "How do I fix this in my software?", "What is the source of this rule?"],
    answer: ["Why did this record get this answer?", "What should my software do instead?", "Which rule decided, and what is its source?"],
  };
  // tell shows what the question is about, with questions that suit it.
  const tell = () => {
    const kind = !about ? "none" : about.say ? "answer" : about.u[0].startsWith("rules/") ? "rule" : "page", box = $("starts");
    $("about").hidden = !about; if (about) $("about").querySelector("strong").textContent = about.t;
    question.placeholder = STARTS[kind][0];
    if (box.dataset.kind !== kind) { box.dataset.kind = kind; box.replaceChildren(...STARTS[kind].map((s) => button(s, null, () => { question.value = s; ready(); question.focus(); }))); }
  };
  $("about").querySelector("button").onclick = () => { about = about.say ? here() : null; alone = !about; ready(); question.focus(); };
  // An example hands over its title, its answer and the rules behind it. Never the record, which the reader may have changed.
  document.querySelectorAll("[data-about]").forEach((b) => { b.parentNode.hidden = false; b.onclick = () => {
    const panel = b.closest(".panel"), t = panel.querySelector("pre").getAttribute("aria-label").replace("Record: ", ""), said = panel.querySelector(".answer strong, .answer h2");
    const causes = [...panel.querySelectorAll(".cause")].map((c) => c.dataset.code), now = here(), box = panel.querySelector("textarea"), changed = !!box && !box.hidden;
    if (!said) return;
    open(asker, { t: `${t}${changed ? ", changed" : ""}: ${said.textContent}`, u: [...causes.map((c) => "rules/" + c.toLowerCase()), ...(now ? now.u : []), "answers"].filter((u, i, all) => all.indexOf(u) === i), say: `I am looking at ${changed ? "my changed copy of " : ""}the example record "${t}". Harmattan answered "${said.textContent}"${causes.length ? `, because of ${causes.join(", ")}` : ""}.` });
  }; });
  const ready = async () => {
    const mine = ++turn, some = words(), typed = !!question.value.trim();
    $("starts").hidden = typed; $("went").textContent = ""; if (!asker.hidden) save(true); tell();
    try { await load(); } catch { return; }
    if (mine !== turn) return;
    const mineFirst = about ? about.u.map((u) => list.find((p) => p.u === u)).filter(Boolean).slice(0, 4) : [];
    chosen = typed ? [...mineFirst, ...rank(some, false, 6).filter((p) => !mineFirst.includes(p)).slice(0, Math.max(0, (about ? 3 : 4) - mineFirst.length))] : [];
    $("fits").hidden = !chosen.length; $("fit").replaceChildren(...chosen.map((p) => { const li = el("li"); li.append(row(p)); return li; }));
    // The website's pages can be read by link. The program's own copy cannot be reached from outside, so there the text is only copied.
    const to = base && typed ? "?q=" + encodeURIComponent(intro(false) + "Pages:\n" + links()) : "";
    $("claude").href = "https://claude.ai/new" + to; $("gpt").href = "https://chatgpt.com/" + to;
    await Promise.all(chosen.filter((p) => !kept.has(p.u)).map(async (p) => { try { const r = await fetch(pagesAt + p.u + ".md"); if (r.ok) kept.set(p.u, (await r.text()).slice(0, 24000)); } catch { /* its summary is used instead */ } }));
  };
  question.oninput = ready; asker.addEventListener("opened", () => { question.focus(); ready(); });
  try { const was = sessionStorage.getItem(TAB); if (was !== null && !small.matches) { const old = JSON.parse(was); question.value = old.q; alone = old.alone; about = old.about || (alone ? null : here()); dock(true); ready(); } } catch { /* private window */ }
  const take = async (said) => { try { await navigator.clipboard.writeText(whole()); $("went").textContent = said; } catch { $("went").textContent = "Your browser blocked copying. Allow it for this page, then try again."; } };
  const need = (e) => { if (question.value.trim()) return false; e.preventDefault(); $("went").textContent = "Type a question first."; question.focus(); return true; };
  for (const [id, name] of [["claude", "Claude"], ["gpt", "ChatGPT"]]) $(id).onclick = (e) => { if (!need(e)) take(base ? `${name} is open in a new tab. The pages are copied too, in case it can't open the links.` : `Copied. Paste it into ${name}, now open in a new tab.`); };
  $("carry").onclick = (e) => { if (!need(e)) take("Copied, with the pages. Paste it into any assistant."); };

  // A link ending in #ask opens the panel about the page it leads to. #ask=words also brings the question. The part after # stays in the browser.
  const called = () => { const m = /^#ask(?:=(.*))?$/.exec(location.hash); if (!m) return; history.replaceState(null, "", location.pathname + location.search); try { if (m[1]) question.value = decodeURIComponent(m[1]); } catch { /* a broken link */ } about = here(); alone = false; open(asker); };
  called(); addEventListener("hashchange", called);

  if (page) { page.hidden = false; const say = page.querySelector("span"); page.onclick = async () => { try { const r = await fetch(page.dataset.file); if (!r.ok) throw new Error(); await navigator.clipboard.writeText(await r.text()); say.textContent = "Copied"; } catch { say.textContent = "Could not copy"; } setTimeout(() => { say.textContent = "Copy page"; }, 2000); }; }
}
// Small menus close when the reader moves on.
document.querySelectorAll("details.menu").forEach((m) => {
  document.addEventListener("click", (e) => { if (!m.contains(e.target)) m.open = false; });
  m.addEventListener("keydown", (e) => { if (e.key === "Escape" && m.open) { m.open = false; m.querySelector("summary").focus(); } });
  m.addEventListener("focusout", (e) => { if (e.relatedTarget && !m.contains(e.relatedTarget)) m.open = false; });
});

document.querySelectorAll(".try .panel").forEach((panel) => {
  const pre = panel.querySelector("pre"), said = panel.querySelector(".out"), box = panel.querySelector(".record"), bar = box.querySelector(".bar");
  const show = () => { const hit = pre.querySelector(".hit"); if (hit) pre.scrollTop = Math.max(0, hit.offsetTop - 2 * hit.offsetHeight); }; // bring the marked line into view
  show(); const tab = $(panel.getAttribute("aria-labelledby")); if (tab) tab.addEventListener("click", show);
  const text = pre.textContent.replace(/\n$/, ""), before = [...said.childNodes];
  if (!live) { bar.append(button("Copy record", "quiet", (e) => copy(e.currentTarget, text, pre))); return; }
  const area = el("textarea"); area.value = text; area.spellcheck = false; area.setAttribute("aria-label", pre.getAttribute("aria-label")); area.hidden = true; area.rows = Math.min(24, text.split("\n").length + 1);
  said.setAttribute("aria-live", "polite");
  const go = button("Check record", "main", async () => {
    try { said.replaceChildren(...answer(await ask(`${root}api/check?asOf=${panel.dataset.asOf}`, area.value), (c) => more(c, root + "docs/"))); } catch (e) { said.replaceChildren(el("p", problem(e))); }
  });
  const back = button("Put it back", "quiet", () => { area.value = text; area.hidden = true; pre.hidden = false; go.hidden = back.hidden = true; edit.hidden = false; said.replaceChildren(...before); edit.focus(); });
  const edit = button("Change this record", "quiet", () => { pre.hidden = true; area.hidden = false; go.hidden = back.hidden = false; edit.hidden = true; area.focus(); area.setSelectionRange(0, 0); });
  go.hidden = back.hidden = true;
  area.onkeydown = (e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); go.click(); } };
  bar.append(edit, back, go); pre.after(area);
});

// "On this page" follows the reader.
const marks = [...document.querySelectorAll(".onpage a")];
if (marks.length && "IntersectionObserver" in window) {
  const at = new Map(marks.map((a) => [document.getElementById(decodeURIComponent(a.hash.slice(1))), a]));
  const seen = new IntersectionObserver((all) => { for (const e of all) if (e.isIntersecting) { marks.forEach((a) => a.removeAttribute("aria-current")); at.get(e.target).setAttribute("aria-current", "true"); } }, { rootMargin: "-80px 0px -70% 0px" });
  at.forEach((_, h) => { if (h) seen.observe(h); });
}
