#!/usr/bin/env python3
"""
sync_pcb.py - pull live geometry out of a .kicad_pcb for the ring viewer.

The bend (flex) spans are read from the board's **zones**: the strips drawn
between the stiff islands. Their flat x extent *is* the bend length, so the
viewer never has to be told a hand value. `ISLAND_W` only survives as the
fallback for a board that has no zones yet.

Two modes:

    python sync_pcb.py                 # write parts-data.js + pcb-data.json
    python sync_pcb.py --serve         # serve this folder, re-parse on every
                                       # request, and open the viewer

`parts-data.js` is a snapshot the page can load straight from file://.
`--serve` gives the viewer genuinely live data: it re-reads the board file on
each /pcb-data.json request, so a browser refresh is always current.

Heights come from the footprint's 3D model in `others/kicad/lib/3D/` (VRML bbox
scrape); `PKG_H` in this file is the fallback table and `DEFAULT_H` the last
resort. `--no-scrape` skips the model lookup and uses `PKG_H` only.

No third-party packages.
"""

import argparse
import http.server
import json
import math
import os
import re
import socketserver
import sys
import threading
import time
import webbrowser

HERE = os.path.dirname(os.path.abspath(__file__))
# Board moved in the 2026-12-20 restructure: live KiCad project is pcba/ring/.
DEFAULT_PCB = os.path.normpath(
    os.path.join(HERE, "..", "..", "pcba", "ring", "ring.kicad_pcb")
)
# 3D model library now lives in the others/ archive (heights fall back to
# PKG_H when a model is missing, so this is best-effort only).
LIB3D = os.path.normpath(
    os.path.join(HERE, "..", "..", "others", "kicad", "lib", "3D")
)

# Seated package height in mm - datasheet values, keep in step with pcb-v2.md.
# This table is authoritative: it is small, hand-checked, and a VRML body
# outline under-reports a leaded part (it usually omits the lead stand-off).
PKG_H = {
    "C_0201_0603Metric": 0.30, "R_0201_0603Metric": 0.30,
    "C_0402_1005Metric": 0.55, "R_0402_1005Metric": 0.40,
    "L_0402_1005Metric": 0.50, "R_0603_1608Metric": 0.55,
    "L_0603_1608Metric": 0.80, "L_0805_2012Metric": 0.90,
    "D_SOD-523": 0.80, "SOT-323_SC-70": 1.10, "SOT-23-6": 1.10,
    "Crystal_SMD_2016-4Pin_2.0x1.6mm": 0.50,
    "EFR32BG27_QFN40_5x5_P0.4mm": 0.85,
    "Bosch_LGA-14_3x2.5mm_P0.5mm": 0.83,
    "WLCSP-25_2.075x2.075mm": 0.60,
    "OSRAM_SFH4646_Sidelooker": 1.60,
    "Johanson_2450AT18x100": 1.10,
    # change-4 parts (TI vendor CAD)
    "YFP0006AFAV": 0.50,          # bq25101, DSBGA-6 1.20 x 0.80
    "DQN0004A-MFG": 0.40,         # TPS7A02, X2SON-4 1.05 x 1.05
    "DCK6_TEX": 1.10,             # LM66100, SC-70-6
    "DSE0006A": 0.80,             # BQ29702, WSON-6 DSE 1.5 x 1.5 x 0.8
    "YFP0004ABAB": 0.50,          # TPS22916, YFP-4 DSBGA 0.78 x 0.78
    "TRANS_PMDXB600UNEZ": 0.37,   # PMDXB600UNE, SOT1216 1.1 x 1.0 x 0.37
    "SW_B3U-1100P": 1.60,         # OMRON B3U-1100P, 3.0 x 2.5; 1.2 case + 0.4 actuator
    "LED_B3SK3RGB": 0.65,         # Harvatek B3SK3RGB 1010 RGB LED (WRL body)
}
DEFAULT_H = 0.8

# --- stiff islands ---------------------------------------------------------
# FALLBACK ONLY. The live bend spans come from the board's zones (`zones()` +
# `zone_geometry()` below): the strips drawn between the islands are the bends,
# and their flat x extent is the bend length the viewer draws and folds.
#
# This table is used when the board has no zones (or a zone set that does not
# resolve into bends). The board is five straight islands joined by four bends;
# island *widths* are fixed here, their *centres* track the live board so moving
# a package carries its island with it.
#
#   RF      centre = ANT1
#   MCU     centre = U7 - 0.30
#   touch   centre = SW1 (the B3U-1100P tactile switch)
#   OR      centre = J1 pad-group centre
#   charger centre = U4 right edge
ISLAND_W = [4.814, 7.536, 4.410, 2.924, 4.708]
ISLAND_NAMES = ["RF", "MCU", "touch", "OR", "charger"]
# centres from the 39.00 mm layout, used only if an anchor is missing
ISLAND_FALLBACK_C = [2.407, 12.154, 22.029, 29.337, 36.646]
GAP_NAMES = ["RF / MCU", "MCU / touch", "touch / OR", "OR / charger"]

# "main large" packages: the viewer only draws these.
# D[A-Z] catches DZ1 (a two-letter ref), which a plain ^D\d misses; SW catches
# the mechanical touch switch (SW1) that replaced the TP1 touch landing.
REF_RE = re.compile(r"^(U|L|D|Q|Y|SW)[A-Z]?\d|^ANT\d")

# --- outline ---------------------------------------------------------------
# The battery-end tongue hangs off the charger island and is formed down onto the
# cell: it never wraps, so it is not part of the arc. `board` must therefore be
# the body length, not the outline's x extent. Its length is fixed by the design,
# so it is simply subtracted; `--tongue MM` overrides it (0 = no tongue).
TONGUE_LEN = 6.0

RE_FP = re.compile(r"(?:^|\r?\n)\t\(footprint \"([^\"]+)\"")
RE_EDGE = re.compile(
    r"\(gr_line\r?\n\s*\(start ([-\d.]+) ([-\d.]+)\)\r?\n\s*\(end ([-\d.]+) ([-\d.]+)\)"
    r"[\s\S]{0,200}?\(layer \"Edge\.Cuts\"\)"
)
RE_REF = re.compile(r"\(property \"Reference\" \"([^\"]+)\"")
RE_VAL = re.compile(r"\(property \"Value\" \"([^\"]+)\"")
RE_LAYER = re.compile(r"\(layer \"([FB])\.Cu\"\)")
RE_AT = re.compile(r"\(at ([-\d.]+) ([-\d.]+)(?: ([-\d.]+))?\)")
RE_PAD = re.compile(
    r"\(pad \"([^\"]*)\" \w+[^\n]*\n\s*\(at ([-\d.]+) ([-\d.]+)(?: ([-\d.]+))?\)"
    r"\r?\n\s*\(size ([-\d.]+) ([-\d.]+)\)"
)
RE_PAD_LAYER = re.compile(r"\(layers \"([FB])\.Cu\"")
RE_PAD_NET = re.compile(r"\(net \"([^\"]*)\"\)")
RE_FAB = re.compile(
    r"\(fp_rect\r?\n\s*\(start ([-\d.]+) ([-\d.]+)\)\r?\n\s*\(end ([-\d.]+) ([-\d.]+)\)"
    r"[\s\S]{0,200}?\(layer \"[FB]\.Fab\"\)"
)

# --- 3D model scraping -----------------------------------------------------
# Height source of truth is the footprint's 3D model in lib/3D (STEP / VRML),
# resolved by footprint name. WRL exports (KiCad StepUp) are plain text:
#   Transform { translation x y z ; rotation ax ay az deg ; children [ ... ] }
#   Box { size sx sy sz } | Cylinder { radius r height h }
# We need only the vertical (z) extent of each primitive, rotated or not.

RE_TR = re.compile(r"translation\s+([-\d.eE]+)\s+([-\d.eE]+)\s+([-\d.eE]+)")
RE_ROT = re.compile(
    r"rotation\s+([-\d.eE]+)\s+([-\d.eE]+)\s+([-\d.eE]+)\s+([-\d.eE]+)"
)
RE_BOX = re.compile(r"Box\s*\{\s*size\s+([-\d.eE]+)\s+([-\d.eE]+)\s+([-\d.eE]+)")
RE_CYL = re.compile(r"Cylinder\s*\{\s*radius\s+([-\d.eE]+)\s+height\s+([-\d.eE]+)")
RE_COORD = re.compile(r"Coordinate\s*\{[^}]*?point\s*\[([^\]]*)\]")


def _blocks(text, keyword):
    """Bodies of { ... } blocks opened by `keyword {`, braces balanced, strings aware."""
    out = []
    for m in re.finditer(r"\b%s\s*\{" % keyword, text):
        i = m.end()
        j = i
        depth = 1
        in_str = False
        while j < len(text) and depth > 0:
            c = text[j]
            if c == '"':
                in_str = not in_str
            elif not in_str and c == "{":
                depth += 1
            elif not in_str and c == "}":
                depth -= 1
            j += 1
        if depth == 0 and j > i:
            out.append(text[i:j - 1])
    return out


def _z_axis(ax, ay, az, deg):
    """Unit vector that local +Z points along after rotating about (ax, ay, az) by deg."""
    th = math.radians(deg)
    n = math.sqrt(ax * ax + ay * ay + az * az) or 1.0
    kx, ky, kz = ax / n, ay / n, az / n
    ct, st = math.cos(th), math.sin(th)
    # Rodrigues: v_rot = v*cos + (k x v)*sin + k*(k.v)*(1-cos),  v = local +Z = (0,0,1)
    return (
        ky * st + kz * kz * (1 - ct),
        -kx * st + kz * ky * (1 - ct),
        ct + kz * kz * (1 - ct),
    )


def _coord_z_extent(blk):
    """z-extent (mm) over the Coordinate vertices of an IndexedFaceSet-shaped block."""
    pts = []
    for m in RE_COORD.finditer(blk):
        nums = []
        for tok in re.split(r"[,\s]+", m.group(1).strip()):
            if not tok:
                continue
            try:
                nums.append(float(tok))
            except ValueError:
                nums = []
                break
        if len(nums) >= 3:
            for k in range(0, len(nums) - 2, 3):
                pts.append(nums[k:k + 3])
    if not pts:
        return None
    return max(p[2] for p in pts) - min(p[2] for p in pts)


def _wrl_z_height(text):
    """Tallest z-extent (mm) among the geometry of a WRL file."""
    best = 0.0
    bodies = _blocks(text, "Transform") + _blocks(text, "Shape")
    for blk in bodies:
        rot = RE_ROT.search(blk)
        if rot:
            ax, ay, az, deg = (float(g) for g in rot.groups())
            zax = _z_axis(ax, ay, az, deg)
        else:
            zax = (0.0, 0.0, 1.0)
        az_ = abs(zax[2])
        b = RE_BOX.search(blk)
        if b:
            sx, sy, sz = (float(g) for g in b.groups())
            ext = abs(zax[0]) * sx + abs(zax[1]) * sy + abs(zax[2]) * sz
            best = max(best, ext)
            continue
        c = RE_CYL.search(blk)
        if c:
            r, h = float(c.group(1)), float(c.group(2))
            ext = h * az_ + 2 * r * math.sqrt(max(0.0, 1 - az_ * az_))
            best = max(best, ext)
            continue
        ext = _coord_z_extent(blk)
        if ext:
            best = max(best, ext)
    return best if best > 0 else None


def scrape_wrl_height(path):
    """Seated height in mm from a KiCad-StepUp VRML file, or None.

    StepUp writes VRML in units of 2.54 mm (KiCad's usual `scale 0.3937`
    model transform), so the raw z-extent has to be scaled to millimetres.
    """
    try:
        text = open(path, encoding="utf-8", errors="replace").read()
    except OSError:
        return None
    h = _wrl_z_height(text)
    if not h:
        return None
    return round(h * 2.54, 2)


SCRAPE_MODE = True


def model_paths(pkg):
    """Candidate 3D model files for a footprint name, local lib first."""
    found = []
    for ext in (".wrl", ".step"):
        p = os.path.join(LIB3D, pkg + ext)
        if os.path.isfile(p):
            found.append(p)
    try:
        for f in sorted(os.listdir(LIB3D)):
            if not f.lower().endswith((".wrl", ".step")):
                continue
            if f in found:
                continue
            low = f.lower()
            if pkg.lower() in low or low.endswith("_" + pkg.lower()) or low.startswith(pkg.lower()):
                found.append(os.path.join(LIB3D, f))
    except OSError:
        pass
    return found


def seated_height(pkg):
    """Seated package height: PKG_H (curated) first, else the 3D model, else default."""
    if pkg in PKG_H:
        return PKG_H[pkg]
    if SCRAPE_MODE:
        for p in model_paths(pkg):
            if p.lower().endswith(".wrl"):
                h = scrape_wrl_height(p)
                if h:
                    return h
    return DEFAULT_H


def height_source(pkg):
    """Which source produced the seated height."""
    if pkg in PKG_H:
        return "PKG_H"
    if SCRAPE_MODE:
        for p in model_paths(pkg):
            if p.lower().endswith(".wrl"):
                if scrape_wrl_height(p):
                    return "model"
    return "default"


def _fab_bbox(blk):
    """Body outline bbox (w, h) in the footprint's local frame, from any *.Fab
    graphic. Vendor parts draw the body with fp_lines rather than one fp_rect,
    so a rect-only match under-reports them."""
    xs, ys = [], []
    for m in re.finditer(r"\(fp_(?:line|rect|poly|circle|arc)", blk):
        e = _paren_end(blk, m.start())
        g = blk[m.start():e + 1]
        if ".Fab\")" not in g:
            continue
        if m.group(0).endswith("circle"):
            c = re.search(r"\(center ([-\d.]+) ([-\d.]+)\)", g)
            r = re.search(r"\(end ([-\d.]+) ([-\d.]+)\)", g)
            if c and r:
                rad = math.hypot(float(r.group(1)) - float(c.group(1)),
                                 float(r.group(2)) - float(c.group(2)))
                if rad < 0.25:      # pin-1 dot / fiducial, not part of the body
                    continue
                xs += [float(c.group(1)) - rad, float(c.group(1)) + rad]
                ys += [float(c.group(2)) - rad, float(c.group(2)) + rad]
            continue
        for a_, b_ in re.findall(r"\((?:xy|start|end|center) ([-\d.]+) ([-\d.]+)\)", g):
            xs.append(float(a_)); ys.append(float(b_))
    if not xs:
        return None
    w, h = max(xs) - min(xs), max(ys) - min(ys)
    if w > 0.2 and h > 0.2:
        return w, h
    return None


def _paren_end(text, i):
    depth = 0
    in_str = False
    while i < len(text):
        c = text[i]
        if c == '"' and text[i - 1] != "\\":
            in_str = not in_str
        if not in_str:
            if c == "(":
                depth += 1
            elif c == ")":
                depth -= 1
                if depth == 0:
                    return i
        i += 1
    return len(text) - 1


def _pad_layout(blk, x, y, rot, face='F'):
    """Landing geometry in board coordinates for BAT1 / J1 / SW1 (and old TP1).

    Pads are keyed by number: J1 carries an F.Cu and a B.Cu copy of each pogo
    pad, and only one of each is the land the viewer draws. A pad on the
    footprint's own face wins; otherwise the first copy is used. SW1 has three
    pads (two contacts + the ground tab), so the summary keeps `pads` as well.
    """
    a = math.radians(rot)
    raw = []
    for p in RE_PAD.finditer(blk):
        num = p.group(1)
        px, py = float(p.group(2)), float(p.group(3))
        pad_rot = math.radians(rot + float(p.group(4) or 0))
        pw, ph = float(p.group(5)), float(p.group(6))
        lm = RE_PAD_LAYER.search(blk, p.end())
        pad_face = lm.group(1) if lm else face
        nm = RE_PAD_NET.search(blk, p.end())
        cx = x + px * math.cos(a) + py * math.sin(a)
        cy = y - px * math.sin(a) + py * math.cos(a)
        hw = (pw * abs(math.cos(pad_rot)) + ph * abs(math.sin(pad_rot))) / 2
        hh = (pw * abs(math.sin(pad_rot)) + ph * abs(math.cos(pad_rot))) / 2
        raw.append({
            "n": num, "x": cx, "y": cy, "w": 2 * hw, "h": 2 * hh,
            "face": pad_face, "net": nm.group(1) if nm else "",
        })

    by_num = {}
    for pad in raw:
        cur = by_num.get(pad["n"])
        if cur is None or (pad["face"] == face and cur["face"] != face):
            by_num[pad["n"]] = pad
    pads = list(by_num.values())
    if len(pads) < 2:
        return None

    pitch = max(math.hypot(p["x"] - q["x"], p["y"] - q["y"])
                for i, p in enumerate(pads) for q in pads[i + 1:])
    return {
        "x0": round(min(p["x"] - p["w"] / 2 for p in pads), 2),
        "x1": round(max(p["x"] + p["w"] / 2 for p in pads), 2),
        "padL": round(max(p["w"] for p in pads), 2),
        "padW": round(max(p["h"] for p in pads), 2),
        "pitch": round(pitch, 2),
        "h": 0.035,
        "face": pads[0]["face"],
        "y": [round(p["y"], 2) for p in sorted(pads, key=lambda p: p["y"])],
        "pads": [{
            "n": p["n"], "x": round(p["x"], 3), "y": round(p["y"], 3),
            "w": round(p["w"], 2), "h": round(p["h"], 2),
            "face": p["face"], "net": p["net"],
        } for p in pads],
    }


def _by_ref(byref, ref):
    """Part by exact ref, else by prefix — KiCad re-annotation can add unit digits
    (U7 -> U71), and the fallback anchors must survive that."""
    if ref in byref:
        return byref[ref]
    for r, p in byref.items():
        if r.startswith(ref):
            return p
    return None


def island_geometry(parts, pads, board):
    """Five fixed-width islands, centred on their live anchor parts, plus the
    four derived gaps and the two free ends. The anchors make the plan follow
    the layout; the widths keep the stiff/flat regions the same size."""
    byref = {p["ref"]: p for p in parts}
    j = pads.get("j1")
    u3 = _by_ref(byref, "U7")
    sw = _by_ref(byref, "SW1")
    u7 = _by_ref(byref, "U4")
    ant = _by_ref(byref, "ANT1")
    anchors = [
        ant["x"] if ant else None,
        (u3["x"] - 0.30) if u3 else None,
        sw["x"] if sw else None,
        ((j["x0"] + j["x1"]) / 2) if j else None,
        (u7["x"] + u7["Lx"] / 2) if u7 else None,
    ]

    islands = []
    for name, w, c, fb in zip(ISLAND_NAMES, ISLAND_W, anchors, ISLAND_FALLBACK_C):
        c = fb if c is None else c
        islands.append({
            "name": name,
            "x0": round(c - w / 2, 3),
            "x1": round(c + w / 2, 3),
        })

    gaps = [{
        "name": GAP_NAMES[i],
        "x0": islands[i]["x1"],
        "x1": islands[i + 1]["x0"],
        "note": "",
    } for i in range(len(islands) - 1)]

    ends = [islands[0]["x0"], round(board - islands[-1]["x1"], 3)]
    return islands, gaps, ends


# --- zones: the bend strips ------------------------------------------------
# The bends are drawn as their own zones between the stiff islands (usually rule
# areas with the copper pour kept out). Read their outlines and the flat x
# extent gives the bend length directly - no hand table, no island arithmetic.
RE_ZONE = re.compile(r"\(zone\b")
RE_XY = re.compile(r"\(xy\s+([-\d.]+)\s+([-\d.]+)\)")
RE_PT = re.compile(r"\((?:start|mid|end)\s+([-\d.]+)\s+([-\d.]+)\)")
RE_Z_LAYER = re.compile(r"\(layer\s+\"([^\"]+)\"\)")
RE_Z_LAYERS = re.compile(r"\(layers\s+([^)]+)\)")
RE_Z_NAME = re.compile(r"\(name\s+\"([^\"]*)\"\)")
# a strip shorter than this is a sliver, not a bend
MIN_BEND = 0.30
# a hatched strip this close to a board end is a free end, not a bend between islands
END_MARGIN = 1.0


def _sub_block(blk, key):
    """First `(key ...)` sub-block of `blk`, parens balanced; None if absent."""
    m = re.search(r"\(%s\b" % key, blk)
    if not m:
        return None
    return blk[m.start():_paren_end(blk, m.start()) + 1]


def _zone_pts(blk):
    """Vertex list of a zone outline or filled polygon, arcs included by their
    start / mid / end points (enough for an extent, not for an exact offset)."""
    pts = [(float(a), float(b)) for a, b in RE_XY.findall(blk)]
    for m in re.finditer(r"\(arc\b", blk):
        arc = blk[m.start():_paren_end(blk, m.start()) + 1]
        pts += [(float(a), float(b)) for a, b in RE_PT.findall(arc)]
    return pts


def zones(text):
    """Every zone / rule area on the board, with its flat bbox in board mm."""
    out = []
    for m in RE_ZONE.finditer(text):
        st = m.start()
        blk = text[st:_paren_end(text, st) + 1]
        poly = _sub_block(blk, "polygon") or _sub_block(blk, "filled_polygon")
        pts = _zone_pts(poly) if poly else []
        if len(pts) < 3:
            continue
        xs = [p[0] for p in pts]
        ys = [p[1] for p in pts]
        lay = RE_Z_LAYER.search(blk)
        lays = RE_Z_LAYERS.search(blk)
        if lay:
            layer = lay.group(1)
        elif lays:
            layer = lays.group(1).replace('"', "").split()[0]
        else:
            layer = "?"
        nm = RE_Z_NAME.search(blk)
        out.append({
            "name": nm.group(1) if nm else "",
            "layer": layer,
            "keepout": ("(keepout" in blk) or ("(type keepout)" in blk),
            # a cross-hatched pour is the FPC way of saying "this strip may bend"
            "hatch": "(mode hatch)" in blk,
            "x0": round(min(xs), 3),
            "x1": round(max(xs), 3),
            "y0": round(min(ys), 3),
            "y1": round(max(ys), 3),
        })
    out.sort(key=lambda z: (z["x0"], z["x1"]))
    return out


def zone_geometry(zs, board, band):
    """Islands / gaps / ends derived from the board's zones, or None.

    Only **full-band strips** count: a bend or an island pour runs the whole
    flex width, whereas a pour fragment (a thermal spoke, a stub) does not.

    Ways a board can express its bends, tried in this order:
      * **cross-hatched pours** between the solid islands - the hatch is the FPC
        convention for "this copper may bend", and its x extent is the length
        (the ring board does exactly this: four hatched In1.Cu strips);
      * **rule areas / copper-kept-out strips** between the pours;
      * the pours are the zones and the unmatched spaces between them bend.
    A pour that runs the whole board has no bends cut into it, so this returns
    None and the caller keeps the island table.
    """
    if not zs or board <= 0 or band <= 0:
        return None

    wide = []
    for z in zs:
        if (z["y1"] - z["y0"]) < 0.70 * band:              # must span the flex band
            continue
        x0, x1 = max(0.0, z["x0"]), min(board, z["x1"])    # clip the tongue off
        if MIN_BEND <= (x1 - x0) <= 0.95 * board:          # not the whole board
            wide.append(dict(z, x0=round(x0, 3), x1=round(x1, 3)))
    if not wide:
        return None
    merged = _merge_zone_spans(wide)

    # a hatch strip at the very board end is a free end, not a bend between islands
    def interior(z):
        return z["x0"] >= END_MARGIN and z["x1"] <= board - END_MARGIN

    hatch = [z for z in merged if z["hatch"] and interior(z)]
    rule = [z for z in merged if z["keepout"] and interior(z)]

    if hatch:
        for z in hatch:
            z["bendsrc"] = "hatched pour"
        spans, mode = hatch, "bend zones"
    elif rule:
        for z in rule:
            z["bendsrc"] = "rule area"
        spans, mode = rule, "bend zones"
    else:
        covered = sum(z["x1"] - z["x0"] for z in merged)
        if covered <= 0.5 * board:
            # the zones are only the bend strips; the islands are not poured
            for z in merged:
                z["bendsrc"] = "strip"
            spans, mode = merged, "bend zones"
        else:
            # the pours are the zones, the unmatched spaces between them bend
            spans = [{"x0": a["x1"], "x1": b["x0"],
                      "layers": a["layers"] | b["layers"], "keepout": False,
                      "hatch": False, "bendsrc": "pour gap"}
                     for a, b in zip(merged, merged[1:])
                     if b["x0"] - a["x1"] >= MIN_BEND]
            if not spans:
                return None                  # one continuous pour: no bends to read
            mode = "island pours"

    gaps = []
    for i, z in enumerate(sorted(spans, key=lambda s: s["x0"])):
        w = z["x1"] - z["x0"]
        if w < MIN_BEND:
            return None
        name = z.get("name") or (GAP_NAMES[i] if len(spans) == len(GAP_NAMES) else "bend %d" % (i + 1))
        note = "%s · %s · %s" % (z.get("bendsrc", "zone"),
                                 "keepout" if z["keepout"] else "copper",
                                 "/".join(sorted(z["layers"])))
        gaps.append({
            "name": name,
            "x0": z["x0"],
            "x1": z["x1"],
            "note": note,
            "zone": True,
            "zoneW": round(w, 3),
        })
    if not gaps:
        return None

    # islands are the board between the bends, named as before when the count fits
    islands = []
    x = 0.0
    for i, g in enumerate(gaps):
        islands.append({
            "name": ISLAND_NAMES[i] if i < len(ISLAND_NAMES) else "island %d" % (i + 1),
            "x0": round(x, 3),
            "x1": g["x0"],
        })
        x = g["x1"]
    islands.append({
        "name": ISLAND_NAMES[len(gaps)] if len(gaps) < len(ISLAND_NAMES) else "island %d" % (len(gaps) + 1),
        "x0": round(x, 3),
        "x1": round(board, 3),
    })
    ends = [islands[0]["x0"], round(board - islands[-1]["x1"], 3)]
    return islands, gaps, ends, mode


def _merge_zone_spans(zs, tol=1e-6):
    """Fuse duplicates of one strip (e.g. an F.Cu and a B.Cu copy).

    Adjacent strips are kept apart even though they overlap by a few microns at
    the shared edge: the pours and the hatched bends tile the board that way, and
    merging on any overlap at all would swallow the island next to a bend.
    Two spans count as the same strip only when they overlap by half the smaller
    width or more.
    """
    out = []
    for z in sorted(zs, key=lambda s: (s["x0"], s["x1"])):
        wa = z["x1"] - z["x0"]
        target = None
        for last in out:
            wb = last["x1"] - last["x0"]
            overlap = min(last["x1"], z["x1"]) - max(last["x0"], z["x0"])
            if overlap >= 0.5 * min(wa, wb):
                target = last
                break
        if target is None:
            out.append({
                "name": z.get("name", ""),
                "x0": z["x0"],
                "x1": z["x1"],
                "layers": {z.get("layer", "?")},
                "keepout": bool(z.get("keepout")),
                "hatch": bool(z.get("hatch")),
            })
        else:
            target["x1"] = max(target["x1"], z["x1"])
            target["layers"].add(z.get("layer", "?"))
            target["keepout"] = target["keepout"] or bool(z.get("keepout"))
            target["hatch"] = target["hatch"] or bool(z.get("hatch"))
            target["name"] = target["name"] or z.get("name", "")
    return out



def parse(path, tongue=TONGUE_LEN):
    text = open(path, encoding="utf-8", newline="").read()

    # x extent of the outline (Edge.Cuts), then strip the fixed tongue so `board`
    # stays the formed arc length however far the lug reaches past the body.
    # The y extent is the flex band the zones have to span to count as a bend.
    outline = 0.0
    ylo, yhi = None, None
    for m in RE_EDGE.finditer(text):
        outline = max(outline, float(m.group(1)), float(m.group(3)))
        for y in (float(m.group(2)), float(m.group(4))):
            ylo = y if ylo is None else min(ylo, y)
            yhi = y if yhi is None else max(yhi, y)
    tongue = max(0.0, tongue)
    board = max(0.0, outline - tongue)
    band = ((yhi - ylo) if ylo is not None else 0.0) or 8.0

    parts = []
    pads = {}
    for m in RE_FP.finditer(text):
        st = text.index("(footprint", m.start())
        blk = text[st:_paren_end(text, st) + 1]

        ref_m = RE_REF.search(blk)
        if not ref_m:
            continue
        ref = ref_m.group(1)
        if ref in ("BAT1", "J1", "TP1", "SW1"):
            at = RE_AT.search(blk)
            if at:
                X, Y = float(at.group(1)), float(at.group(2))
                rot = float(at.group(3) or 0)
                lay = RE_LAYER.search(blk)
                face = lay.group(1) if lay else "F"
                layout = _pad_layout(blk, X, Y, rot, face)
                if layout:
                    pads[ref.lower()] = layout
            # the switch is a real placed part; the pad-only landings are not
            if ref != "SW1":
                continue
        if not REF_RE.search(ref):
            continue

        at = RE_AT.search(blk)
        if not at:
            continue
        X, Y = float(at.group(1)), float(at.group(2))
        rot = float(at.group(3) or 0)
        a = math.radians(rot)

        x0 = y0 = 1e9
        x1 = y1 = -1e9
        seen = False
        for p in RE_PAD.finditer(blk):
            px, py = float(p.group(2)), float(p.group(3))
            pw, ph = float(p.group(5)), float(p.group(6))
            ax = X + px * math.cos(a) + py * math.sin(a)
            ay = Y - px * math.sin(a) + py * math.cos(a)
            hw = (pw * abs(math.cos(a)) + ph * abs(math.sin(a))) / 2
            hh = (pw * abs(math.sin(a)) + ph * abs(math.cos(a))) / 2
            x0, x1 = min(x0, ax - hw), max(x1, ax + hw)
            y0, y1 = min(y0, ay - hh), max(y1, ay + hh)
            seen = True
        if not seen:
            continue

        Lx, Wy = x1 - x0, y1 - y0
        fab = _fab_bbox(blk)
        if fab:
            w, h = fab
            if ((rot % 180) + 180) % 180 == 90:
                w, h = h, w
            Lx, Wy = w, h

        pkg = re.sub(r"^(?:Library|Vendor):", "", m.group(1))
        lay = RE_LAYER.search(blk)
        parts.append({
            "id": ref.lower(),
            "ref": ref,
            "name": (RE_VAL.search(blk).group(1) if RE_VAL.search(blk) else ""),
            "face": lay.group(1) if lay else "F",
            "x": X,
            "y": Y,
            "Lx": round(Lx, 2),
            "Wy": round(Wy, 2),
            "H": seated_height(pkg),
            "src": height_source(pkg),
        })

    parts.sort(key=lambda p: p["x"])
    zs = zones(text)
    zg = zone_geometry(zs, board, band) if (parts and board > 0) else None
    if zg:
        islands, gaps, ends, zone_src = zg
    elif parts and board > 0:
        islands, gaps, ends = island_geometry(parts, pads, board)
        zone_src = "island table (no bend zones on the board)"
    else:
        islands, gaps, ends = [], [], []
        zone_src = "no geometry (empty board)"

    return {
        # Bump when the payload shape changes. The viewer refuses a payload with a
        # different schema rather than drawing it, so a --watch process left over
        # from an older sync_pcb.py cannot hide a newly added part (SW1).
        "schema": 2,
        "board": round(board, 2),
        "outline": round(outline, 2),
        "tongue": round(tongue, 2),
        "band": round(band, 2),
        "parts": parts,
        "pads": pads,
        "islands": islands,
        "gaps": gaps,
        "ends": ends,
        "zones": zs,
        "zoneSrc": zone_src,
        "src": os.path.basename(path),
        "at": int(time.time() * 1000),
    }


def write_sidecars(data, outdir=HERE):
    js = "window.RING_PCB = " + json.dumps(data, indent=1) + ";\n"
    with open(os.path.join(outdir, "parts-data.js"), "w", encoding="utf-8") as f:
        f.write(js)
    with open(os.path.join(outdir, "pcb-data.json"), "w", encoding="utf-8") as f:
        json.dump(data, f, indent=1)
    return len(data["parts"])


def serve(pcb, port, tongue=TONGUE_LEN):
    class Handler(http.server.SimpleHTTPRequestHandler):
        def __init__(self, *a, **kw):
            super().__init__(*a, directory=HERE, **kw)

        def end_headers(self):
            self.send_header("Cache-Control", "no-store, max-age=0")
            super().end_headers()

        def do_GET(self):
            if self.path.split("?")[0] == "/pcb-data.json":
                try:
                    payload = json.dumps(parse(pcb, tongue)).encode("utf-8")
                except Exception as e:  # noqa: BLE001
                    self.send_error(500, "parse failed: %s" % e)
                    return
                self.send_response(200)
                self.send_header("Content-Type", "application/json; charset=utf-8")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload)
                return
            super().do_GET()

        def log_message(self, fmt, *a):
            try:
                msg = fmt % a
            except Exception:  # noqa: BLE001
                msg = str(fmt)
            if "pcb-data" in msg or "favicon" in msg:
                return
            sys.stderr.write("  %s\n" % msg)

    socketserver.TCPServer.allow_reuse_address = True
    with socketserver.TCPServer(("127.0.0.1", port), Handler) as httpd:
        url = "http://127.0.0.1:%d/index.html" % port
        print("ring viewer  ->  %s" % url)
        print("board file   ->  %s" % pcb)
        print("live data    ->  %s/pcb-data.json   (re-parsed on every request)" % url.rsplit("/", 1)[0])
        print("Ctrl-C to stop.")
        threading.Timer(0.6, lambda: webbrowser.open(url)).start()
        try:
            httpd.serve_forever()
        except KeyboardInterrupt:
            print("\nstopped")


def watch(pcb, interval=1.0, quiet=False, tongue=TONGUE_LEN):
    """Rewrite the sidecars whenever the board file changes.

    This is the answer for a file:// viewer: a browser refuses to fetch() a local
    file, so the page can only pick up data through a <script> tag. Keeping that
    snapshot up to date on every save means a plain reload is always current,
    without a server or a browser security flag.
    """
    print("watching %s" % pcb)
    print("  every save rewrites parts-data.js + pcb-data.json")
    if tongue:
        print("  board length excludes the fixed %.2f mm tongue" % tongue)
    print("  reload index.html to see it - Ctrl-C to stop.\n")
    last = None
    try:
        while True:
            try:
                m = os.path.getmtime(pcb)
            except OSError:
                if last is not None:
                    print("  board file disappeared")
                last = None
                time.sleep(interval)
                continue
            if m != last:
                last = m
                try:
                    data = parse(pcb, tongue)
                    n = write_sidecars(data)
                    print("  %s  %2d packages, board %.2f mm, %s"
                          % (time.strftime("%H:%M:%S"), n, data["board"], _bends(data)))
                except Exception as e:  # noqa: BLE001
                    print("  %s  parse failed: %s" % (time.strftime("%H:%M:%S"), e))
            time.sleep(interval)
    except KeyboardInterrupt:
        print("\nstopped")


def _lug(data):
    """` + tongue 6.00` suffix for the console summary; empty when there is none."""
    t = data.get("tongue") or 0.0
    return " + tongue %.2f" % t if t else ""


def _bends(data):
    """`bends 3.82/4.18/... mm · <source>` for the console summary."""
    gaps = "/".join("%.2f" % (g["x1"] - g["x0"]) for g in data.get("gaps") or [])
    if not gaps:
        return "no geometry"
    return "bends %s mm · %s" % (gaps, data.get("zoneSrc") or "island table")


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--pcb", default=DEFAULT_PCB, help="path to the .kicad_pcb (defaults to pcba/ring/ring.kicad_pcb)")
    ap.add_argument("--serve", nargs="?", const=8777, type=int, metavar="PORT",
                    help="serve the viewer with live data (default port 8777)")
    ap.add_argument("--watch", action="store_true",
                    help="keep parts-data.js in step with the board so a plain "
                         "file:// reload is always current (no server needed)")
    ap.add_argument("--quiet", action="store_true")
    ap.add_argument("--no-scrape", action="store_true",
                    help="skip the 3D model height scrape; use the PKG_H table only")
    ap.add_argument("--tongue", type=float, default=TONGUE_LEN, metavar="MM",
                    help="fixed length of the battery-end tongue to subtract from the "
                         "outline (default %.2f mm, 0 = no tongue)" % TONGUE_LEN)
    args = ap.parse_args()
    global SCRAPE_MODE
    SCRAPE_MODE = not args.no_scrape
    tongue = max(0.0, args.tongue)

    pcb = os.path.abspath(args.pcb)
    if not os.path.isfile(pcb):
        sys.exit("board file not found: %s" % pcb)

    if args.serve:
        serve(pcb, args.serve, tongue)
        return

    if args.watch:
        data = parse(pcb, tongue)
        write_sidecars(data)
        print("read %s  (board %.2f mm%s, %d packages, %s)\n"
              % (os.path.basename(pcb), data["board"], _lug(data), len(data["parts"]), _bends(data)))
        watch(pcb, quiet=args.quiet, tongue=tongue)
        return

    data = parse(pcb, tongue)
    n = write_sidecars(data)
    if not args.quiet:
        print("read %s  (board %.2f mm%s)"
              % (os.path.basename(pcb), data["board"], _lug(data)))
        print("  %2d packages -> parts-data.js + pcb-data.json" % n)
        print("  %s" % _bends(data))
        if not n:
            print("  the board has no outline/parts yet - the viewer keeps its hand fallback")
        for p in data["parts"]:
            src = p.get("src") or "PKG_H"
            print("    %-5s %s.Cu (%6.2f,%5.2f)  %.2f x %.2f x %.2f  %s"
                  % (p["ref"], p["face"], p["x"], p["y"], p["Lx"], p["Wy"], p["H"], p["name"]))
            print("        %-4s height from %s" % (p["ref"], src))


if __name__ == "__main__":
    main()
