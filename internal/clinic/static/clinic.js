"use strict";
const ENDS = { waiting: "Waiting to send", sent: "Sent", staff: "Held for staff", found: "Found at the exchange", checked: "Checked, not sent" };
const shown = new Map(), seen = new Set();
let trouble = "", codes = [];

// Red when something was stopped, amber when it went through with a flag. The shape and the words say the same.
// A line has no colour until its end is known, so it never turns from green to red.
const refused = (j) => j.state === "staff" && (j.answer === "accept" || j.answer === "flag"); // Harmattan took it, the exchange did not
const tone = (j) => (j.state === "waiting" ? "wait" : refused(j) ? "reject" : j.answer);
const copier = (what, about, from) => { const b = button("Copy", "copy", async () => { try { copy(b, await what(), from); } catch (e) { trouble = problem(e); show(); } }); b.setAttribute("aria-label", "Copy " + about); return b; };

// draw makes one line of the log: when, who, what, Harmattan's answer, and where the record went. The line opens to show the record.
function draw(j) {
  const kind = tone(j), li = el("li", null, "entry " + kind), d = el("details"), line = el("summary"), badge = el("span", null, "badge");
  if (kind !== "wait" && !refused(j)) badge.append(shape(kind));
  badge.append(j.answer ? NAME[j.answer] : "Checking");
  if (refused(j)) badge.classList.add("plain");
  const when = el("time", new Date(j.at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" })), end = el("span", refused(j) ? "Refused" : ENDS[j.state], refused(j) ? "end bad" : "end");
  const more = [j.tries > 1 && `${j.tries} tries`, j.kept !== null && `${j.kept} records kept`].filter(Boolean).join(", ");
  if (more) end.append(el("small", more));
  line.append(when, el("span", j.who || "Example", "who"), el("span", j.title, "what"), badge, end);
  const record = async () => JSON.stringify(await ask("api/record?id=" + j.id), null, 2);
  d.append(line);
  d.ontoggle = async () => {
    if (!d.open || d.querySelector(".code")) return;
    try {
      const text = await record(), box = el("div", null, "code"), pre = el("pre", text);
      pre.tabIndex = 0;
      box.append(pre, copier(() => text, "the record", pre)); d.append(box);
    } catch (e) { d.append(el("p", problem(e))); }
  };
  li.append(d);
  for (const r of j.reasons) {
    const box = el("div", null, "why"), p = el("p");
    if (r.rule) p.append(el("code", r.rule), " ");
    p.append(r.text);
    if (r.rule) { const a = el("a", "Read about this rule"); a.href = `../docs/rules/${r.rule.toLowerCase()}`; a.target = "_blank"; a.rel = "noopener"; a.append(el("span", " (opens a new tab)", "sr")); p.append(" ", a); }
    box.append(p, copier(() => (r.rule ? `${r.rule}: ${r.text}` : r.text), "this finding"));
    li.append(box);
  }
  if (j.asExpected === false) li.append(el("p", "This is not what the scenario expects. Something may still be switched on: look under Bugs, and at Make something go wrong on the Exchange page.", "odd"));
  return li;
}

async function show() {
  let all;
  try { all = await ask("api/jobs"); } catch (e) { $("tally").dataset.text = ""; $("tally").replaceChildren(el("span", problem(e), "odd")); return; }
  const keep = new Set(all.map((j) => j.id));
  for (const [id, x] of shown) if (!keep.has(id)) { x.li.remove(); shown.delete(id); }
  $("cols").hidden = !all.length;
  if (!all.length) seen.clear();
  if (!all.length) $("jobs").replaceChildren(el("li", "Nothing yet. Press Play and patients come in one after another, or pick a scenario yourself.", "hint"));
  else if (!shown.size) $("jobs").replaceChildren();
  for (const j of [...all].reverse()) {
    const now = JSON.stringify(j), was = shown.get(j.id);
    if (was && was.now === now) continue;
    if (!was && !j.tries && !seen.has(j.id)) { seen.add(j.id); continue; } // most are answered within a moment, so they come in once, finished
    const li = draw(j);
    if (was) {
      const old = was.li.querySelector("details"), next = li.querySelector("details"), text = old.querySelector(".code");
      if (text) next.append(text); // an opened record stays open, and is not fetched again
      next.open = old.open;
      was.li.replaceWith(li);
    } else $("jobs").prepend(li);
    shown.set(j.id, { now, li });
  }
  const n = (test) => all.filter(test).length, judged = n((j) => j.asExpected !== undefined), right = n((j) => j.asExpected);
  const counts = [["accept", "accepted"], ["flag", "flagged"], ["reject", "rejected"], ["not_checked", "not fully checked"], ["wait", "waiting"]].map(([k, what]) => [n((j) => (k === "wait" ? j.state === "waiting" && j.tries > 0 : tone(j) === k)), what, k]).filter((c) => c[0] || ["accept", "flag", "reject"].includes(c[2]));
  if (judged) counts.push([`${right} of ${judged}`, "as expected", right < judged ? "reject" : ""]);
  const text = trouble || counts.join("|");
  if ($("tally").dataset.text === text) return;
  $("tally").dataset.text = text;
  $("tally").replaceChildren(...(trouble ? [el("span", trouble, "odd")] : counts.map(([many, what, look]) => { const s = el("span", null, look); s.append(el("b", String(many)), " " + what); return s; })));
}

// press runs what a button does, and says so when it can't.
const press = (b, what) => async (e) => {
  if (e) e.preventDefault();
  b.setAttribute("aria-busy", "true");
  try { await what(); trouble = ""; } catch (x) { trouble = problem(x); } finally { b.removeAttribute("aria-busy"); }
  show(); setTimeout(show, 400);
};
const seed = () => ($("who").value === "new" ? { seed: Math.floor(Math.random() * 1e6) } : {});
const item = (title, what) => { const b = button("", "item"); b.append(el("span", title)); b.onclick = press(b, what); return b; };

(async () => {
  try {
    for (const g of await ask("api/scenarios")) {
      $("scenarios").append(el("h3", g.group), ...g.all.map((s) => item(s.title, () => ask("api/scenarios", { code: s.code, ...seed() }))));
      codes.push(...g.all.map((s) => s.code));
    }
    $("bugs").append(...(await ask("api/bugs")).map((b) => {
      const label = el("label", null, "tick"), tick = el("input");
      tick.type = "checkbox"; tick.checked = b.on; label.append(tick, el("span", b.what));
      tick.onchange = press(tick, () => ask("api/bugs", { code: b.code, on: tick.checked }));
      return label;
    }));
  } catch (e) { trouble = problem(e); }
})();
$("all").onclick = press($("all"), async () => { for (const code of codes) await ask("api/scenarios", { code, ...seed() }); });
// The day plays on the clinic's side, so it goes on while the person looks at the exchange.
let playing = false;
const today = async () => {
  const d = await ask("api/day");
  playing = d.playing; $("far").hidden = !d.fault; if ($("far").firstChild.textContent !== d.fault) $("far").firstChild.textContent = d.fault;
  playButton($("day"), playing); $("tally").setAttribute("aria-live", playing ? "off" : "polite");
};
$("day").onclick = press($("day"), async () => { await ask("api/day", { on: !playing }); await today(); });
today().catch(() => {}); setInterval(() => { if (!document.hidden) today().catch(() => {}); }, 1000);
$("clear").onclick = press($("clear"), async () => { await ask("api/clear", {}); for (const b of $("bugs").querySelectorAll("input")) b.checked = false; });
$("copy").onclick = async () => { try { copy($("copy"), JSON.stringify((await ask("api/jobs")).reverse().map(({ at, who, title, state, answer, reasons, asExpected }) => ({ at, who, title, state, answer, reasons, asExpected })), null, 2)); } catch (e) { trouble = problem(e); show(); } };

const typed = (f) => Object.fromEntries([...new FormData(f)].filter((x) => x[1]));
const send = (id, what) => { $(id).onsubmit = (e) => press(e.submitter, () => what(typed(e.target)))(e); };
send("invent", (v) => ask("api/invent", { n: Number(v.n), seed: Number(v.seed), kind: v.kind }));
send("own", (v) => ask("api/jobs", v));
const day = (n) => new Date(Date.now() + n * 864e5).toISOString().slice(0, 10);
$("birthDate").value = day(-300); $("expiry").value = day(400);
show(); setInterval(() => { if (!document.hidden) show(); }, 1000);
