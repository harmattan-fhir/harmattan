"use strict";
// The team page: who may sign in, what they did, and the problems that come up most. It draws only names, totals and rule codes.
const KINDS = ["accept", "flag", "reject", "not_checked"], SERVER = "someone at the server", LINES = 100;
let events = [], rules = new Map(), rule = "", shownLines = LINES;

const many = (n, one, more) => `${n.toLocaleString("en")} ${n === 1 ? one : more || one + "s"}`;
const checked = (e) => e.did === "checked records";
const sum = (all) => { const t = {}; for (const m of all) for (const [k, n] of Object.entries(m || {})) t[k] = (t[k] || 0) + n; return t; };
const total = (t) => KINDS.reduce((n, k) => n + (t[k] || 0), 0);
const by = (e) => (e.who === SERVER ? "At the server" : e.who);

// what says one line of history in words.
function what(e) {
  if (checked(e)) return `Checked ${many(total(e.records || {}), "record")}`;
  if (e.did === "added a user") return `Added ${e.to} as a ${e.role}`;
  if (e.did === "changed a role") return `Made ${e.to} a ${e.role}`;
  if (e.did === "removed a user") return `Removed ${e.to}`;
  return e.did.charAt(0).toUpperCase() + e.did.slice(1);
}

const found = () => {
  const who = $("who").value, days = Number($("when").value), kind = $("what").value, from = days && Date.now() - days * 864e5;
  return events.filter((e) => (!who || e.who === who) && (!from || Date.parse(e.at) >= from) && (!rule || (e.rules || {})[rule])
    && (!kind || (kind === "checks" && checked(e)) || (kind === "problems" && Object.keys(e.rules || {}).length > 0) || (kind === "changes" && Boolean(e.to))));
};

// line is one entry. A check opens to show its totals and each rule that spoke.
function line(e) {
  const isCheck = checked(e), t = e.records || {}, li = el("li", null, "entry"), answers = el("span", null, "answers");
  const row = el(isCheck ? "summary" : "div", null, "line"), when = el("time", new Date(e.at).toLocaleString([], { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }));
  when.dateTime = e.at; when.title = new Date(e.at).toLocaleString([], { dateStyle: "full", timeStyle: "medium" });
  for (const k of KINDS.filter((x) => t[x])) { const one = el("span"); one.title = NAME[k]; one.append(shape(k), t[k].toLocaleString("en"), el("span", ` ${NAME[k]}. `, "sr")); answers.append(one); }
  row.append(when, el("span", by(e), "who"), el("span", what(e), "what"), answers);
  if (!isCheck) { li.append(row); return li; }
  const d = el("details"); d.append(row);
  d.ontoggle = () => {
    if (!d.open || d.children.length > 1) return;
    const why = (...of) => { const box = el("div", null, "why"), p = el("p"); p.append(...of); box.append(p); d.append(box); };
    if (!Object.keys(e.rules || {}).length) why("No rule had anything to say.");
    for (const [code, n] of Object.entries(e.rules || {}).sort((a, b) => b[1] - a[1])) why(el("code", code), " ", title(code), n > 1 ? `, ${n.toLocaleString("en")} times` : "", " ", ...about(code));
  };
  li.append(d);
  return li;
}

const title = (code) => (rules.get(code) || {}).title || "This rule is no longer in use";
// about leads to a rule's page. A facility's own rules have none.
function about(code) {
  const r = rules.get(code);
  if (!r || r.from) return [];
  const a = el("a", "Read about this rule"); a.href = `docs/rules/${code.toLowerCase()}`; a.target = "_blank"; a.rel = "noopener"; a.append(el("span", " (opens a new tab)", "sr"));
  return [a];
}

function draw() {
  const list = found(), checks = list.filter(checked), t = sum(checks.map((e) => e.records));
  const count = (n, text, look) => { const s = el("span", null, look); s.append(el("b", n.toLocaleString("en")), " " + text); return s; };
  $("tally").replaceChildren(count(checks.length, checks.length === 1 ? "check" : "checks"), count(total(t), total(t) === 1 ? "record" : "records"),
    ...[["accept", "accepted"], ["flag", "flagged"], ["reject", "rejected"], ["not_checked", "not fully checked"]].filter(([k]) => k !== "not_checked" || t[k]).map(([k, word]) => count(t[k] || 0, word, k)));
  $("cols").hidden = !list.length; $("save").hidden = !list.length;
  $("log").replaceChildren(...list.slice(0, shownLines).map(line));
  if (!list.length) $("log").append(el("li", events.some(checked) ? "Nothing matches. Choose something else under Show." : "No checks yet. Each one made on this page will show here.", "hint"));
  if (list.length > shownLines) { const li = el("li", null, "hint"); li.append(button(`Show ${Math.min(LINES, list.length - shownLines)} more`, "quiet", () => { const at = shownLines; shownLines += LINES; draw(); const next = $("log").children[at], to = next && next.querySelector("summary"); (to || $("log")).focus(); })); $("log").append(li); }
}

// problems lists the rules that spoke most in what is shown. Choosing one shows only the checks it spoke in.
function problems() {
  const was = rule; rule = "";
  const top = Object.entries(sum(found().map((e) => e.rules))).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
  if (top.some(([code]) => code === was)) rule = was;
  const list = top.slice(0, 5), mine = top.find(([code]) => code === rule);
  if (mine && !list.includes(mine)) list.push(mine);
  $("noproblems").hidden = list.length > 0;
  $("problems").replaceChildren(...list.map(([code, n]) => {
    const b = button("", "item", () => { rule = rule === code ? "" : code; for (const x of $("problems").children) x.setAttribute("aria-pressed", String(x.dataset.code === rule)); shownLines = LINES; draw(); });
    b.dataset.code = code; b.title = code; b.setAttribute("aria-pressed", String(rule === code)); b.append(el("span", title(code)), el("b", n.toLocaleString("en")), el("span", n === 1 ? " time" : " times", "sr")); return b;
  }));
}

function people(list) {
  $("people").replaceChildren(...list.map((p) => {
    const li = el("li"), name = el("span", p.name), last = events.find((e) => e.who === p.name && checked(e));
    name.append(el("small", last ? `Last check ${new Date(last.at).toLocaleDateString([], { day: "numeric", month: "short", year: "numeric" })}` : "No recent checks"));
    li.append(name, p.role === "manager" ? "Manager" : "Checker"); return li;
  }));
}

// csv is what is shown, for a spreadsheet. A cell that could start a formula is made plain text.
function csv() {
  const cell = (v) => { const s = String(v ?? ""), safe = /^[=+\-@\t\r]/.test(s) ? "'" + s : s; return /[",\n\r]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe; };
  const rows = found().map((e) => [e.at, by(e), what(e), ...KINDS.map((k) => (checked(e) ? (e.records || {})[k] || 0 : "")), Object.entries(e.rules || {}).map(([c, n]) => `${c} ${n}`).join("; "), e.rulesId]);
  return [["Time (UTC)", "Who", "What happened", "Accepted", "Flagged", "Rejected", "Not fully checked", "Rules and how often", "Rule set"], ...rows].map((r) => r.map(cell).join(",")).join("\r\n") + "\r\n";
}
$("save").onclick = () => {
  const a = el("a"); a.href = URL.createObjectURL(new Blob(["\ufeff" + csv()], { type: "text/csv" })); a.download = `harmattan-history-${new Date().toISOString().slice(0, 10)}.csv`;
  a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 1000);
};
for (const id of ["who", "when", "what"]) $(id).onchange = () => { shownLines = LINES; problems(); draw(); };

(async () => {
  try {
    const out = await ask("api/history");
    rules = new Map((await ask("api/rules")).rules.map((r) => [r.code, r]));
    events = out.events; remember(out.you.role);
    const names = [...new Set([...out.people.map((p) => p.name), ...events.map((e) => e.who).filter((n) => n !== SERVER)])].sort();
    $("who").append(...names.map((n) => new Option(n, n)));
    if (events.some((e) => e.who === SERVER)) $("who").append(new Option("At the server", SERVER));
    $("you").textContent = `Signed in as ${out.you.name}, ${out.you.role}.` + (events.length >= 500 ? " Showing the last 500 lines." : "") + (out.unreadable ? ` ${many(out.unreadable, "damaged line")} left out.` : "");
    people(out.people); problems(); draw();
  } catch (e) { $("tally").replaceChildren(el("span", problem(e), "odd")); $("main").classList.add("closed"); }
})();
