// Records the README's demo from the real program: a wrong record, its correction, and the new answer.
//   go build -o /tmp/harmattan ./cmd/harmattan && node brand/src/demo.mjs /tmp/harmattan
// It needs Google Chrome, Node 22 or later and ffmpeg. The patient is invented. It writes docs/images/.
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const program = process.argv[2], chrome = process.env.CHROME ?? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
if (!program) { console.error("Name the harmattan program to record."); process.exit(2); }
const out = join(new URL("../../", import.meta.url).pathname, "docs/images"), work = mkdtempSync(join(tmpdir(), "harmattan-demo-"));
const nap = (ms) => new Promise((r) => setTimeout(r, ms)), running = [];
const start = (cmd, args) => running.push(spawn(cmd, args, { stdio: "ignore", env: { ...process.env, HARMATTAN_COUNTS: "off" } }));
const up = async (url) => { for (let i = 0; i < 120; i++) { try { return await (await fetch(url)).json(); } catch { await nap(250); } } throw new Error("nothing answered at " + url); };
const page = "http://localhost:4975/?case=wrong-state", W = 1200, H = 504;

try {
  start(program, ["serve", "--port", "4975"]);
  start(chrome, ["--headless=new", "--disable-gpu", "--hide-scrollbars", "--remote-debugging-port=4976", `--user-data-dir=${join(work, "chrome")}`, "about:blank"]);
  await up("http://localhost:4975/api/situations");
  const ws = new WebSocket((await up("http://127.0.0.1:4976/json")).find((t) => t.type === "page").webSocketDebuggerUrl), waiting = new Map(); let id = 0;
  await new Promise((r) => { ws.onopen = r; });
  ws.onmessage = (e) => { const d = JSON.parse(e.data); if (d.id) { waiting.get(d.id)(d.result ?? d); waiting.delete(d.id); } };
  const send = (method, params = {}) => new Promise((r) => { waiting.set(++id, r); ws.send(JSON.stringify({ id, method, params })); });
  const run = async (expression) => { const r = await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description); return r.result.value; };
  const open = async (theme, scale) => {
    await send("Page.addScriptToEvaluateOnNewDocument", { source: `try { localStorage.setItem("harmattan-theme", "${theme}") } catch {}` });
    await send("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: theme }, { name: "prefers-reduced-motion", value: "reduce" }] });
    await send("Emulation.setDeviceMetricsOverride", { width: W, height: H, deviceScaleFactor: scale, mobile: false });
    await send("Page.navigate", { url: page }); await nap(1200); await run("document.fonts.ready.then(() => 1)");
    await run(`document.head.append(Object.assign(document.createElement("style"), { textContent: "#mouse{position:fixed;z-index:99;width:22px;height:22px;pointer-events:none}" }));document.body.insertAdjacentHTML("beforeend", '<svg id="mouse" viewBox="0 0 22 22" hidden><path d="M3 2l15 9-7 1.500L7.500 19z" fill="#fff" stroke="#000" stroke-width="1.500"/></svg>');1`);
  };
  const shot = async (format = "png", quality) => Buffer.from((await send("Page.captureScreenshot", { format, ...(quality ? { quality } : {}) })).data, "base64");
  await send("Page.enable");

  const frames = []; let n = 0;
  const hold = async (seconds) => { const f = join(work, `${String(n++).padStart(3, "0")}.png`); writeFileSync(f, await shot()); frames.push(`file '${f}'\nduration ${seconds}`); };
  const mouse = (x, y) => run(`(() => { const m = document.querySelector("#mouse"); m.removeAttribute("hidden"); m.style.display = "block"; m.style.left = "${x}px"; m.style.top = "${y}px"; })()`);
  const box = (q) => run(`(() => { const b = document.querySelector(${JSON.stringify(q)}).getBoundingClientRect(); return { x: b.x + b.width / 2, y: b.y + b.height / 2 }; })()`);
  const word = () => run(`document.querySelector("#out").innerText`);

  await open("light", 1); if (!(await word()).startsWith("Reject")) throw new Error("the demo should start with a reject"); await hold(3);
  const edit = async (from, to) => run(`(() => { const t = document.querySelector("textarea"), i = t.value.indexOf(${JSON.stringify(from)}); if (i < 0) throw new Error("nothing to change"); const top = t.scrollTop; t.focus({ preventScroll: true }); t.setRangeText(${JSON.stringify(to)}, i, i + ${from.length}, "end"); t.dispatchEvent(new Event("input", { bubbles: true })); t.scrollTop = top; })()`);
  await edit('"KD"', '"K"'); await hold(0.25); await edit('"K"', '""'); await hold(0.35);
  await edit('"state": ""', '"state": "E"'); await hold(0.2); await edit('"E"', '"EN"'); await hold(0.8);
  const go = await box("#check"), from = { x: go.x - 260, y: go.y + 210 };
  for (let i = 1; i <= 8; i++) { const k = i / 8, e = 1 - (1 - k) ** 3; await mouse(from.x + (go.x - from.x) * e, from.y + (go.y - from.y) * e); await hold(0.05); }
  await run(`document.querySelector("#check").click()`); await nap(900);
  console.info("the corrected record:", (await word()).split("\n")[0]);
  if (!(await word()).startsWith("Accept")) throw new Error("the corrected record should be accepted");
  await hold(3.5);
  writeFileSync(join(work, "list.txt"), frames.join("\n") + "\n" + frames.at(-1).split("\n")[0] + "\n");
  execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "concat", "-safe", "0", "-i", join(work, "list.txt"), "-vf", "split[a][b];[a]palettegen=max_colors=96:stats_mode=full[p];[b][p]paletteuse=dither=none:diff_mode=rectangle", "-fps_mode", "vfr", "-loop", "0", join(out, "demo.gif")]);

} finally {
  for (const p of running) p.kill();
  await nap(400);
}
process.exit(0);
