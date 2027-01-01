#!/usr/bin/env python3
"""
assembly_sheet.py - refs-only assembly drawings for ring.kicad_pcb.

The board has **no silkscreen by design**, so the assembly drawing is the only
human reference for orientation.  KiCad's own Fab-layer plot is unusable here:
the Value text is 1 mm high on 0.6 mm parts, so `B3SK3RGB-F6C0001HOU1930` and
`C1 C2 C3` pile on top of each other.

This script draws the two sheets an assembler actually needs, from the board
file and nothing else:

  * Edge.Cuts outline (including the 6 mm battery tongue) as a heavy line
  * pads for the side being shown, light grey with a hairline edge
  * courtyard as a hairline; no body fill, no copper, no value text
  * **reference designators only**, auto-placed in rows above / below the board
    with leader lines, so nothing overlaps
  * **pin-1 dot** on every polarised part
  * the four paste-less landings labelled "(no part)"
  * title block with side, placement count and board SHA

The bottom sheet is mirrored about the board's long axis, i.e. drawn as the
operator sees it from underneath - which is what a bottom-side assembly drawing
must be, and is why `ring-positions.csv` alone is not enough.

Read-only: the board file is never modified, so the SHA pinned in pcb-v2.md and
in the fab package stays valid.

Usage
    python assembly_sheet.py
    python assembly_sheet.py --pcb ring.kicad_pcb --out ../fab/assembly-sheets
    python assembly_sheet.py --px-mm 60          # higher resolution

Outputs (into --out, default ../fab/assembly-sheets):
    ring-assembly-top.png
    ring-assembly-bottom.png
    polarity.md
"""

from __future__ import annotations

import argparse
import hashlib
import math
import os
import re
import sys

from PIL import Image, ImageDraw, ImageFont

# --------------------------------------------------------------------------
#  Board parsing
# --------------------------------------------------------------------------

def _blk(txt: str, start: int) -> str:
    """Return the balanced S-expression beginning at `start`."""
    depth = 0
    for j in range(start, len(txt)):
        c = txt[j]
        if c == "(":
            depth += 1
        elif c == ")":
            depth -= 1
            if depth == 0:
                return txt[start:j + 1]
    raise ValueError("unbalanced expression")


def _top_at(f: str):
    """The footprint's own (at x y [rot]) - the first `at` at depth 1."""
    depth = 0
    for m in re.finditer(r"[()]", f):
        if m.group(0) == "(":
            if depth == 1 and f.startswith("(at ", m.start()):
                mm = re.match(r"\(at ([\d.eE+-]+) ([\d.eE+-]+)(?: ([\d.eE+-]+))?",
                              f[m.start():])
                if mm:
                    return (float(mm.group(1)), float(mm.group(2)),
                            float(mm.group(3) or 0.0))
            depth += 1
        else:
            depth -= 1
    return None


def _prop(f: str, name: str) -> str:
    m = re.search(r'\(property "%s" "([^"]*)"' % name, f)
    return m.group(1) if m else ""


def _xy(text: str, tag: str):
    m = re.search(r"\(%s ([\d.eE+-]+) ([\d.eE+-]+)" % tag, text)
    return (float(m.group(1)), float(m.group(2))) if m else None


def parse_board(path: str):
    """Return (edge segments, footprints) in board millimetres, y down."""
    s = open(path, encoding="utf-8").read()

    # ---- Edge.Cuts: this outline is all straight lines -------------------
    edges = []
    for m in re.finditer(r"\(gr_(line|rect)\b", s):
        b = _blk(s, m.start())
        if '(layer "Edge.Cuts")' not in b:
            continue
        a, z = _xy(b, "start"), _xy(b, "end")
        if not (a and z):
            continue
        if m.group(1) == "line":
            edges.append((a, z))
        else:
            edges += [(a, (z[0], a[1])), ((z[0], a[1]), z),
                      (z, (a[0], z[1])), ((a[0], z[1]), a)]

    # ---- footprints ------------------------------------------------------
    fps = []
    for m in re.finditer(r"\(footprint\b", s):
        f = _blk(s, m.start())
        ref = _prop(f, "Reference")
        if not ref or ref.startswith("#"):
            continue
        at = _top_at(f)
        if not at:
            continue
        fx, fy, frot = at
        lay = re.search(r'\(layer "([^"]+)"', f)
        side = "top" if lay and lay.group(1).startswith("F.") else "bottom"

        th = math.radians(frot)
        ct, st = math.cos(th), math.sin(th)

        def place(px, py, _ct=ct, _st=st, _fx=fx, _fy=fy):
            return (_fx + px * _ct - py * _st, _fy + px * _st + py * _ct)

        pads = []
        for pm in re.finditer(r'\(pad "([^"]*)"', f):
            b = _blk(f, pm.start())
            a = re.search(r"\(at ([\d.eE+-]+) ([\d.eE+-]+)(?: ([\d.eE+-]+))?", b)
            sz = re.search(r"\(size ([\d.eE+-]+) ([\d.eE+-]+)\)", b)
            if not (a and sz):
                continue
            prot = float(a.group(3) or 0.0)
            layers = re.search(r"\(layers ([^)]*)\)", b)
            layers = layers.group(1) if layers else ""
            kind = re.search(r'\(pad "[^"]*" \w+ (\w+)', b)
            pads.append({
                "num": pm.group(1),
                "xy": place(float(a.group(1)), float(a.group(2))),
                "w": float(sz.group(1)),
                "h": float(sz.group(2)),
                "rot": prot,                      # absolute, as stored
                "cu": ("F" if "F.Cu" in layers else "") +
                      ("B" if "B.Cu" in layers else ""),
                "circle": bool(kind and kind.group(1) == "circle"),
            })

        if not pads:
            continue

        # A bare landing's side follows its pads, not the footprint layer:
        # BAT1 sits on F.Cu to model the cell flat, but its pads are on B.Cu.
        if ref in NO_PART:
            cu = set()
            for p in pads:
                cu |= set(p["cu"])
            side = "top" if cu == {"F"} else "bottom" if cu == {"B"} else "both"

        # courtyard bbox, else an inflated pad bbox
        crt = "F.CrtYd" if side == "top" else "B.CrtYd"
        xs, ys = [], []
        if ref not in NO_PART:
            for m2 in re.finditer(r"\(fp_(rect|line|poly)\b", f):
                b = _blk(f, m2.start())
                if '("%s")' % crt not in b:
                    continue
                for px, py in re.findall(r"\(xy ([\d.eE+-]+) ([\d.eE+-]+)\)", b):
                    g = place(float(px), float(py))
                    xs.append(g[0]); ys.append(g[1])
        if xs:
            bbox = (min(xs), min(ys), max(xs), max(ys))
        else:
            padx = [p["xy"][0] for p in pads]
            pady = [p["xy"][1] for p in pads]
            hw = max(p["w"] for p in pads) / 2 + 0.15
            hh = max(p["h"] for p in pads) / 2 + 0.15
            bbox = (min(padx) - hw, min(pady) - hh, max(padx) + hw, max(pady) + hh)

        pin1 = next((p["xy"] for p in pads if p["num"] in ("1", "A1")), None)

        cx = sum(p["xy"][0] for p in pads) / len(pads)
        cy = sum(p["xy"][1] for p in pads) / len(pads)

        fps.append({
            "ref": ref, "side": side, "xy": (fx, fy), "bbox": bbox,
            "pads": pads, "pin1": pin1, "value": _prop(f, "Value"),
            "centroid": (cx, cy),
        })

    return edges, fps


# --------------------------------------------------------------------------
#  Drawing
# --------------------------------------------------------------------------

POLARISED = {
    "U7", "U1", "U5", "U4", "U8",
    "Q1", "Q2", "Q3",
    "Y1", "SW1", "D1", "D3", "DZ1", "ANT1",
}
NO_PART = {"J1", "J2", "TP2", "BAT1"}

PIN1_NOTE = {
    "U7": "QFN40 5x5, pin 1 = PC00",
    "U1": "CSP-6, pin A1 = OUT",
    "U5": "LGA-14, pin 1 = SDO",
    "U4": "X2SON-4, pin 1 = OUT",
    "U8": "WSON-6, pin 1 = NC",
    "Q1": "SOT-323, pin 1 = gate",
    "Q2": "SOT1216 dual, pin 1 = S1",
    "Q3": "SOT-323, pin 1 = gate",
    "Y1": "2016 4-pad, pin 1 = /XC2",
    "SW1": "B3U-1100P, pin 1 = /TOUCH_INT",
    "D1": "SFH4646, pin 1 = anode",
    "D3": "RGB LED, pin 1 = K",
    "DZ1": "SOD-523, pin 1 = cathode",
    "ANT1": "feed pad",
}

INK = (24, 27, 33)
NOTE = (112, 118, 130)
PAD_FILL = (223, 225, 231)
PAD_EDGE = (166, 171, 181)
CRT = (198, 202, 212)
LEAD = (154, 159, 169)
ACCENT = (196, 62, 92)

BOARD_W, BOARD_H = 45.0, 8.0
TOP_MARGIN, BOT_MARGIN = 15.0, 20.0     # mm of page above / below the board
LEGEND_H = 5.0
ROW_H = 1.45

Y0 = TOP_MARGIN                          # page y of the board's y=0 edge
Y1 = TOP_MARGIN + BOARD_H                # page y of the board's y=8 edge
H_MM = TOP_MARGIN + BOARD_H + BOT_MARGIN
W_MM = BOARD_W + 18.0
LEGEND_Y = H_MM - LEGEND_H


def _pad_poly(cx, cy, w, h, rot):
    th = math.radians(rot)
    ct, st = math.cos(th), math.sin(th)
    hw, hh = w / 2, h / 2
    return [(cx + dx * ct - dy * st, cy + dx * st + dy * ct)
            for dx, dy in ((-hw, -hh), (hw, -hh), (hw, hh), (-hw, hh))]


def render(side, edges, fps, pcb_name, sha, px_mm=44, out=None):
    mirror = (side == "bottom")
    SS = 2
    S = px_mm * SS

    def view(x, y):
        return (BOARD_W - x, y) if mirror else (x, y)

    part = [f for f in fps if f["side"] == side and f["ref"] not in NO_PART]
    bare = [f for f in fps if f["side"] in (side, "both") and f["ref"] in NO_PART]

    img = Image.new("RGB", (int(W_MM * S), int(H_MM * S)), "white")
    d = ImageDraw.Draw(img)

    def P(x, y):
        vx, vy = view(x, y)
        return ((vx + 9.0) * S, (vy + Y0) * S)

    def font(mm, bold=False):
        path = "C:/Windows/Fonts/arialbd.ttf" if bold else "C:/Windows/Fonts/arial.ttf"
        try:
            return ImageFont.truetype(path, max(6, int(mm * S)))
        except OSError:
            return ImageFont.load_default()

    f_ref = font(0.95, True)
    f_small = font(0.78)
    f_note = font(0.70)
    f_title = font(1.20, True)

    # ---- board outline --------------------------------------------------
    for a, b in edges:
        d.line([P(*a), P(*b)], fill=INK, width=max(2, int(0.15 * S)))

    # ---- pads -----------------------------------------------------------
    for f in fps:
        if f["side"] not in (side, "both"):
            continue
        for p in f["pads"]:
            if (side == "top" and "F" not in p["cu"]) or \
               (side == "bottom" and "B" not in p["cu"]):
                continue
            if p["circle"]:
                cx, cy = P(*p["xy"])
                r = p["w"] / 2 * S
                d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=PAD_FILL,
                          outline=PAD_EDGE, width=max(1, int(0.03 * S)))
            else:
                pts = [P(*v) for v in _pad_poly(*p["xy"], p["w"], p["h"], p["rot"])]
                d.polygon(pts, fill=PAD_FILL)
                d.line(pts + [pts[0]], fill=PAD_EDGE, width=max(1, int(0.035 * S)))

    # ---- courtyard ------------------------------------------------------
    for f in fps:
        if f["side"] not in (side, "both"):
            continue
        x0, y0, x1, y1 = f["bbox"]
        a, b = P(x0, y0), P(x1, y1)
        d.rectangle([min(a[0], b[0]), min(a[1], b[1]),
                     max(a[0], b[0]), max(a[1], b[1])],
                    outline=CRT, width=max(1, int(0.04 * S)))

    # ---- pin-1 dots -----------------------------------------------------
    for f in part:
        if f["ref"] not in POLARISED or not f["pin1"]:
            continue
        cx, cy = P(*f["pin1"])
        r = 0.24 * S
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=ACCENT,
                  outline="white", width=max(2, int(0.06 * S)))

    # ---- labels: skyline-packed rows above / below ----------------------
    def text_w(txt, fo):
        b = d.textbbox((0, 0), txt, font=fo)
        return (b[2] - b[0]) / S

    rows = {True: [], False: []}
    placed = []

    for above in (True, False):
        group = [f for f in part if (f["xy"][1] < 4.4) == above]
        group.sort(key=lambda f: f["xy"][0])
        for f in group:
            w = text_w(f["ref"], f_ref)
            cx = view(*f["xy"])[0] + 9.0                      # page mm
            x0 = cx - w / 2
            x0 = max(0.6, min(W_MM - w - 0.6, x0))
            row = 0
            while row < len(rows[above]) and any(
                    not (x0 + w + 0.6 < a or x0 > b + 0.6)
                    for a, b in rows[above][row]):
                row += 1
            if row == len(rows[above]):
                rows[above].append([])
            rows[above][row].append((x0, x0 + w))
            placed.append((f, x0, row, above, w))

    for f, x0, row, above, w in placed:
        cx = (x0 + w / 2) * S
        if above:
            ty = Y0 - 1.5 - row * ROW_H
            cy = ty * S
            d.line([(cx, cy), P(f["xy"][0], f["bbox"][1])],
                   fill=LEAD, width=max(1, int(0.03 * S)))
            d.text((cx, cy - 0.22 * S), f["ref"], font=f_ref, fill=INK, anchor="ms")
        else:
            ty = Y1 + 1.6 + row * ROW_H
            cy = ty * S
            d.line([(cx, cy), P(f["xy"][0], f["bbox"][3])],
                   fill=LEAD, width=max(1, int(0.03 * S)))
            d.text((cx, cy + 0.22 * S), f["ref"], font=f_ref, fill=INK, anchor="mt")

    # ---- bare landings --------------------------------------------------
    # Grey, with a white halo so they stay legible over pads. BAT1's origin is
    # off-board (the cell is modelled flat), so it is labelled on the tongue.
    BARE_LABEL = {"BAT1": (40.8, 4.0)}
    for f in bare:
        x, y = BARE_LABEL.get(f["ref"], f["centroid"])
        d.text(P(x, y), f["ref"], font=f_small, fill=NOTE, anchor="mm",
               stroke_width=max(1, int(0.07 * S)), stroke_fill="white")

    # ---- title + legend -------------------------------------------------
    d.text((1.0 * S, 0.9 * S),
           "ring  -  %s side  -  %d placements" % (side.upper(), len(part)),
           font=f_title, fill=INK)
    d.text((1.0 * S, 2.9 * S),
           "refs only (values are in ring-bom.csv)   -   %s   -   SHA %s   -   "
           "1:1 mm, %d px/mm" % (pcb_name, sha[:8], px_mm),
           font=f_note, fill=NOTE)

    ly = LEGEND_Y + 0.9
    r = 0.24 * S
    d.ellipse([1.0 * S, ly * S - r, 1.0 * S + 2 * r, ly * S + r],
              fill=ACCENT, outline="white", width=max(1, int(0.05 * S)))
    d.text((2.0 * S, ly * S), "pin 1", font=f_small, fill=INK, anchor="lm")
    d.text((4.4 * S, ly * S),
           "no silkscreen on this board - orientation comes from these dots only",
           font=f_note, fill=NOTE, anchor="lm")
    d.text((4.4 * S, (ly + 1.3) * S),
           "grey refs = bare landing, no part: J1 pogo, J2 SWD, TP2 reset, "
           "BAT1 cell pads (hand-soldered later)",
           font=f_note, fill=NOTE, anchor="lm")
    d.text((4.4 * S, (ly + 2.6) * S),
           ("bottom side mirrored - this is the board as seen from underneath; "
            "TH1 sits on the 1.5 mm tongue, support it when placing"
            if mirror else
            "the other 18 placed parts are on the BOTTOM sheet"),
           font=f_note, fill=NOTE, anchor="lm")

    # scale bar
    bx, by = W_MM * S - 8.5 * S, (H_MM - 1.6) * S
    d.line([(bx, by), (bx + 5 * S, by)], fill=INK, width=max(2, int(0.1 * S)))
    for xx in (bx, bx + 5 * S):
        d.line([(xx, by - 0.5 * S), (xx, by + 0.5 * S)], fill=INK,
               width=max(1, int(0.08 * S)))
    d.text((bx + 2.5 * S, by - 0.9 * S), "5 mm", font=f_note, fill=INK,
           anchor="ms")

    out = out or ("ring-assembly-%s.png" % side)
    resized = img.resize((img.width // SS, img.height // SS), Image.LANCZOS)
    resized.save(out, optimize=True)
    return out, len(part)


# --------------------------------------------------------------------------

def main(argv=None):
    ap = argparse.ArgumentParser(description="refs-only assembly sheets")
    ap.add_argument("--pcb", default="ring.kicad_pcb")
    ap.add_argument("--out", default="fab/assembly-sheets")
    ap.add_argument("--px-mm", type=int, default=44)
    a = ap.parse_args(argv)

    if not os.path.exists(a.pcb):
        sys.exit("no board at %s" % a.pcb)
    os.makedirs(a.out, exist_ok=True)

    sha = hashlib.sha256(open(a.pcb, "rb").read()).hexdigest()
    edges, fps = parse_board(a.pcb)
    print("board %s  sha %s  %d footprints" % (a.pcb, sha[:8], len(fps)))

    for side in ("top", "bottom"):
        out, n = render(side, edges, fps, os.path.basename(a.pcb), sha,
                        a.px_mm, os.path.join(a.out, "ring-assembly-%s.png" % side))
        print("%-6s %2d placements -> %s" % (side, n, out))

    lines = ["# ring.kicad_pcb - pin 1 map", "",
             "Generated by `scripts/assembly_sheet.py` from board SHA `%s`."
             % sha[:16], "",
             "The board carries **no silkscreen**, so these are the only",
             "orientation marks. Coordinates are board mm, y downward.", "",
             "| ref | side | pin 1 at (mm) | part |", "|---|---|---|---|"]
    for f in sorted(fps, key=lambda z: z["ref"]):
        if f["ref"] not in POLARISED or not f["pin1"]:
            continue
        lines.append("| %s | %s | %.3f, %.3f | %s |"
                     % (f["ref"], f["side"], f["pin1"][0], f["pin1"][1],
                        PIN1_NOTE.get(f["ref"], "")))
    lines += ["", "The bottom sheet is mirrored for the operator, so pin 1",
              "appears mirrored there; the table above stays in board",
              "coordinates.", ""]
    p = os.path.join(a.out, "polarity.md")
    open(p, "w", encoding="utf-8").write("\n".join(lines))
    print("table          -> %s" % p)


if __name__ == "__main__":
    main()
