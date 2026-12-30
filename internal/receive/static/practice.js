"use strict";
let drawn = "", turn = 0, hasKey = false, titles = null, was = "", ended = "", chosen = 0;
const before = {};
const rows = new Map(); // the requests already on screen
let from = "app", last = null; // whose requests are shown, and the newest state

function lost(e) {
  drawn = "";
  $("now").replaceChildren(el("p", problem(e), "said"));
}

// turn counts what the person changed. An answer asked for before the newest change is old, and is not shown.
async function set(body, path = "api/practice", tell = lost) {
  const mine = ++turn;
  ended = "";
  try { const s = await ask(path, body); if (mine === turn) draw(s); } catch (e) { drawn = ""; tell(e); }
}

const SAID = { 0: ["No answer", "The line closed without an answer. The sender cannot know whether the record was saved."], 200: ["Taken", "The exchange did what was asked."], 201: ["Saved", "The exchange saved the record."], 400: ["Not a record", "What came was not a complete FHIR record."], 401: ["Sign-in needed", "The request carried no usable token."], 404: ["Not found", "The exchange has nothing at this address."], 412: ["Out of date", "The change was made from an old version."], 413: ["Too big", "It was over 5 MB."], 422: ["Refused", "The exchange read the record and would not keep it."], 429: ["Busy", "The exchange asked the sender to wait."], 503: ["Down", "The exchange could not take it."] };
const tone = (e) => (!e.status || e.status >= 400 ? "reject" : e.rules.length ? "flag" : "accept");
const took = (ms) => (ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(1)} s`);

// entry is one line of the traffic log. It opens to show all that is kept about the request, which is never what the record says.
function entry(e, s) {
  const [word, means] = SAID[e.status] || [e.status < 400 ? "Taken" : "Refused", ""], li = el("li", null, "entry " + tone(e)), d = el("details"), line = el("summary"), badge = el("span", null, "badge");
  badge.append(shape(tone(e)), `${e.status || ""} ${tone(e) === "flag" ? "Flagged" : word}`.trim());
  line.append(el("time", new Date(e.at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" })), el("code", `${e.method} ${e.path === "/" || e.path.includes(" ") ? "" : "/"}${e.path}`, "who"), el("span", e.sent || "Nothing", "what"), badge, el("span", took(e.millis), "end"));
  const facts = el("dl", null, "facts"), put = (k, ...v) => { const dd = el("dd"); dd.append(...v); facts.append(el("dt", k), dd); };
  put("Answer", `${means}${e.rules.length && e.status && e.status < 400 ? " It has something to follow up." : ""}`);
  const f = s.faults.find((x) => x.code === e.fault);
  if (f) put("Switched on", `${f.title}. Good software: ${f.good[0].toLowerCase()}${f.good.slice(1)}`);
  for (const code of e.rules) { const [title, fix] = s.rules[code] || ["", ""]; put("Rule", el("strong", code), title ? ` ${title}. Fix: ${fix}` : ""); }
  if (["POST", "PUT", "PATCH"].includes(e.method)) put("Repeats", e.guarded ? "Safe to send again. The exchange keeps one copy." : "Not guarded. Sent twice, it could be kept twice. Add If-None-Exist.");
  if (e.size) put("Size", e.size < 1024 ? `${e.size} bytes` : `${(e.size / 1024).toFixed(1)} KB`);
  d.append(line, facts); li.append(d);
  return li;
}

function draw(s) {
  const next = JSON.stringify(s);
  if (next === drawn) return;
  drawn = next;
  if (!titles) { // made once, so a click is never lost to an update
    const all = [{ code: "", title: "Nothing. All is well" }, ...s.faults];
    titles = Object.fromEntries(all.map((f) => [f.code, f.title]));
    $("faults").append(...all.map((f) => { const b = button("", "item", () => set({ fault: f.code, times: Number($("times").value) })); b.append(el("span", f.title)); b.dataset.fault = f.code; return b; }));
  }
  for (const b of $("faults").children) b.setAttribute("aria-pressed", String(b.dataset.fault === s.fault));
  if (was && !s.fault && turn === chosen) ended = titles[was];
  was = s.fault; chosen = turn;
  const on = s.faults.find((f) => f.code === s.fault), box = el("div", null, "state " + (on ? "flag" : "accept")), said = el("p");
  box.append(shape(on ? "flag" : "accept"), said);
  if (on) said.append(el("strong", on.title + (s.left ? `, for the next ${s.left} request${s.left > 1 ? "s" : ""}. ` : ", until you switch it off. ")), "Good software: " + on.good[0].toLowerCase() + on.good.slice(1));
  else said.append(el("strong", "The exchange is working. "), ended ? `"${ended}" was set for a few requests, and they have come. To keep it on, choose "Until I switch it off".` : "Every request below is answered as a real exchange would.");
  if ($("now").textContent !== box.textContent) $("now").replaceChildren(box); // drawn again only when it says something new
  $("own").hidden = !!s.inFrontOf;
  if (s.inFrontOf) $("about").textContent = "Requests pass through here to your test system, " + s.inFrontOf + ". Make something go wrong between them, and see how the software that sent them copes.";
  $("strict").checked = s.strict; $("signin").checked = s.signIn;
  if (s.hasKey !== hasKey) { hasKey = s.hasKey; $("haskey").textContent = hasKey ? "A key is in use." : ""; }
  const body = $("log").querySelector("ol"), first = !rows.size, keep = new Set();
  for (const e of [...s.log].reverse()) { // oldest first, so the newest ends on top; lines already there stay as they are, open or not
    const id = e.n + e.at; keep.add(id);
    if (rows.has(id)) continue;
    const r = entry(e, s), same = [e.status, e.fault, e.sent, e.rules].join();
    r.querySelector("details").open = tone(e) !== "accept" && same !== before[e.from]; // what went wrong shows itself; the same thing again stays one line
    before[e.from] = same;
    r.dataset.from = e.from;
    if (!first) r.classList.add("new");
    rows.set(id, r); body.prepend(r);
  }
  for (const [id, r] of rows) if (!keep.has(id)) { r.remove(); rows.delete(id); }
  last = s; mine();
  $("count").textContent = s.inFrontOf ? "" : `${s.records} record${s.records === 1 ? "" : "s"} held`;
}

// Each sender has a log of its own. The tabs choose one, and count what came in the others.
const WHO = { clinic: ["From the demo clinic", "Nothing from the clinic yet. Press Play, and each request shows here."], app: ["From your own app", "Nothing from your app yet. Send to the address above, and each request shows here."] };
function mine() {
  if (!last) return;
  const log = last.log.filter((e) => e.from === from);
  for (const r of rows.values()) r.hidden = r.dataset.from !== from;
  for (const who in WHO) { const n = last.log.filter((e) => e.from === who).length, c = $("n-" + who); c.textContent = n || ""; c.hidden = !n; }
  $("whose").textContent = WHO[from][0]; $("empty").textContent = WHO[from][1];
  document.querySelectorAll("[data-signed]").forEach((x) => { x.hidden = !last.signIn; });
  $("tally").replaceChildren(...(log.length ? [["accept", "taken"], ["flag", "flagged"], ["reject", "failed"]] : []).map(([k, what]) => { const x = el("span", null, k); x.append(el("b", String(log.filter((e) => tone(e) === k).length)), " " + what); return x; }));
  $("notes").replaceChildren(...last.notes.filter((n) => n.from === from).map((n) => el("li", n.text)));
  $("copylog").hidden = $("log").hidden = !log.length; $("empty").hidden = !!log.length;
}
for (const who in WHO) $("tab-" + who).addEventListener("click", () => {
  from = who; mine();
  for (const r of rows.values()) r.classList.remove("new");
  try { sessionStorage.setItem("harmattan-from", who); } catch { /* private window */ }
});

let kept = ""; // the tab chosen before the page was opened again
try { kept = sessionStorage.getItem("harmattan-from") || ""; } catch { /* private window */ }
if (!WHO[kept] || (kept === "clinic" && !document.body.dataset.demo)) kept = "";
if (kept) $("tab-" + kept).click();

if (!document.body.dataset.demo) { $("who").hidden = true; $("send-is").textContent = "Connect your app"; } // one sender, so nothing to choose
if (document.body.dataset.demo) {
  $("tab-clinic").hidden = $("elsewhere").hidden = false; if (!kept) $("tab-clinic").click();
  let on = false;
  const today = (d) => { on = d.playing; playButton($("play"), on); $("day").textContent = d.waiting ? `The clinic has ${d.waiting} waiting to send, and keeps trying.` : on ? "The clinic is open and sending patients." : "The clinic is quiet. Press Play to send it patients."; if (d.held) $("day").textContent += ` It kept back ${d.held} with mistakes.`; };
  const look = async () => { if (document.hidden) return; try { today(await ask("../clinic/api/day")); } catch { /* the exchange itself says when Harmattan has stopped */ } };
  $("play").onclick = async () => { try { await ask("../clinic/api/day", { on: !on }); } catch (e) { lost(e); } look(); };
  look(); setInterval(look, 1000);
}

// Changing how long also changes the fault that is on.
$("times").onchange = () => { if (was) set({ fault: was, times: Number($("times").value) }); };

$("address").textContent = new URL("fhir", location.href).href;
$("token").textContent = new URL("auth/token", location.href).href;
$("curl").textContent = `curl -H 'Content-Type: application/fhir+json' -d '{"resourceType":"Patient","name":[{"family":"Okafor","given":["Adaeze"]}],"gender":"female","birthDate":"2026-02-01"}' ${$("address").textContent}/Patient`;
$("ask").textContent = `curl -u practice-app:practice-only -d grant_type=client_credentials ${$("token").textContent}`;
document.querySelectorAll("[data-from]").forEach((b) => { b.onclick = () => copy(b, $(b.dataset.from).textContent, $(b.dataset.from)); });
$("copy").onclick = () => copy($("copy"), $("address").textContent, $("address"));
$("strict").onchange = (e) => set({ strict: e.target.checked });
$("signin").onchange = (e) => set({ signIn: e.target.checked });
$("addkey").onclick = () => { // the message stays by the box, and the box never keeps a key
  const say = (e) => { $("haskey").textContent = e.message; };
  let key;
  try { key = JSON.parse($("key").value); } catch { say(new Error("Paste one public key as a JWK.")); return; }
  $("key").value = ""; hasKey = false;
  set({ key }, "api/practice", say);
};
$("copylog").onclick = async () => { try { copy($("copylog"), JSON.stringify((await ask("api/practice")).log.filter((e) => e.from === from), null, 2)); } catch (e) { lost(e); } };
$("reset").onclick = () => set({}, "api/practice/reset");
const watch = async () => { if (document.hidden) return; const mine = turn; try { const s = await ask("api/practice"); if (mine === turn) draw(s); } catch (e) { if (mine === turn) lost(e); } };
watch(); setInterval(watch, 1000);
