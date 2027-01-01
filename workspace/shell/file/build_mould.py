"""Build `shell/mould.FCStd` -- a TWO-PART MOULD for casting the pilOt ring PCB + cell
in biocompatible epoxy, as a *different approach* from `shell/inner_shell.FCStd`
(which prints a hollow shell; this casts a solid epoxy part from a reusable mould).

Single source of truth, nothing retyped:
  * `const RING` in code/ring-viewer/index.html      (read live)
  * `code/ring-viewer/sync_pcb.py` on kicad/tx-ir/ring/ring/ring.kicad_pcb
                                                    (live board: islands, parts, pads)

Run headless:   freecadcmd.exe shell\\build_mould.py
Inside FreeCAD: exec(open(r"...\\shell\\build_mould.py").read())

Outputs: shell/mould.FCStd  (two bodies: `InnerRing` + `OuterCap`)
         shell/mould.step   (both bodies, one STEP)
         shell/mould_InnerRing.step / shell/mould_OuterCap.step

PLAN + DECISIONS live in shell/mould.md.  Read that first.

--------------------------------------------------------------------------------
MOULD MODEL (see mould.md for the full plan; numbers below are the build inputs)

Two parts, split horizontally at z = +Z_CAV (the cavity rim):
  * InnerRing -- ring at the bottom + full-height inner wall + outer wall; you lay
                 the rolled FPCB into it FIRST, then drop in the CT150732 cell +
                 tongue, then add the OuterCap.  Cavity opens UP.
  * OuterCap  -- closes the top; carries the POUR sprue + VENT; seats on InnerRing.

Cavity (where the biocompatible epoxy goes), ring axis = Z, angle convention
identical to the inner shell (viewer angle, clockwise from east; P3(r,th,z)):
  * inner radius  R_CAV_IN   -- mould inner wall; PCB+cell sit inside, epoxy pots
  * outer radius  R_CAV_OUT  -- = PCB/cell outer envelope + clearance + EPX
  * z +-Z_CAV                -- board +-4.0 + clearance + EPX (+ cell)
  * FULL 360 deg ring        -- epoxy fills the whole ring; PCB/cell are inside

EXCLUSION ZONES -- epoxy cannot enter; mould reliefs cut open, nothing covered:
  1 AntennaKeepout     ANT1 keepout x[0,5.5] y[0,2.6] no-copper (all layers), both sides
  2 SW1_PushButton     OMRON B3U-1100P F.Cu, top-actuated; body + actuator clearance
  3 J1_FCu_Power       F.Cu copy of J1 pogo pads (pad1 /5V_IN + pad2 GND), keep clear
  4 ResetJ2_KeepClear  rectangle over reset TP2 (/RESET) + J2 SWD 4P, B.Cu side
  5 D1_IR_Pointing     SFH4646 IR LED, F.Cu; lens/pointing (-z) face kept clear

POUR / VENT (decision in mould.md): single sprue on OuterCap, lowest-point logic,
pour slowly + vent at highest point + optional vacuum degas; POUR_ANGLE / VENT_ANGLE
in a clean sector (no exclusion zone), checked at build time.

NOTE: this build does NOT re-derive the inner shell's conforming pockets; the
cavity is a clean 360 deg ring + reliefs (see mould.md "Simplifications").
"""

import math
import os
import re
import sys

import FreeCAD as App
import Part

# ---------------------------------------------------------------- paths
HERE = os.path.dirname(os.path.abspath(__file__))
PROJECT = os.path.dirname(HERE)
PCB = os.path.join(PROJECT, "kicad", "tx-ir", "ring", "ring", "ring.kicad_pcb")
VIEWER = os.path.join(PROJECT, "code", "ring-viewer")
INDEX = os.path.join(VIEWER, "index.html")

DOC_NAME = "mould"
FCSTD = os.path.join(HERE, "mould.FCStd")
STEP_ALL = os.path.join(HERE, "mould.step")
STEP_BASE = os.path.join(HERE, "mould_Base.step")
STEP_CAP = os.path.join(HERE, "mould_Cap.step")
STL_BASE = os.path.join(HERE, "mould_Base.stl")
STL_CAP = os.path.join(HERE, "mould_Cap.stl")

sys.path.insert(0, VIEWER)
import sync_pcb  # noqa: E402

DEG = 180.0 / math.pi

# ---------------------------------------------------------------- RING (live)
def ring_mm():
    src = open(INDEX, encoding="utf-8").read()
    block = src[src.index("const RING = {"):src.index("  /* drawing (px) */")]

    def get(key):
        m = re.search(r"\b%s:\s*(-?[\d.]+)" % re.escape(key), block)
        if not m:
            raise RuntimeError("RING key %r not found" % key)
        return float(m.group(1))

    mm = {k: get(k) for k in
          ("cellInner", "tailH", "l1", "flex", "board", "cellStartX", "antX", "keepout")}
    mm["cellLength"] = float(re.search(r"\blength:\s*([\d.]+)", block).group(1))
    mm["cellWidth"] = float(re.search(r"\bwidth:\s*([\d.]+)", block).group(1))
    mm["cellThick"] = float(re.search(r"\bthickness:\s*([\d.]+)", block).group(1))
    mm["R_CI"] = mm["cellInner"]
    mm["R_BI"] = mm["cellInner"] + mm["tailH"]            # B.Cu inner radius
    mm["R_FO"] = mm["R_BI"] + mm["flex"]                  # F.Cu outer radius
    mm["R_N"] = mm["R_BI"] + mm["flex"] / 2.0
    mm["DPM"] = DEG / mm["R_N"]
    return mm

MM = ring_mm()

# ---------------------------------------------------------------- board data
sync_pcb.REF_RE = re.compile(r"^(?!BAT1$|J1$|J2$|TP1$|TP2$|TH1$).+")
BOARD = sync_pcb.parse(PCB)
if abs(BOARD["board"] - MM["board"]) > 0.01:
    raise RuntimeError("board length drift: sync_pcb %.3f vs RING %.3f"
                       % (BOARD["board"], MM["board"]))
ISLAND_X = [(i["x0"], i["x1"]) for i in BOARD["islands"]]
GAP_X = [(g["x0"], g["x1"]) for g in BOARD["gaps"]]
R_BI = MM["R_BI"]
R_N = MM["R_N"]
Z_RIB = 4.0                                               # board width 8 -> z = y - 4

# ---------------------------------------------------------------- parameters
# Epoxy coating thickness (the cast part's epoxy wall around PCB + cell) and the
# placement clearance between part and mould cavity.  Mould wall = mould material.
EPX = 0.60          # biocompatible epoxy thickness over everything else (mm)
PART_CLR = 0.30     # clearance part -> cavity wall, per side (mm)
MOLD_WALL = 3.00    # mould material thickness (mm)

# radial envelope of PCB + cell inside the cavity (measured against inner shell:
# B.Cu inward ~9.83, F.Cu parts ~+1.2, cell outer 12.05, +EPX + clearance).
R_ENV_IN = 9.50                                           # nothing inside this
CELL_TMAX = 1.55                                          # CT150732 datasheet max thickness
R_CELL_OUT = MM["cellInner"] + CELL_TMAX                  # 12.05
R_ENV_OUT = max(R_CELL_OUT, R_BI + MM["flex"] + 1.2)      # cell 12.05 / F.Cu parts ~12.1

R_CAV_IN = R_ENV_IN - PART_CLR                            # mould inner wall
# R_CAV_OUT / R_MOLD_IN / R_MOLD_OUT computed AFTER _init_profile (conforming r_cav_out)

Z_CAV = 4.00 + PART_CLR + EPX                             # board +-4.0; cell +-3.6
Z_MOLD = Z_CAV + MOLD_WALL

# ---- pour + vent (decision: single sprue, lowest point, vent highest; see mould.md)
POUR_ANGLE = 270.0   # clean cell-arc sector; no exclusion zone; on OuterCap outer rim
VENT_ANGLE = 90.0    # highest point; clean; on OuterCap outer rim
POUR_D = 2.0         # sprue diameter (mm)
VENT_D = 1.0         # vent diameter (mm)

# ---------------------------------------------------------------- board->ring chain
def _chain(islands, gaps, r_face, r_n):
    """Board arc as flats + bend fillets, viewer clockwise (copied from inner shell)."""
    L = [b - a for a, b in islands]
    G = [b - a for a, b in gaps]
    turns = [(L[k] / 2.0 + G[k] + L[k + 1] / 2.0) / r_n for k in range(len(G))]
    end_a, end_b = (L[0] / 2.0) / r_n, (L[-1] / 2.0) / r_n

    def rot(dx, dy, a):
        c, s = math.cos(a), math.sin(a)
        return dx * c - dy * s, dx * s + dy * c

    x, y = r_face, 0.0
    dx, dy = rot(0.0, 1.0, end_a)
    pts = [(x, y)]
    for k in range(len(L)):
        n = max(2, int(L[k] / 0.2))
        for s in range(1, n + 1):
            pts.append((x + dx * L[k] * s / n, y + dy * L[k] * s / n))
        x, y = x + dx * L[k], y + dy * L[k]
        if k < len(G):
            r = G[k] / turns[k]
            cx, cy = x - dy * r, y + dx * r
            a0 = math.atan2(y - cy, x - cx)
            n = max(8, int(math.degrees(abs(turns[k])) / 0.4))
            for s in range(1, n + 1):
                a = a0 + turns[k] * s / n
                pts.append((cx + r * math.cos(a), cy + r * math.sin(a)))
            x, y = cx + r * math.cos(a0 + turns[k]), cy + r * math.sin(a0 + turns[k])
            dx, dy = rot(dx, dy, turns[k])
    pts = [(px, -py) for px, py in pts]
    tab = []
    run = 0.0
    xtab = []
    for i, (px, py) in enumerate(pts):
        th = (-math.degrees(math.atan2(py, px))) % 360.0
        tab.append((th, math.hypot(px, py)))
        if i:
            qx, qy = pts[i - 1]
            run += math.hypot(px - qx, py - qy)
        xtab.append((run, th))
    return dict(tab=sorted(tab), xtab=xtab,
                a_end=math.degrees(sum(turns) + end_a + end_b))

CHAIN = _chain(ISLAND_X, GAP_X, R_BI, R_N)

def _interp(table, key):
    lo, hi = 0, len(table) - 1
    if key <= table[0][0]:
        return table[0][1]
    if key >= table[hi][0]:
        return table[hi][1]
    while hi - lo > 1:
        mid = (lo + hi) // 2
        if table[mid][0] <= key:
            lo = mid
        else:
            hi = mid
    k0, v0 = table[lo]
    k1, v1 = table[hi]
    return v0 + (v1 - v0) * (key - k0) / (k1 - k0) if k1 != k0 else v0

def th_of(x):
    """Board flat x -> ring angle (viewer deg, clockwise from east)."""
    return _interp(CHAIN["xtab"], min(max(x, 0.0), CHAIN["xtab"][-1][0]))

# ---------------------------------------------------------------- flat-island + bend-zone profile
# Conforming seat, copied from shell/build_inner_shell.py: flat islands + meshed bend
# zones (r = gap/turn, R3.9-5.4 at the seat, board arc 207.86 deg) + cell seat + handover
# tapers + cell.  This is the "flat island + bend zone layout"; the mould follows it.
CELL_FACE = MM["cellInner"] - 0.10                        # cell seat 10.40
CELL_TOP = MM["cellInner"] + CELL_TMAX + 0.05             # rim ref 12.10  (set CELL_TMAX below)
PCB_T = MM["flex"]                                        # 0.260 outer film
PART_H = 1.20                                             # room for outermost F.Cu parts (est.)
TAPER_E0 = 202.0
TAPER_E1 = MM["cellStartX"] * MM["DPM"]
TAPER_W0 = TAPER_E1 + MM["cellLength"] / (MM["cellInner"] + 1.5) * DEG
TAPER_W1 = None  # set after th_of ready

def r_chain(th):
    return _interp(CHAIN["tab"], th)

def smoothstep(u):
    u = min(1.0, max(0.0, u)); return u * u * (3 - 2 * u)

def r_outer(th):
    """Inner-shell seat radius r_outer(th): flat islands + bend fillets + cell + tapers."""
    th = th % 360.0                                       # θ=0 and θ=360 identical (no seam sliver)
    if th >= TAPER_W0 or th <= TAPER_W1:
        span = (TAPER_W1 - TAPER_W0) % 360.0
        u = smoothstep(((th - TAPER_W0) % 360.0) / span)
        return CELL_FACE + (E_START_R - CELL_FACE) * u
    if TAPER_E1 <= th <= TAPER_W0:
        return CELL_FACE
    if TAPER_E0 <= th < TAPER_E1:
        u = smoothstep((th - TAPER_E0) / (TAPER_E1 - TAPER_E0))
        return E_START_R + (CELL_FACE - E_START_R) * u
    return r_chain(th)

# CELL_TOP/TAPER_W1/E_START_R need CELL_TMAX + th_of; CELL_TMAX is set in params below,
# so these are finalised in _init_profile() called once params are ready.
E_START_R = None

def _init_profile(cell_tmax):
    global CELL_TOP, TAPER_W1, E_START_R
    CELL_TOP = MM["cellInner"] + cell_tmax + 0.05
    TAPER_W1 = th_of(0.45)
    E_START_R = r_chain(TAPER_E0)

def r_cav_out(th):
    """Mould cavity OUTER radius: inner-shell shape + part + clearance + epoxy."""
    th = th % 360.0
    base = r_outer(th) + PCB_T + PART_H
    r = max(base, MM["cellInner"] + CELL_TMAX, CELL_TOP)
    return r + PART_CLR + EPX

def band(a0, a1, z0, z1, r_in, r_out, step=1.0):
    """Solid between two radius functions over an angular range, extruded in z (inner shell)."""
    n = max(2, int(abs(a1 - a0) / step) + 1)
    th = [a0 + (a1 - a0) * i / (n - 1) for i in range(n)]
    rin = r_in if callable(r_in) else (lambda t: r_in)
    rout = r_out if callable(r_out) else (lambda t: r_out)
    pts = ([P3(rin(t), t) for t in th] + [P3(rout(t), t) for t in reversed(th)])
    return (Part.Face(Part.makePolygon(pts, True)).extrude(App.Vector(0, 0, z1 - z0))
            .translate(App.Vector(0, 0, z0)))

# finalise profile, then size mould around conforming cavity
_init_profile(CELL_TMAX)
R_CAV_OUT = max(r_cav_out(i * 0.5) for i in range(720))   # conforming max -> outer wall >= MOLD_WALL
R_MOLD_IN = R_CAV_IN - MOLD_WALL                          # mould material inner
R_MOLD_OUT = R_CAV_OUT + MOLD_WALL                        # mould material outer

# minimum wall thickness floor for THIS mould (user: all walls > 1.1 mm); see thickness check
MIN_WALL = 1.1

# ---------------------------------------------------------------- geometry helpers
def P3(r, th, z=0.0):
    a = math.radians(-th)
    return App.Vector(r * math.cos(a), r * math.sin(a), z)

def annulus(r0, r1, z0, z1):
    outer = Part.makeCylinder(r1, z1 - z0, App.Vector(0, 0, z0))
    inner = Part.makeCylinder(r0, z1 - z0, App.Vector(0, 0, z0))
    return outer.cut(inner)

def flat_box(a0, a1, z0, z1, r_from, r_to, d=None):
    """Tangent-box cut; rectangle in the board's own frame (from inner shell)."""
    mid = (a0 + a1) / 2.0
    d = R_BI if d is None else d
    sa = d * math.tan(math.radians(a0 - mid))
    sb = d * math.tan(math.radians(a1 - mid))
    y0, y1 = -max(sa, sb), -min(sa, sb)
    b = Part.makeBox(r_to - r_from, y1 - y0, z1 - z0)
    b.translate(App.Vector(r_from, y0, z0))
    b.rotate(App.Vector(0, 0, 0), App.Vector(0, 0, 1), -mid)
    return b

def z_of(y):
    return y - Z_RIB

# ---------------------------------------------------------------- footprint pads (live)
def _paren_end(t, st):
    depth = 0
    for i in range(st, len(t)):
        if t[i] == '(':
            depth += 1
        elif t[i] == ')':
            depth -= 1
            if depth == 0:
                return i
    raise ValueError("unbalanced parens")

def fp_block(ref):
    text = open(PCB, encoding="utf-8", newline="").read()
    for m in sync_pcb.RE_FP.finditer(text):
        st = text.index("(footprint", m.start())
        blk = text[st:_paren_end(text, st) + 1]
        if re.search(r'\(property "Reference" "%s"' % re.escape(ref), blk):
            return blk
    raise RuntimeError("footprint %s not found" % ref)

def fp_at(ref):
    blk = fp_block(ref)
    at = sync_pcb.RE_AT.search(blk)
    return float(at.group(1)), float(at.group(2)), float(at.group(3) or 0.0)

def fp_pads(ref, layer=None):
    """Absolute pad centres/sizes; optional F.Cu / B.Cu filter."""
    blk = fp_block(ref)
    X, Y, rot = fp_at(ref)
    a = math.radians(rot)
    out = []
    for m in re.finditer(
            r'\(pad "([^"]*)" (\w+)[^\n]*\n\s*\(at ([-\d.]+) ([-\d.]+)(?: ([-\d.]+))?\)'
            r'\r?\n\s*\(size ([-\d.]+) ([-\d.]+)\)\r?\n\s*\(layers ([^\)]*)\)', blk):
        layers = m.group(8)
        if layer and (('"%s.Cu"' % layer) not in layers):
            continue
        px, py = float(m.group(3)), float(m.group(4))
        out.append(dict(n=m.group(1), type=m.group(2),
                        x=X + px * math.cos(a) + py * math.sin(a),
                        y=Y - px * math.sin(a) + py * math.cos(a),
                        w=float(m.group(6)), h=float(m.group(7)), layers=layers))
    return out

# ---------------------------------------------------------------- exclusion zones
# board-frame rectangle helpers -> ring tangent box; `side` = 'inner'(B.Cu) / 'outer'(F.Cu)/'both'
ZMARGIN = 0.5

def _zone(name, x0, y0, x1, y1, side, r_in=None, r_out=None, zpad=ZMARGIN, zspan=None):
    a0, a1 = sorted((th_of(x0), th_of(x1)))
    z0, z1 = sorted((z_of(y0), z_of(y1)))
    z0 -= zpad
    z1 += zpad
    if zspan is not None:
        z0, z1 = zspan
    # radial span: always cut through the mould wall; choose side
    if side == "inner":            # B.Cu / bore side: open on inner wall
        r_from = (r_in if r_in is not None else R_MOLD_IN - 1.0)
        r_to = (r_out if r_out is not None else R_CAV_IN + 0.2)
    elif side == "outer":          # F.Cu / cell side: open on outer wall
        # conforming outer wall: start just inside the local r_cav_out so the relief always reaches it
        mid = (a0 + a1) / 2.0
        ro = min(r_cav_out(a0), r_cav_out(a1), r_cav_out(mid))
        r_from = (r_in if r_in is not None else ro - 0.5)
        r_to = (r_out if r_out is not None else R_MOLD_OUT + 1.0)
    else:                          # both: through everything
        r_from = (r_in if r_in is not None else R_MOLD_IN - 1.0)
        r_to = (r_out if r_out is not None else R_MOLD_OUT + 1.0)
    return dict(name=name, solid=flat_box(a0, a1, z0, z1, r_from, r_to),
                a0=a0, a1=a1, z0=z0, z1=z1, side=side, r_from=r_from, r_to=r_to)

def _pad_hole(name, px, py, pad_r, side, extra=0.0):
    """One CIRCULAR through-hole in the mould wall at a pad; pad stays exposed,
    potting material can flow around it.  Cylinder axis = local radial direction.
    (replaces a rectangular relief with per-pad circular holes)."""
    a = th_of(px)
    z = z_of(py)
    r = pad_r + extra
    ca = math.cos(math.radians(-a)); sa = math.sin(math.radians(-a))
    direction = App.Vector(ca, sa, 0.0)
    if side == "inner":            # B.Cu / bore side wall
        base = App.Vector((R_MOLD_IN - 1.0) * ca, (R_MOLD_IN - 1.0) * sa, z)
        length = (R_CAV_IN - R_MOLD_IN) + 2.0
        r_from = R_MOLD_IN - 1.0; r_to = R_CAV_IN + 0.2
    else:                          # F.Cu / outer side wall (conforming)
        ro = r_cav_out(a)
        r0 = ro - 1.0
        base = App.Vector(r0 * ca, r0 * sa, z)
        length = (R_MOLD_OUT - ro) + 2.0
        r_from = r0; r_to = R_MOLD_OUT + 1.0
    solid = Part.makeCylinder(r, length, base, direction)
    return dict(name=name, solid=solid, a0=a, a1=a, z0=z - r, z1=z + r,
                side=side, r_from=r_from, r_to=r_to, pad=(px, py), hole_d=2 * r)

def build_zones():
    # BASE inner (bore) wall: COMPLETELY complete; ONLY inner holes = the 5 debug pads
    # (J2 SWD 4 + reset TP2).  OUTER ring of the BASE carries outer features
    # (antenna / D1 / SW1 / J1-F.Cu).  Cap closes + pour/vent.  (renamed Base + Cap.)
    inner_zones = []   # -> cut in BASE inner wall only   (exactly 5 holes)
    outer_zones = []   # -> cut in BASE outer wall only
    cap_zones = []     # -> cut in CAP only

    # 1. antenna keepout -- no copper any layer; user: **antenna keepout is just OUTER**.
    #    ANT1 centre antX, width `keepout` -> x[antX-keepout/2, antX+keepout/2]; KiCad
    #    x[0,5.5] y[0,2.6]; ANT1 2450AT18x100 inside.  relief on OUTER wall only.  keep epoxy out.
    ak_x0 = MM["antX"] - MM["keepout"] / 2.0
    ak_x1 = MM["antX"] + MM["keepout"] / 2.0
    ak_y0, ak_y1 = 0.0, 2.6
    outer_zones.append(_zone("AntennaKeepout", ak_x0, ak_y0, ak_x1, ak_y1, "outer"))

    # 2. push button SW1 (OMRON B3U-1100P, F.Cu, top-actuated). 3.0x2.5 body;
    #    keep actuator + body clear; nothing pots over it. outer (F.Cu) side.
    sx, sy, srot = fp_at("SW1")
    hw, hh = 1.5 + 0.3, 1.25 + 0.3 + 0.6      # body half + clearance + actuator
    outer_zones.append(_zone("SW1_PushButton", sx - hw, sy - hh, sx + hw, sy + hh, "outer",
                           zspan=(-Z_CAV + 0.0, Z_CAV)))

    # 3. F.Cu side of J1 power. F.Cu copy of pad1 /5V_IN + pad2 GND (Ø2.4, pitch 4.4).
    #    **two CIRCULAR holes** (not a rectangle): one per charging pad; pad stays exposed;
    #    potting material can flow AROUND it; hole Ø2.6 (+0.2 over pad Ø2.4); F.Cu (outer).
    pads = sorted(fp_pads("J1", layer="F"), key=lambda p: p["n"])
    if not pads:
        raise RuntimeError("J1 F.Cu pads not found")
    for p in pads:
        outer_zones.append(_pad_hole("J1_FCu_Power.pad%s.circle" % p["n"],
                                   p["x"], p["y"], p["w"] / 2.0, "outer", extra=0.10))

    # 4. **debug J2 + reset: per-pad CIRCULAR holes** (not a rectangle). J2 SWD 4P (Ø1.0
    #    pitch1.27) + reset TP2 /RESET Ø1.0; B.Cu inner side; pads exposed; holes per pad.
    #    These are the **ONLY 5 holes in InnerRing**; everything else is on the OuterCap.
    for p in fp_pads("J2", layer="B"):
        inner_zones.append(_pad_hole("J2_debug.pad%s.circle" % p["n"], p["x"], p["y"],
                                     p["w"] / 2.0, "inner", extra=0.10))
    for p in fp_pads("TP2", layer="B"):
        inner_zones.append(_pad_hole("Reset_TP2.circle", p["x"], p["y"],
                                     p["w"] / 2.0, "inner", extra=0.10))

    # 5. IR LED pointing side of SFH4646 (D1, F.Cu, 940nm sidelooker; lens faces -y).
    #    user: **D1 IR pointing is just OUTER**. keep F.Cu footprint + pointing face clear;
    #    relief on OUTER wall only. (ring -z emission note: inner shell opens a -z IR rim
    #    window; here mould relief is outer-radial per request.)
    dx_, dy_, drot = fp_at("D1")
    body_w, body_h = 3.1 / 2 + 0.3, 2.25 / 2 + 0.3
    outer_zones.append(_zone("D1_IR_Pointing", dx_ - body_w, dy_ - body_h, dx_ + body_w, dy_ + body_h,
                           "outer", zspan=(-Z_CAV, Z_CAV)))

    return inner_zones, outer_zones, cap_zones

# ---------------------------------------------------------------- mould bodies
def build():
    inner_zones, outer_zones, cap_zones = build_zones()
    zones = inner_zones + outer_zones + cap_zones

    zlo = -Z_CAV - MOLD_WALL
    # ---- conforming cavity: flat islands + bend zones + cell + tapers; r_out = r_cav_out(th)
    cav = lambda z0, z1: band(0.0, 360.0, z0, z1, R_CAV_IN, r_cav_out, 4.0)   # noqa: E731
    # ---- BASE (bottom + inner wall + outer wall; opens up to +Z_CAV)
    # mould body outer/inner are constant -> annulus; only the CAVITY is conforming `band`.
    inner_shell = annulus(R_MOLD_IN, R_MOLD_OUT, zlo, Z_CAV)
    inner = inner_shell.cut(cav(-Z_CAV + 0.01, Z_CAV))                   # leave mould bottom
    # ---- CAP (closes top; own inner+outer walls; seats on Base rim)
    cap_shell = annulus(R_MOLD_IN, R_MOLD_OUT, Z_CAV, Z_MOLD)
    cap = cap_shell.cut(cav(Z_CAV - 0.01, Z_MOLD - MOLD_WALL))           # leave top ring

    # ---- exclusion reliefs.  BASE inner wall: ONLY 5 holes (J2 4 + reset); base is
    #      otherwise complete.  BASE outer ring: antenna + SW1 + J1 + D1 (outer features).
    #      CAP: only pour + vent (below) unless cap_zones added.
    for z in inner_zones:
        inner = inner.cut(z["solid"])
    for z in outer_zones:
        inner = inner.cut(z["solid"])
    for z in cap_zones:
        cap = cap.cut(z["solid"])

    # ---- pour sprue + vent on OuterCap (through top into cavity)
    def hole(angle, dia, base_r):
        a = math.radians(-angle)
        c = App.Vector(base_r * math.cos(a), base_r * math.sin(a), Z_CAV - 1.0)
        return Part.makeCylinder(dia / 2.0, MOLD_WALL + 2.0, c, App.Vector(0, 0, 1))
    pour_r = R_MOLD_OUT - MOLD_WALL / 2.0
    cap = cap.cut(hole(POUR_ANGLE, POUR_D, pour_r))
    cap = cap.cut(hole(VENT_ANGLE, VENT_D, pour_r))

    return inner, cap, zones

# ---------------------------------------------------------------- pour-angle sanity
def zone_angle_ranges(zones):
    out = []
    for z in zones:
        a0 = z["a0"] % 360.0; a1 = z["a1"] % 360.0
        out.append((z["name"], round(a0, 1), round(a1, 1)))
    return out

def angle_in_any(ang, zones):
    ang %= 360.0
    for z in zones:
        a0 = z["a0"] % 360.0; a1 = z["a1"] % 360.0
        if a0 <= a1:
            if a0 - 0.5 <= ang <= a1 + 0.5:
                return z["name"]
        else:
            if ang >= a0 - 0.5 or ang <= a1 + 0.5:
                return z["name"]
    return None

def main():
    inner, cap, zones = build()

    doc = App.newDocument(DOC_NAME)
    oi = doc.addObject("Part::Feature", "Base")
    oi.Shape = inner
    oi.Label = "Base (lay FPCB in first; opens up; z<+Z_CAV)"
    oc = doc.addObject("Part::Feature", "Cap")
    oc.Shape = cap
    oc.Label = "Cap (closes top; pour + vent; seats on Base)"

    meta = doc.addObject("App::FeatureTest", "MouldMeta")
    meta.addProperty("App::PropertyString", "Plan", "Mould").Plan = "shell/mould.md"
    meta.addProperty("App::PropertyFloat", "EpoxyThickness", "Mould").EpoxyThickness = EPX
    meta.addProperty("App::PropertyFloat", "PartClearance", "Mould").PartClearance = PART_CLR
    meta.addProperty("App::PropertyFloat", "MoldWall", "Mould").MoldWall = MOLD_WALL
    meta.addProperty("App::PropertyFloat", "R_CAV_IN", "Mould").R_CAV_IN = R_CAV_IN
    meta.addProperty("App::PropertyFloat", "R_CAV_OUT", "Mould").R_CAV_OUT = R_CAV_OUT
    meta.addProperty("App::PropertyFloat", "Z_CAV", "Mould").Z_CAV = Z_CAV
    meta.addProperty("App::PropertyFloat", "PourAngle", "Mould").PourAngle = POUR_ANGLE
    meta.addProperty("App::PropertyFloat", "VentAngle", "Mould").VentAngle = VENT_ANGLE
    meta.addProperty("App::PropertyStringList", "Exclusions", "Mould").Exclusions = [z["name"] for z in zones]

    # report
    print("=== mould ===")
    print("R_BI %.3f  F.Cu %.3f  cell %.2f..%.2f  board arc %.2f deg  board_end %.2f"
          % (R_BI, MM["R_FO"], MM["R_CI"], R_CELL_OUT, CHAIN["a_end"], MM["board"] * MM["DPM"]))
    print("EPX %.2f  PART_CLR %.2f  MOLD_WALL %.2f" % (EPX, PART_CLR, MOLD_WALL))
    print("cavity  R %.3f..%.3f   z +-%.3f   mould R %.3f..%.3f  z +-%.3f"
          % (R_CAV_IN, R_CAV_OUT, Z_CAV, R_MOLD_IN, R_MOLD_OUT, Z_MOLD))
    print("pour angle %.1f  -> exclusion? %s   vent angle %.1f -> exclusion? %s"
          % (POUR_ANGLE, angle_in_any(POUR_ANGLE, zones), VENT_ANGLE, angle_in_any(VENT_ANGLE, zones)))
    print("exclusion zones:")
    for z in zones:
        print("  %-28s theta %7.2f..%7.2f  z %6.2f..%6.2f  r %.2f..%.2f  side=%s"
              % (z["name"], z["a0"], z["a1"], z["z0"], z["z1"], z["r_from"], z["r_to"], z["side"]))
    print("Base valid=%s solids=%d vol=%.1f mm3"
          % (inner.isValid(), len(inner.Solids), inner.Volume))
    print("Cap  valid=%s solids=%d vol=%.1f mm3"
          % (cap.isValid(), len(cap.Solids), cap.Volume))

    doc.recompute()
    doc.saveAs(FCSTD)
    print("saved", FCSTD)

    # STEP exports
    try:
        Part.export([oi, oc], STEP_ALL)
        Part.export([oi], STEP_BASE)
        Part.export([oc], STEP_CAP)
        print("saved", os.path.basename(STEP_ALL), os.path.basename(STEP_BASE), os.path.basename(STEP_CAP))
    except Exception as exc:
        print("STEP EXPORT FAILED", type(exc).__name__, exc)
    try:
        oi.Shape.exportStl(STL_BASE)
        oc.Shape.exportStl(STL_CAP)
        print("saved", os.path.basename(STL_BASE), os.path.basename(STL_CAP))
    except Exception as exc:
        print("STL EXPORT FAILED", type(exc).__name__, exc)

main()
