"use strict";
const AREA = { patients: "Patients", vaccines: "Vaccines", medicines: "Medicines", insurance: "Insurance", codes: "Diagnoses and lab results" };
let said = "", told = "", rows = [], latest = 0, cases = [], now = null, kept = { text: "", told: "", rows: [] };
let seen = null; // the text the answer on screen is about, with its marked lines and its note

// wrong lets a person say an answer should have been another one. It writes a report and says where to post it. Nothing is sent.
const wrong = (asOf) => (c) => {
  const d = el("details", null, "wrong"), id = `w-${c.code}`, from = seen; // the answer this is about, even after another check
  const expect = el("select"), because = el("textarea", null, "short"), out = el("div"), says = el("label", "What do you think the answer should be?"), why = el("label", "Why?");
  const about = el("p", "This is public, so leave out real names, numbers and places.", "soft");
  expect.append(new Option("Choose an answer", ""));
  for (const v of ["accept", "flag", "reject"]) if (v !== c.answer) expect.append(new Option(NAME[v], v));
  expect.id = says.htmlFor = `${id}-e`; because.id = why.htmlFor = `${id}-b`; about.id = `${id}-a`;
  because.setAttribute("aria-describedby", about.id);
  out.setAttribute("aria-live", "polite");
  const stop = (say, at) => { out.replaceChildren(el("p", say, "said")); at.focus(); };
  const go = button("Write my report", "main", async () => {
    if (!expect.value) return stop("Choose the answer you think is right.", expect);
    if (!because.value.trim()) return stop("Say why, in a sentence or two.", because);
    let example, swapped = false;
    try { if (!from.r.invented) throw new Error(); example = JSON.parse(from.text); } catch { swapped = true; } // only one invented record or bundle may go in a report
    try {
      if (swapped) example = await ask(`api/rules/${c.code}/example`);
      const body = await ask("api/wrong-rule" + (asOf && !swapped ? "?asOf=" + asOf : ""), { code: c.code, expect: expect.value, because: because.value, example });
      const text = el("textarea"), steps = el("ol"), step = (...of) => { const li = el("li"); li.append(...of); steps.append(li); };
      text.readOnly = true; text.value = body.text; text.setAttribute("aria-label", "Your report");
      const b = button("Copy my report", "main", () => { copy(b, text.value, text); });
      step(el("p", "Read it. Everything in it will be public."), text);
      step(b);
      if (body.form) {
        const a = el("a", "Open the GitHub form", "quiet"); a.href = body.form; a.target = "_blank"; a.rel = "noopener"; a.append(el("span", " (opens a new tab)", "sr"));
        step(a, el("p", "Paste your report there and submit it. You need a free GitHub account.", "soft"));
      } else step(el("p", `Send it to whoever gave you the ${c.from} rules. Harmattan did not write this one.`));
      out.replaceChildren(el("h4", "Your report is ready. Nothing has been sent."), ...(swapped ? [el("p", "It uses an example from Harmattan, not your own data.", "soft")] : []), steps);
    } catch (e) { stop(problem(e), because); }
  });
  d.append(el("summary", "Disagree with this answer?"), el("p", c.from ? "Write a short report for the people who set this rule." : "Write a short report for the people who look after this rule. You post it on GitHub yourself."), says, expect, why, about, because, go, out);
  return d;
};

// turn has another kind of file read into FHIR JSON, on this computer, and shows it. told is what to know about it, and rows is where each record came from.
async function turn(file, still) {
  const res = await fetch("api/read", { method: "POST", headers: { "Content-Type": "application/octet-stream" }, body: file });
  const body = await res.json();
  if (!res.ok) throw new Error(body.error);
  if (still()) { $("record").value = body.record; hits = new Map(); lines(); told = body.note; rows = body.rows; }
}

async function check(asOf) {
  if (!$("record").value.trim()) { latest++; $("check").removeAttribute("aria-busy"); blank(); $("record").focus(); return; }
  const mine = ++latest, b = $("check");
  b.setAttribute("aria-busy", "true");
  try {
    if (/^\s*[^\s{[]/.test($("record").value)) { // pasted XML, or rows from a register
      const was = $("record").value, still = () => mine === latest && $("record").value === was;
      let read = false;
      await turn(new Blob([was]), () => (read = still()));
      if (!read) return; // changed meanwhile, and the newer text is not lost
      asOf = ""; own();
    }
    if (mine !== latest) return;
    const text = $("record").value, r = await ask("api/check" + (asOf ? "?asOf=" + asOf : ""), text);
    if (mine !== latest) return;
    seen = { text, r, asOf, note: r.invented ? "Marked as invented." : "Not marked as invented. Use made-up patients only." };
    draw(-1);
  } catch (e) {
    if (mine !== latest) return;
    fail(e);
  } finally { if (mine === latest) b.removeAttribute("aria-busy"); }
}

// one is the report for a single record, made from the whole one. It decides nothing.
function one(r, i) {
  const x = r.results[i], totals = { accept: 0, flag: 0, reject: 0, notChecked: 0 }, by = new Map();
  totals[x.answer === "not_checked" ? "notChecked" : x.answer] = 1;
  for (const f of x.findings) { const c = by.get(f.code) || { ...f, count: 0, seen: [] }; c.count++; c.seen.push([f.where, f.detail].filter(Boolean).join(": ") || x.kind); by.set(f.code, c); }
  return { ...r, warning: "", totals, causes: [...by.values()], lines: r.near[i] };
}

const spaced = (kind) => kind.replace(/([a-z])([A-Z])/g, (_, a, b) => `${a} ${b.toLowerCase()}`);
// place says which record it is, in the words of the file it came from.
const place = (name) => { const s = name.replace(/^Your record(, )?/, "").replace(/^record (\d+)/, (all, n) => (told && rows[n - 1]) || all); return s && s[0].toUpperCase() + s.slice(1); };
const MOST = 200;

// draw shows the answer: a grade for every record, then what was found. at picks one record, or -1 for all of them.
function draw(at) {
  if (!seen) return; // its record is being replaced
  const { r, asOf } = seen, many = r.results.length > 1, now = at < 0 ? r : one(r, at), out = [];
  const each = (c) => { const both = document.createDocumentFragment(); both.append(more(c, "docs/", true), wrong(asOf)(c)); return both; };
  if (told) out.push(el("p", told, "note"));
  let found = answer(many && at < 0 ? { ...now, causes: now.causes.map((c) => ({ ...c, seen: c.seen.map(place) })) } : now, each);
  if (many) {
    const t = r.totals, box = el("section", null, "score"), tally = el("p", null, "counts"), list = el("ol");
    box.setAttribute("aria-label", "Every record");
    for (const [kind, n, what] of [["accept", t.accept, "accepted"], ["flag", t.flag, "flagged"], ["reject", t.reject, "rejected"], ["not_checked", t.notChecked, "not fully checked"]]) if (n || kind !== "not_checked") { const s = el("span"); s.append(shape(kind), el("b", n.toLocaleString("en")), " " + what); tally.append(s); }
    const order = { reject: 0, not_checked: 1, flag: 2, accept: 3 }, all = r.results.map((x, i) => [x, i]).sort((a, b) => order[a[0].answer] - order[b[0].answer] || a[1] - b[1]);
    for (const [x, i] of all.slice(0, MOST)) {
      const li = el("li"), b = button("", "item", () => { draw(i === at ? -1 : i); const again = $("out").querySelector(`[data-at="${i}"]`); if (again) again.focus(); }), name = el("span", spaced(x.kind));
      const from = place(x.record); if (from) name.append(el("small", from));
      b.dataset.at = i; b.setAttribute("aria-pressed", String(i === at)); b.append(shape(x.answer), name, el("span", NAME[x.answer], "mark")); li.append(b); list.append(li);
    }
    box.append(el("h2", `${r.results.length.toLocaleString("en")} records checked`), tally, list);
    if (all.length > MOST) box.append(el("p", `The first ${MOST} are listed, worst first. The findings below cover all of them.`, "soft"));
    out.push(box);
    if (at < 0) found = [...found.filter((n) => !n.classList.contains("answer")), ...(r.causes.length ? [] : [el("p", "No problems found.")])];
    else found.unshift(button("Show all records", "quiet", () => draw(-1)));
  }
  const top = $("out").querySelector(".score ol"), was = top ? top.scrollTop : 0;
  $("out").replaceChildren(...out, ...found, el("p", `Checked against ${r.standard}. ${r.notice}`, "soft"));
  const list = $("out").querySelector(".score ol"); if (list && at >= 0) list.scrollTop = was; else $("out").scrollTop = 0;
  said = [many ? `${r.results.length} records: ${r.totals.accept} accepted, ${r.totals.flag} flagged, ${r.totals.reject} rejected, ${r.totals.notChecked} not fully checked` : NAME[worst(r.totals)], ...now.causes.map((c) => `${c.code}: ${c.title}. ${c.why} Fix: ${c.fix}`), r.notice].join("\n");
  aim(now); if (at >= 0 && !hits.size) hits.set(r.starts[at], "here"); seen.hits = hits;
  fresh(true);
}

// blank is the page before there is anything to check.
function blank() {
  seen = null; told = ""; rows = []; hits = new Map(); lines(); $("old").hidden = true; $("out").classList.remove("stale"); $("copyout").hidden = true; $("note").textContent = "";
  const list = el("ul", null, "means");
  for (const k of ["accept", "flag", "reject", "not_checked"]) { const li = el("li"), w = el("span"); w.append(el("strong", NAME[k]), MEANS[k]); li.append(shape(k), w); list.append(li); }
  $("out").replaceChildren(el("p", "Each record gets one of four answers, with the reason and what to do next."), list);
}

// The record is coloured behind the text box, line by line. A very large record stays plain, so typing never waits.
const TOKEN = /("(?:[^"\\]|\\.)*")(\s*:)?|\b(?:true|false|null)\b|-?\d[\d.eE+-]*/g, PLAIN = 200000;
let hits = new Map();

function painted(line, kind) {
  const out = el("span", null, kind ? `row ${kind}` : "row"); let last = 0;
  for (const m of line.matchAll(TOKEN)) {
    out.append(line.slice(last, m.index), el("span", m[1] || m[0], m[1] ? (m[2] ? "k" : "s") : "n"), m[2] || "");
    last = m.index + m[0].length;
  }
  out.append(line.slice(last) || (last ? "" : "\u200b"));
  return out;
}

function lines() {
  const text = $("record").value, all = text.split("\n"), plain = text.length > PLAIN;
  $("lines").replaceChildren(...all.map((_, i) => el("span", String(i + 1), hits.get(i + 1))));
  $("record").classList.toggle("plain", plain);
  $("paint").replaceChildren(...(plain ? [] : all.map((l, i) => painted(l, hits.get(i + 1)))));
  $("start").hidden = !!text || !!now; for (const id of ["copy", "tidy"]) $(id).hidden = !text;
  follow();
}

function follow() { for (const id of ["lines", "paint"]) $(id).scrollTop = $("record").scrollTop; $("paint").scrollLeft = $("record").scrollLeft; }

// fail says why there is no answer.
function fail(e) {
  seen = null; hits = new Map(); lines(); $("old").hidden = true; $("out").classList.remove("stale");
  $("note").textContent = ""; $("copyout").hidden = true; $("out").replaceChildren(el("p", problem(e)));
}

// fresh compares the record with the answer beside it. An answer about earlier text is faded and says so, until the record is checked again or put back.
function fresh(show) {
  if (!seen) { hits = new Map(); lines(); return; }
  const same = $("record").value === seen.text;
  hits = same ? seen.hits : new Map(); lines();
  $("old").hidden = same; $("out").classList.toggle("stale", !same); $("copyout").hidden = !same;
  $("note").textContent = same ? seen.note : "Changed since the last check.";
  if (same && show) point();
}

// tidy lays JSON out again, one field to a line. It moves white space only: a number keeps its digits, and a field written twice stays, so the check still finds it.
function tidy(text) {
  const parts = /"(?:[^"\\]|\\.)*"|[{}[\],:]|[^ \t\r\n"{}[\],:]+/g; // only the four blanks JSON has may move
  if (/[^ \t\r\n]/.test(text.replace(parts, ""))) throw new Error("a quote mark is not closed");
  let out = "", deep = 0, open = false, word = false;
  const line = () => "\n" + "  ".repeat(deep);
  for (const [t] of text.matchAll(parts)) {
    const was = word;
    word = !"{}[],:".includes(t);
    if (was && word && deep) throw new Error("two values with nothing between them"); // written together they would be another value
    if (t === "}" || t === "]") { deep--; if (!open) out += line(); out += t; open = false; continue; }
    if (open) out += line(); else if (!deep && out) out += "\n"; // records one after another each start on a line
    open = t === "{" || t === "[";
    if (open) deep++;
    out += t === ":" ? ": " : t === "," ? "," + line() : t;
  }
  return out;
}

// aim finds the lines an answer is about.
function aim(r) {
  hits = new Map();
  for (const c of [...r.causes].reverse()) for (const n of r.lines[c.code] || []) hits.set(n, c.answer);
}

// point brings the first marked line into view.
function point() {
  const first = Math.min(...hits.keys()), box = $("record"), tall = parseFloat(getComputedStyle(box).lineHeight);
  if (hits.size && (first * tall < box.scrollTop || (first + 1) * tall > box.scrollTop + box.clientHeight)) { box.scrollTop = Math.max(0, (first - 4) * tall); follow(); }
}

function mark(s) {
  now = s;
  document.querySelectorAll("#cases .item").forEach((b) => b.setAttribute("aria-pressed", String(!!s && b.dataset.code === s.code)));
  $("mine").setAttribute("aria-pressed", String(!s)); $("what").textContent = s ? "Example" : "Your data";
  $("case").value = s ? s.code : "";
}

// unsay fades an answer about a record that is being replaced, and keeps it from being copied.
function unsay() { seen = null; $("old").hidden = true; $("copyout").hidden = true; $("out").classList.add("stale"); }

// own makes what is on screen the person's own data. The address then names no example.
function own() { mark(null); history.replaceState(null, "", location.pathname); }

// pick shows an example. The person's own data waits until they come back to it.
function pick(s, keep) {
  if (!now) kept = { text: $("record").value, told, rows };
  mark(s); told = ""; rows = []; unsay();
  $("record").value = JSON.stringify(s.record, null, 2); $("record").scrollTop = $("record").scrollLeft = 0; hits = new Map(); lines();
  if (!keep) history.replaceState(null, "", "?case=" + s.code); // the address names the case, never a record
  check(s.asOf);
}

function back() {
  if (!now) { $("record").focus(); return; }
  latest++; $("check").removeAttribute("aria-busy"); own(); blank();
  $("record").value = kept.text; ({ told, rows } = kept); lines();
  if (kept.text) check("");
}

$("check").onclick = async () => { await check(now ? now.asOf : ""); if (innerWidth <= 760) $("out").scrollIntoView({ block: "center" }); };
$("record").oninput = () => { told = ""; if (!now && !$("record").value) blank(); else fresh(); };
$("record").onpaste = () => { const b = $("record"); if (now && b.selectionStart === 0 && b.selectionEnd === b.value.length) own(); }; // an example pasted over is the person's own record
$("mine").onclick = back;
$("open2").onclick = () => $("file").click();
$("sample").onclick = () => read(new File(["Card No,Surname,First name,Date of birth,Sex,State,LGA,Phone,Vaccine,Date given,Batch,Expiry\nC-0412,Okafor,Adaeze,01/02/2026,F,Enugu,Aninri,08000000101,Penta 1,15/03/2026,INVENTED-1,31/12/2027\nC-0413,Bello,Musa,03/02/2026,M,Kaduna,Aninri,08000000102,BCG,04/02/2026,INVENTED-2,31/12/2027\nC-0414,Eze,,10/03/2026,F,Enugu,Udi,08000000103,OPV 0,11/03/2026,,\n"], "sample.csv"));
$("again").onclick = () => { $("check").click(); $("check").focus(); };
$("record").onscroll = follow;
$("record").onkeydown = (e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); $("check").click(); } };
$("copy").onclick = () => copy($("copy"), $("record").value, $("record"));
$("copyout").onclick = () => copy($("copyout"), said);
$("tidy").onclick = () => {
  const was = $("record").value, on = seen && was === seen.text;
  let now = "";
  try { now = tidy(was); for (const one of now.split(/\n(?=[{[])/)) JSON.parse(one); } catch { $("note").textContent = "Tidy up works on complete JSON. This was left as it is."; return; }
  if (now === was) { $("note").textContent = "Already tidy."; return; }
  $("record").value = now; fresh();
  if (on) $("check").click(); else $("note").textContent = "Tidied. Only the layout changed."; // the same answer, with its lines marked where they are now
};
$("open").onclick = () => $("file").click();
async function read(f) {
  if (f.size > 20 * 1024 * 1024) { $("note").textContent = "That file is over 20 MB. Split it into smaller files."; return; }
  unsay();
  const mine = ++latest, was = $("record").value, still = () => mine === latest && $("record").value === was;
  $("check").setAttribute("aria-busy", "true"); $("note").textContent = "Reading the file.";
  const over = () => { if (mine === latest) { $("check").removeAttribute("aria-busy"); $("note").textContent = "The file was not opened, because the record changed. Open it again."; } };
  try {
    let read = false;
    if (/\.(nd)?json$/i.test(f.name)) { const text = await f.text(); if ((read = still())) { $("record").value = text; told = ""; rows = []; hits = new Map(); lines(); } } else await turn(f, () => (read = still()));
    if (!read) { over(); return; }
  } catch (e) { if (!still()) { over(); return; } latest++; $("check").removeAttribute("aria-busy"); fail(e); return; } // what was there stays
  own();
  check("");
}
$("file").onchange = (e) => { const f = e.target.files[0]; e.target.value = ""; if (f) read(f); };
let over = 0; // entering a child counts as leaving its parent
const lift = (n) => { over = n; $("drop").classList.toggle("over", n > 0); };
addEventListener("dragenter", (e) => { if (e.dataTransfer.types.includes("Files")) lift(over + 1); });
addEventListener("dragleave", () => lift(Math.max(0, over - 1)));
addEventListener("dragover", (e) => { if (e.dataTransfer.types.includes("Files")) e.preventDefault(); });
addEventListener("drop", (e) => { lift(0); if (e.dataTransfer.files.length) { e.preventDefault(); read(e.dataTransfer.files[0]); } }); // anywhere on the page, so a near miss does not leave it
$("case").onchange = (e) => { const s = cases.find((x) => x.code === e.target.value); if (s) pick(s); else back(); };
$("find").oninput = (e) => {
  const want = e.target.value.trim().toLowerCase(); let any = false;
  document.querySelectorAll("#cases section").forEach((g) => { let some = false; g.querySelectorAll(".item").forEach((b) => { b.hidden = !b.dataset.words.includes(want); some = some || !b.hidden; }); g.hidden = !some; any = any || some; });
  $("none").hidden = any;
};
mark(null); blank();
(async () => {
  try {
    const res = await fetch("api/situations"); cases = await res.json();
    const name = res.headers.get("X-Harmattan-Name"); remember(res.headers.get("X-Harmattan-Role") || "");
    if (name) $("kept").textContent = `Signed in as ${name}. Your team's server checks the record and keeps only its totals and rule codes, under your name.`;
    const first = el("option", "Your own data"); first.value = ""; $("case").append(first);
    for (const [area, name] of Object.entries(AREA)) {
      const box = el("section"), group = el("optgroup"); group.label = name; box.append(el("h3", name));
      for (const s of cases.filter((x) => x.area === area)) {
        const b = button("", "item", () => pick(s)), o = el("option", s.title); o.value = s.code; group.append(o);
        b.dataset.code = s.code; b.dataset.words = `${s.title} ${s.code}`.toLowerCase();
        b.append(shape(s.expect), el("span", s.title), el("span", `. Answer: ${NAME[s.expect]}`, "sr")); box.append(b);
      }
      $("cases").append(box); $("case").append(group);
    }
    const none = el("p", "No example has those words.", "hint"); none.id = "none"; none.hidden = true; $("cases").append(none);
    const want = new URLSearchParams(location.search).get("case");
    const named = cases.find((s) => s.code === want); if (named) pick(named, true);
    const on = document.querySelector("#cases [aria-pressed=true]"); if (on) on.scrollIntoView({ block: "nearest" });
  } catch (e) { $("out").replaceChildren(el("p", problem(e))); }
})();
