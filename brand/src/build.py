"""Builds every Harmattan brand file from exact geometry.
Run from the project root: uv run --with fonttools --with brotli python brand/src/build.py path/to/Archivo.ttf"""
import json, pathlib, subprocess, sys
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont as inst
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
R = pathlib.Path(__file__).resolve().parents[1]
VIOLET, LAVENDER, TURQUOISE, DEEP, WHITE = "#46216D", "#A07DFF", "#19CECE", "#0F0D13", "#FFFFFF"
# The mark. Five columns of 20; U is the rise of a 30 degree slant across one column.
B, U = 20, 20 * 3 ** -.5
def pt(c, u): return f"{c * B:g} {u * U:.3f}"
END = 275.4 / 50.4 * B / U                                # height measured from the supplied artwork
M = ["M" + "L".join(pt(*q) for q in s) + "Z" for s in (
    [(0, 0), (1, 1), (1, 3), (3, 5), (3, END), (2, END), (2, 6), (1, 5), (1, END), (0, END)],
    [(3, 3), (5, 5), (5, END), (4, END), (4, 6), (3, 5)])]
MH = END * U
def g(ink, t=""): return f'<path{t} d="{"".join(M)}" fill="{ink}"/>'
def svg(w, h, body, vb=None): return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="{vb or f"0 0 {w} {h}"}" role="img" aria-label="Harmattan">{body}</svg>\n'
f = inst(TTFont(sys.argv[1]), {"wght": 760, "wdth": 108}); gs, cm = f.getGlyphSet(), f.getBestCmap()
def word(s, k=-12):
    x, out = 0, ""
    for ch in s:
        n = cm[ord(ch)]; pen = SVGPathPen(gs, ntos=lambda v: f"{v:.1f}"); gs[n].draw(TransformPen(pen, (1, 0, 0, -1, x, 0))); out += pen.getCommands(); x += gs[n].width + k
    return out, x - k
W, WW = word("Harmattan")
VB = f"0 0 100 {MH:.2f}"
def lock(ink, text):
    k = .125
    return svg(0, 0, g(ink) + f'<path transform="translate(128 {MH:.2f}) scale({k})" d="{W}" fill="{text}"/>', f"0 0 {128 + WW * k:.1f} {MH:.2f}")
def put(p, s): (R / p).write_text(s)
for n, a in {"": (VIOLET, VIOLET), "-on-dark": (LAVENDER, WHITE), "-black": ("#000000", "#000000"), "-white": (WHITE, WHITE)}.items():
    put(f"logo/mark{n}.svg", svg(0, 0, g(a[0]), VB)); put(f"logo/logo{n}.svg", lock(*a))
put("logo/wordmark.svg", svg(0, 0, f'<path transform="translate(0 80) scale(.1)" d="{W}" fill="{VIOLET}"/>', f"0 4 {WW * .1:.1f} 80"))
def icon(s=.52, r=22):
    return svg(100, 100, f'<rect width="100" height="100" rx="{r}" fill="{VIOLET}"/>' + g(WHITE, f' transform="translate({50 - 50 * s:.2f} {50 - MH / 2 * s:.2f}) scale({s})"'))
put("icon/app-icon.svg", icon()); put("icon/app-icon-square.svg", icon(r=0)); put("icon/favicon.svg", icon(.66, 18))
GLOW = f'<defs><linearGradient id="a" x1="0" y1="0" x2="1" y2="1"><stop offset=".1" stop-color="{LAVENDER}"/><stop offset=".9" stop-color="{TURQUOISE}"/></linearGradient></defs>'
def text(s, x, y, size, fill): p, w = word(s, -6); return f'<path transform="translate({x} {y}) scale({size/1000})" d="{p}" fill="{fill}"/>'
card = GLOW + f'<rect width="1200" height="630" fill="{VIOLET}"/>' + g("url(#a)", ' transform="translate(652 84) scale(4.95)"') + text("FHIR testing,", 64, 210, 80, WHITE) + text("built for", 64, 296, 80, WHITE) + text("Nigeria.", 64, 382, 80, WHITE) + text("Harmattan", 64, 566, 42, WHITE)
put("social/card.svg", svg(1200, 630, card))
for src, out, w in [("icon/app-icon-square.svg", "icon/app-icon-1024.png", 1024), ("icon/app-icon.svg", "icon/app-icon-256.png", 256), ("icon/favicon.svg", "icon/favicon-32.png", 32), ("icon/favicon.svg", "icon/favicon-16.png", 16), ("social/card.svg", "social/card-1200x630.png", 1200)]:
    subprocess.run(["rsvg-convert", "-w", str(w), str(R / src), "-o", str(R / out)], check=True)
lum = lambda h: sum(k * ((c / 12.92) if c <= .03928 else ((c + .055) / 1.055) ** 2.4) for k, c in zip((.2126, .7152, .0722), [int(h[i:i + 2], 16) / 255 for i in (1, 3, 5)]))
def cr(a, b): x, y = sorted((lum(a), lum(b)), reverse=True); return round((x + .05) / (y + .05), 2)
T = json.loads((R / "tokens.json").read_text()); css = ":root{color-scheme:light;" + "".join(f"--{k}:light-dark({v[0]},{v[1]});" for k, v in T["color"].items()) + "}\n"
put("tokens.css", css); bad = 0
for fg, bg, need in T["contrast"]:
    for i, mode in enumerate(("light", "dark")):
        c = cr(T["color"][fg][i], T["color"][bg][i]); bad += c < need; print("ok " if c >= need else "LOW", mode, fg, "on", bg, c)
sys.exit(bad > 0)
