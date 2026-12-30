// Takes the pictures of the website and the README again, from the real program doing real work:
//   go build -o /tmp/harmattan ./cmd/harmattan && node brand/src/screens.mjs /tmp/harmattan
// It needs Google Chrome and Node 22 or later. Every patient is invented. Pictures go to brand/screens/ and docs/images/.
// They are what the program shows: a picture may be a part of a page, but no answer or note is taken out of it.
// Only the phone picture hides the buttons around the record, so that the record and its answer fit.
import { execFileSync, spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const program = process.argv[2], chrome = process.env.CHROME ?? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
if (!program) { console.error("Name the harmattan program to photograph."); process.exit(2); }
const root = new URL("../../", import.meta.url).pathname, out = join(root, "brand/screens"), work = mkdtempSync(join(tmpdir(), "harmattan-screens-"));
mkdirSync(out, { recursive: true });
const nap = (ms) => new Promise((r) => setTimeout(r, ms));
const env = { ...process.env, HARMATTAN_COUNTS: "off" }, running = [];
const start = (cmd, args) => { const p = spawn(cmd, args, { stdio: "ignore", env }); running.push(p); return p; };
const up = async (url) => { for (let i = 0; i < 120; i++) { try { return await (await fetch(url)).json(); } catch { await nap(250); } } throw new Error("nothing answered at " + url); };
const CHECK = "http://localhost:4971", DEMO = "http://localhost:4972", EXCHANGE = DEMO + "/exchange";

try {
  start(program, ["serve", "--port", "4971"]);
  start(program, ["demo", "--port", "4972"]);
  start(chrome, ["--headless=new", "--disable-gpu", "--hide-scrollbars", "--remote-debugging-port=4973", `--user-data-dir=${join(work, "chrome")}`, "about:blank"]);
  const cases = await up(CHECK + "/api/situations"), tabs = await up("http://127.0.0.1:4973/json");
  await up(EXCHANGE + "/api/practice");
  const ws = new WebSocket(tabs.find((t) => t.type === "page").webSocketDebuggerUrl), waiting = new Map(); let id = 0;
  await new Promise((r) => { ws.onopen = r; });
  ws.onmessage = (e) => { const d = JSON.parse(e.data); if (d.id) { waiting.get(d.id)(d.result ?? d); waiting.delete(d.id); } };
  const send = (method, params = {}) => new Promise((r) => { waiting.set(++id, r); ws.send(JSON.stringify({ id, method, params })); });
  const run = async (expression) => { const r = await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? "the page failed"); return r.result.value; };
  await send("Page.enable");
  let choice;
  const open = async (url, width, height, theme = "dark", scale = 2) => {
    if (choice) await send("Page.removeScriptToEvaluateOnNewDocument", { identifier: choice });
    choice = (await send("Page.addScriptToEvaluateOnNewDocument", { source: `try { localStorage.setItem("harmattan-theme", "${theme}") } catch {}` })).identifier;
    await send("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: theme }, { name: "prefers-reduced-motion", value: "reduce" }] });
    await send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: scale, mobile: false });
    await send("Page.navigate", { url }); await nap(900); await run("document.fonts.ready.then(() => 1)");
  };
  const answered = async () => { for (let i = 0; i < 80; i++) { if (await run(`!!document.querySelector("#out .cause .fix")`)) return; await nap(150); } throw new Error("the checker did not answer"); };
  const take = async (name, clip, tall) => {
    const p = await send("Page.captureScreenshot", { format: "webp", quality: 74, captureBeyondViewport: !!tall, ...(clip ? { clip: { ...clip, scale: 1 } } : {}) });
    const b = Buffer.from(p.data, "base64"); writeFileSync(join(out, name + ".webp"), b); console.info(name, `${b.length >> 10} KB`);
  };
  // around is the box that holds every element named, with some room.
  const around = (list, room = 0) => run(`(() => { const b = ${JSON.stringify(list)}.map((q) => document.querySelector(q).getBoundingClientRect()); const x = Math.min(...b.map((r) => r.left)) - ${room}, y = Math.min(...b.map((r) => r.top)) - ${room}; return { x, y, width: Math.max(...b.map((r) => r.right)) - x + ${room}, height: Math.max(...b.map((r) => r.bottom)) - y + ${room} }; })()`);

  // 1. The checker: the whole window, and on a phone.
  await open(CHECK + "/", 1300, 740); await run(`document.querySelector("#sample").click()`); await answered(); await nap(600); await take("check");
  // The phone picture keeps the story and leaves out the tools: the first nine lines, the marked one, and the answer.
  await open(CHECK + "/?case=wrong-state", 390, 1500); await answered();
  await run(`(() => { const s = document.createElement("style"); s.textContent = ".pickcase,.status,#tidy,#open,.pane:last-child>header{display:none!important}.work.three .pane>header{flex-wrap:nowrap}.work.three .pane>header h1{flex:1;order:0}.work.three .pane>header button{flex:none}.editor{flex:none;height:204px;grid-template-rows:204px;box-shadow:none!important}.editor pre,.editor textarea{font-size:13px;line-height:21px}.editor>pre,.write>*{padding-top:14px}"; document.head.append(s); })()`); await nap(300);
  { const b = await around([".pane:nth-child(2)", "#out .answer", "#out .cause .fix"]); await take("check-phone", { ...b, height: b.height + 8 }, true); }

  // 2. A dose dated before the child was born: the line, and the answer.
  await open(CHECK + "/?case=dose-before-birth", 1300, 760); await answered(); await run(`document.querySelector("#out .score .item").click()`); await nap(300);
  const editor = await around([".pane:nth-child(2)"]);
  await take("rule-line", { x: editor.x, y: editor.y, width: editor.width, height: 372 });
  { const a = await around(["#out .answer", "#out .cause .fix"], 22); await take("rule-answer", { ...a, y: a.y + 12, height: a.height - 26 }); }

  // 3. The command line, on a folder with the same mistakes.
  mkdirSync(join(work, "records"));
  for (const c of ["unnamed-baby", "wrong-state", "dose-before-birth"]) writeFileSync(join(work, "records", c + ".json"), JSON.stringify(cases.find((x) => x.code === c).record, null, 2));
  let said = ""; try { said = execFileSync("script", ["-q", "/dev/null", program, "check", "records"], { cwd: work, env, encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }); } catch (e) { said = e.stdout; } // exit 1 means something to fix
  said = said.replace(/^[^]*?Loading the health standard\.\.\.\r?\n?/, "").replace(/\r/g, "").replace(/^(\s*\x1b\[K)*/, "");
  const classes = (c) => { const rgb = c.includes("38;2;160;125;255"); return c.replace("38;2;160;125;255", "").split(";").filter(Boolean).map((n) => "c" + n).concat(rgb ? "name" : []).join(" "); };
  const safe = said.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/\x1b\[([\d;]*)m/g, (_, c) => (c === "0" ? "</b>" : `<b class="${classes(c)}">`)); // every colour as the program sent it
  if (!safe.includes("NG-VAX-004")) throw new Error("the command did not say what was expected");
  const font = readFileSync(join(root, "internal/look/static/archivo.woff2")).toString("base64");
  writeFileSync(join(work, "terminal.html"), `<!doctype html><meta charset="utf-8"><style>@font-face{font-family:A;src:url(data:font/woff2;base64,${font})}body{margin:0;background:#0F0D13;color:#EDEAF2;font:13.5px/1.62 ui-monospace,SFMono-Regular,Menlo,monospace;padding:20px 22px;white-space:pre-wrap}b{font-weight:400}.c1{font-weight:700}.c2{color:#A9A2B5}.c31{color:#EE95A3}.c32{color:#8ACB9C}.c33{color:#E6BF78}.name,i{font-style:normal;color:#A07DFF}</style><i>$</i> harmattan check records\n${safe}`);
  await open("file://" + join(work, "terminal.html"), 700, 520); await take("terminal");

  // 4. The demo clinic at work, in the dark theme. The newest line is the one that matters: a wrong ID, held before it leaves.
  const tell = (path, body) => fetch(DEMO + path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const quiet = async () => { for (let i = 0; i < 80; i++) { if ((await up(DEMO + "/clinic/api/jobs")).every((j) => j.state !== "waiting")) return; await nap(250); } throw new Error("the clinic did not finish"); };
  await up(DEMO + "/clinic/api/jobs");
  for (const [i, code] of ["register", "medicine", "claim", "referral", "vaccine", "old-card", "newborn", "short-id"].entries()) { await tell("/clinic/api/scenarios", { code, seed: 11 + i }); await nap(1100); }
  await quiet();
  await open(DEMO + "/clinic/", 1280, 930, "dark"); await nap(2600); await take("clinic");

  // 5. The practice exchange, in the light theme. An app sent a record without a guard and the answer was lost, so sending again may make a second patient.
  await tell("/exchange/api/practice/reset", {});
  const people = JSON.parse(execFileSync(program, ["patients", "--n", "3", "--seed", "7"], { env, encoding: "utf8" })).entry.map((e) => e.resource).filter((r) => r.resourceType === "Patient");
  const post = async (r, guarded) => { try { return (await fetch(EXCHANGE + "/fhir/" + r.resourceType, { method: "POST", headers: { "Content-Type": "application/fhir+json", ...(guarded ? { "If-None-Exist": `identifier=${r.identifier[0].system}|${r.identifier[0].value}` } : {}) }, body: JSON.stringify(r) })).status; } catch { return 0; } };
  const story = [await post(people[0], true), await post(people[1], true)];
  await open(EXCHANGE + "/", 1280, 930, "light"); await run(`document.querySelector("#tab-app").click(); document.querySelector("[data-fault=lost-answer]").click()`); await nap(1200);
  story.push(await post(people[2]));
  console.info("exchange answered", story.join(" ")); await nap(4500); await take("exchange");

  // A baby with no name yet, in the light theme. Usable, and flagged for later.
  await open(CHECK + "/?case=unnamed-baby", 1300, 500, "light"); await answered(); await nap(600); await take("newborn");

  // 6. The README's first picture: the line and the answer, beside the name.
  await open(CHECK + "/?case=dose-before-birth", 1300, 760); await answered(); await run(`document.querySelector("#out .score .item").click()`); await nap(300);
  const crop = async (clip) => (await send("Page.captureScreenshot", { format: "png", clip: { ...clip, scale: 1 } })).data;
  const pane = await around([".pane:nth-child(2)"]), said2 = await around(["#out .answer", "#out .cause .fix"], 22);
  const line = await crop({ ...pane, height: 372 }), answer = await crop({ ...said2, y: said2.y + 12, height: said2.height - 26 });
  const logo = readFileSync(join(root, "brand/logo/logo-white.svg")).toString("base64");
  writeFileSync(join(work, "showcase.html"), `<!doctype html><meta charset="utf-8"><style>@font-face{font-family:A;src:url(data:font/woff2;base64,${font});font-weight:100 900}body{margin:0;width:1600px;height:900px;overflow:hidden;position:relative;background:linear-gradient(90deg,#46216D 0 610px,#573387 610px 826px,#46216D 826px 1474px,#573387 1474px);color:#fff;font-family:A}img{position:absolute}.logo{left:80px;top:78px;height:50px}h1{position:absolute;left:80px;top:176px;margin:0;font-size:92px;line-height:94px;font-weight:650;letter-spacing:-.03em}p{position:absolute;left:80px;top:504px;margin:0;font-size:32px;line-height:44px;color:#E4D9FA}.line,.said{border-radius:18px;box-shadow:0 0 0 1px #4B4457,0 30px 70px rgb(0 0 0/.5)}.line{left:700px;top:80px;width:960px}.said{left:560px;top:520px;width:720px}</style><img class="logo" src="data:image/svg+xml;base64,${logo}"><h1>FHIR testing,<br>built for<br>Nigeria</h1><p>The line, the reason<br>and the fix.</p><img class="line" src="data:image/png;base64,${line}"><img class="said" src="data:image/png;base64,${answer}">`);
  await open("file://" + join(work, "showcase.html"), 1600, 900, "dark", 1);
  writeFileSync(join(root, "docs/images/showcase.png"), Buffer.from((await send("Page.captureScreenshot", { format: "png" })).data, "base64")); console.info("showcase");
} finally {
  for (const p of running) p.kill();
  await nap(500); // the working files stay in the system's temporary folder, which the system empties
}
process.exit(0);
