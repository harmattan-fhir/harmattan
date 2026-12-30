"use strict";
// Shared by every page: small makers, the answer view, theme and copy buttons.
const $ = (id) => document.getElementById(id);
const el = (tag, text, cls) => { const n = document.createElement(tag); if (text) n.textContent = text; if (cls) n.className = cls; return n; };
const button = (text, cls, act) => { const b = el("button", text, cls); b.type = "button"; if (act) b.onclick = act; return b; };
const STOPPED = "Harmattan has stopped. Start it again in your terminal, then try again here.";
const problem = (e) => (e instanceof TypeError ? STOPPED : e.message);
const NAME = { accept: "Accept", flag: "Accept with a flag", reject: "Reject", not_checked: "Not fully checked" };
const MEANS = { accept: "Usable. Nothing to do.", flag: "Usable now. Follow it up later.", reject: "Fix this before using the record.", not_checked: "Not a pass. Follow the fix, then check again." };
const PARTS = {
  accept: [["circle", { cx: 14, cy: 14, r: 13 }], ["path", { d: "M8 14.5l4 4 8-9", fill: "none", stroke: "var(--bg)", "stroke-width": 3 }]],
  flag: [["path", { d: "M5 1h18v26l-9-7-9 7z" }]],
  reject: [["path", { d: "M8.4 1h11.2L27 8.4v11.2L19.6 27H8.4L1 19.6V8.4z" }], ["path", { d: "M9 9l10 10M19 9L9 19", fill: "none", stroke: "var(--bg)", "stroke-width": 3 }]],
  not_checked: [["circle", { cx: 14, cy: 14, r: 11.5, fill: "none", stroke: "currentColor", "stroke-width": 3, "stroke-dasharray": "5 4" }]],
};

function shape(kind) {
  const NS = "http://www.w3.org/2000/svg", s = document.createElementNS(NS, "svg");
  s.setAttribute("viewBox", "0 0 28 28"); s.setAttribute("aria-hidden", "true"); s.setAttribute("class", "shape");
  s.style.color = kind === "not_checked" ? "var(--soft)" : `var(--${kind})`;
  for (const [tag, at] of PARTS[kind]) { const n = document.createElementNS(NS, tag); for (const [k, v] of Object.entries({ fill: "currentColor", ...at })) n.setAttribute(k, v); s.append(n); }
  return s;
}

const worst = (t) => (t.reject ? "reject" : t.notChecked || !(t.flag || t.accept) ? "not_checked" : t.flag ? "flag" : "accept");

// answer draws a report. extra may add something to each finding.
function answer(r, extra) {
  const kind = worst(r.totals), top = el("div", null, "answer"), words = el("div"), out = [top];
  words.append(el("h2", NAME[kind]), el("p", MEANS[kind])); top.append(shape(kind), words);
  if (r.warning) { const a = el("div", null, "alert"); a.setAttribute("role", "alert"); a.append(el("p", r.warning)); out.unshift(a); }
  if (r.totals.notChecked) out.push(el("p", `${r.totals.notChecked} of these records could not be fully checked. That is not a pass.`));
  for (const c of r.causes) {
    const a = el("article", null, `cause ${c.answer}`), h = el("h3"), fix = el("p", null, "fix"), list = el("ul"), facts = el("dl");
    h.append(el("span", { reject: "Reject", flag: "Flag" }[c.answer] || "Not checked", "word"), ` ${c.title}`);
    fix.append(el("strong", "Fix: "), c.fix);
    c.seen.forEach((s) => list.append(el("li", s)));
    if (c.count > c.seen.length) list.append(el("li", `and ${c.count - c.seen.length} more`));
    const at = (r.lines || {})[c.code];
    for (const [k, v] of [["Rule", c.code], ["Lines", at && at.slice(0, 8).join(", ") + (at.length > 8 ? " and more" : "")], ["Set by", c.from && `${c.from}, not by Harmattan`], ["Source", c.source], ["Review", c.review === "awaiting_clinician" && "Not yet reviewed by a clinician"]]) if (v) facts.append(el("dt", k), el("dd", v));
    a.append(h, el("p", c.why), fix, list, facts);
    a.dataset.code = c.code; if (extra) a.append(extra(c));
    out.push(a);
  }
  return out;
}

// more leads from a finding to its rule, and to Ask AI about it. Only the rule's code travels, never the record. A facility's own rules have no page.
// Where the page has Ask AI, it opens beside the answer. apart opens the rule in a new tab, so a record being worked on is not lost.
function more(c, docs, apart) {
  const p = el("p", null, "more"); if (c.from) return p;
  for (const [text, end] of [["Read about this rule", ""], ["Ask AI about it", "#ask"]]) { const a = el("a", text); 
    a.href = `${docs}rules/${c.code.toLowerCase()}${end}`; p.append(a);
    if (end && $("asker")) a.onclick = (e) => { if (e.ctrlKey || e.metaKey || e.shiftKey) return; e.preventDefault(); dispatchEvent(new CustomEvent("ask-about", { detail: { t: c.title, u: [`rules/${c.code.toLowerCase()}`, "answers"], say: `Harmattan checked a record and answered "${NAME[c.answer]}" because of rule ${c.code}, "${c.title}".` } })); };
    else if (apart) { a.target = "_blank"; a.rel = "noopener"; a.append(el("span", " (opens a new tab)", "sr")); }
  }
  return p;
}

// remember keeps the role of whoever is signed in to a team page, until the tab closes, so each page can show a manager the way to their team.
const remember = (role) => { try { if (role) sessionStorage.setItem("harmattan-role", role); else sessionStorage.removeItem("harmattan-role"); } catch { /* private window */ } if ($("team")) $("team").hidden = role !== "manager"; };
if ($("team")) try { remember(sessionStorage.getItem("harmattan-role")); } catch { /* private window */ }

async function ask(path, body) {
  const res = await fetch(path, body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: typeof body === "string" ? body : JSON.stringify(body) });
  const out = await res.json();
  if (!res.ok) throw new Error(out.error);
  return out;
}

async function copy(b, text, from) {
  const was = b.textContent;
  try { await navigator.clipboard.writeText(text); b.textContent = "Copied"; } catch { // the browser said no, so the person copies it by hand
    if (!from) { from = el("textarea", null, "byhand"); from.value = text; from.readOnly = true; from.setAttribute("aria-label", "Text to copy"); from.onblur = () => from.remove(); b.after(from); }
    if (from.select) { from.focus(); from.select(); } else getSelection().selectAllChildren(from);
    b.textContent = "Press Ctrl+C or Command+C";
  }
  setTimeout(() => { b.textContent = was; }, 2000);
}

// playButton shows Play or Pause, with its picture.
const playButton = (b, on) => { b.classList.toggle("playing", on); b.querySelector("span").textContent = on ? "Pause" : "Play"; };

document.querySelectorAll(".code[data-copy]").forEach((box) => { const pre = box.querySelector("pre"), b = button("Copy", "copy", () => copy(b, pre.textContent.trimEnd(), pre)); box.append(b); });

// The website asks before it keeps anything after the tab closes. The program, on your own machine, does not need to.
const shelf = () => (document.body.dataset.asks && localStorage.getItem("harmattan-keep") !== "yes" ? sessionStorage : localStorage);
const themer = $("theme");
if (themer) {
  const root = document.documentElement, NEXT = { light: "dark", dark: "auto", auto: "light" }, NAMED = { light: "light", dark: "dark", auto: "same as your device" };
  const at = () => (NEXT[root.dataset.theme] ? root.dataset.theme : "light");
  const say = () => { const text = `Colours: ${NAMED[at()]}. Change to ${NAMED[NEXT[at()]]}`; themer.setAttribute("aria-label", text); themer.title = text; };
  themer.hidden = false; say();
  themer.onclick = () => { root.dataset.theme = NEXT[at()]; try { shelf().setItem("harmattan-theme", at()); } catch { /* private window */ } say(); };
  addEventListener("storage", (e) => { if (e.key === "harmattan-theme" && NEXT[e.newValue]) { root.dataset.theme = e.newValue; say(); } }); // other open pages follow
}

// Tabs: arrow keys move between them, as the WAI-ARIA pattern asks.
document.querySelectorAll("[role=tablist]").forEach((list) => {
  const tabs = [...list.querySelectorAll("[role=tab]")];
  const open = (t) => { tabs.forEach((x) => { const on = x === t; x.setAttribute("aria-selected", String(on)); x.tabIndex = on ? 0 : -1; $(x.getAttribute("aria-controls")).hidden = !on; }); };
  tabs.forEach((t) => { t.onclick = () => open(t); t.onkeydown = (e) => { const there = tabs.filter((x) => !x.hidden), i = there.indexOf(t), to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: there.length - 1 }[e.key]; if (to === undefined) return; e.preventDefault(); const next = there[(to + there.length) % there.length]; next.click(); next.focus(); }; });
});
