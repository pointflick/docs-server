"""Build the Smart Ring inner shell from the live KiCad board.

Single source of truth: `const RING` in code/ring-viewer/index.html (read here, not
copied) and code/ring-viewer/sync_pcb.py (board, parts, pads, heights). Nothing about
the board is retyped; if the layout moves, this script refuses to build.

Shape rules (2026-11-26 revision 6 — 1.02 mm wall floor):
  * the seat follows the board's formed shape: each rigid island sits on its own plane
    and each meshed gap takes a fillet of r = gap / turn (README shape rule 1);
  * component cutouts are still straight-walled rectangles, tangent to that seat cylinder
    at each pocket's own mid-angle (the parts are rigid rectangles);
  * the board channel is 8.60 mm clear (8.00 board + 0.30/side); the cell channel is
    7.60 mm clear (7.20 design envelope; 7.15 vendor max), rails 1.02/1.52 mm;
    1.02 mm minimum wall since 2026-11-26 (0.02 over PCBWay's 1.00 floor, was 0.80);
  * J2/TP2 need no window of their own: they sit inside P1/P3 already, so those
    pockets are taken up to the rail's inner face and the rim stays continuous;
  * no adhesive channel: the cell bonds directly to the 10.40 seat (0.10 bond line);
  * nothing may be thinner than MIN_WALL: any ligament between two pockets shorter
    than that is removed (the pockets merge), and thinner shell is reported.

Run inside FreeCAD:
    exec(open(r"...\\shell\\build_inner_shell.py").read())
or via the MCP bridge's execute_python_file.
"""

import math
import os
import re
import sys
import time

import FreeCAD as App
import Part

# ---------------------------------------------------------------- paths
HERE = os.path.dirname(os.path.abspath(__file__))
PROJECT = os.path.dirname(HERE)
PCB = os.path.join(PROJECT, "kicad", "tx-ir", "ring", "ring", "ring.kicad_pcb")
VIEWER = os.path.join(PROJECT, "code", "ring-viewer")
INDEX = os.path.join(VIEWER, "index.html")
DOC_NAME = "inner_shell"
FCSTD = os.path.join(HERE, "inner_shell.FCStd")
STEP = os.path.join(HERE, "inner_shell.step")
STL = os.path.join(HERE, "inner_shell.stl")

sys.path.insert(0, VIEWER)
import sync_pcb  # noqa: E402

DEG = 180.0 / math.pi


# ---------------------------------------------------------------- RING (live)
def ring_mm():
    """Read the mm block + jewel raise out of index.html. Asserts on miss."""
    src = open(INDEX, encoding="utf-8").read()
    block = src[src.index("const RING = {"):src.index("  /* drawing (px) */")]

    def get(key):
        m = re.search(r"\b%s:\s*(-?[\d.]+)" % re.escape(key), block)
        if not m:
            raise RuntimeError("RING key %r not found" % key)
        return float(m.group(1))

    mm = {k: get(k) for k in
          ("cellInner", "tailH", "l1", "flex", "board", "cellStartX")}
    mm["cellLength"] = float(re.search(r"\blength:\s*([\d.]+)", block).group(1))
    mm["cellWidth"] = float(re.search(r"\bwidth:\s*([\d.]+)", block).group(1))
    mm["R_CI"] = mm["cellInner"]
    mm["R_BI"] = mm["cellInner"] + mm["tailH"]
    mm["R_FO"] = mm["R_BI"] + mm["flex"]
    mm["R_N"] = mm["R_BI"] + mm["flex"] / 2.0
    mm["bore"] = mm["R_BI"] - mm["l1"]
    mm["DPM"] = DEG / mm["R_N"]
    return mm


MM = ring_mm()

# ---------------------------------------------------------------- board data
# sync_pcb deliberately keeps only large packages; relax the filter so the B.Cu
# passives come through too (P2/P3/P6/P7 would silently vanish otherwise).
sync_pcb.REF_RE = re.compile(r"^(?!BAT1$|J1$|J2$|TP1$|TP2$|TH1$).+")
BOARD = sync_pcb.parse(PCB)

if abs(BOARD["board"] - MM["board"]) > 0.01:
    raise RuntimeError("board length drift: sync_pcb %.3f vs RING %.3f"
                       % (BOARD["board"], MM["board"]))

PROBE_REFS = {"J1", "J2", "TP2"}          # pads / holes, not parts
BCU = [p for p in BOARD["parts"] if p["face"] == "B" and p["ref"] not in PROBE_REFS]

# pocket groups; every B.Cu part must land in exactly one
# 2026-11-22: re-grouped for the current B.Cu set (the old groups named C19/R10/C15/C7,
# which are gone or moved).  Grouping is by x-cluster; the <MIN_WALL ligament rule
# below merges neighbours that end up closer than a printable wall.
GROUPS = [
    ("P1", ["U7"]),
    ("P2", ["R2", "C3", "R14", "R15"]),          # x ~8.9: the MCU island's west edge
    ("P3", ["R9", "Y1", "R8"]),                  # the crystal / I2C cluster
    ("P4", ["C9", "U5"]),                        # IMU + its bulk cap
    ("P5", ["C10"]),
    # charger island: one plain rectangle over every component there (2026-11-22).
    # Per-part pockets there only ever merged into one ragged opening anyway.
    ("P6", ["C1", "C2", "C4", "R11", "R4", "R1"]),
]
grouped = {r for _, refs in GROUPS for r in refs}
missing = {p["ref"] for p in BCU} - grouped
if missing:
    raise RuntimeError("B.Cu parts with no pocket: %s" % sorted(missing))
BYREF = {p["ref"]: p for p in BCU}

# ---------------------------------------------------------------- parameters
# 2026-11-13: the seat is a true cylinder (one-time static form), not a chain of
# flat island chords.  Pockets are still flat rectangles tangent to that cylinder,
# because the components are rigid rectangles; the board itself is not forced flat.
MIN_WALL = 1.02        # nothing thinner, anywhere (PCBWay's floor is 1.00; 0.02 over so
                       # an exact-1.000 face can never read as 0.999 on their tool)
# 2026-11-27: RAIL_T (the 1.07 radial depth clamp) is gone.  It only ever sized the
# 0.20 lap, and that lap is what left the 0.377 web at the rim/sleeve joint - see
# rail_in().  The rim's radial depth is now the whole seat-to-rim span, >= 1.86.
WINDOW_BITE = 0.01     # the IR window's floor sits this far inside the seat, so the cut
                       # face is not coincident with the seat face; the bore takes the same
                       # bite, keeping the sleeve under the window at exactly MIN_WALL
# Print axis is the ring axis (vertical).  That splits the tolerances: the channel
# widths, rail thicknesses and pocket ceilings are Z (layer) features, good to about
# +-0.1; everything radial and angular (seat, bore, pocket width) is XY, +-0.2 on SLA.
# So the fits get 0.30/side even though the channels are Z: a 0.10/side channel on a
# +-0.2 process is a ream job, not a fit.
CLR_PASSIVE = 0.30     # per side
CLR_IC = 0.30          # per side
Z_BOARD = 8.0          # card width (y 0..8)
Z_RIB = Z_BOARD / 2.0  # z = y - 4, used only to map part y onto the ring
BOARD_CH = 8.6         # clear board channel: 8.00 board + 0.30 per side
Z_CH_BOARD = BOARD_CH / 2.0
CELL_W = MM["cellWidth"]               # 7.2 design envelope (vendor 7.00 / 7.15 max)
CELL_CH = CELL_W + 0.4                 # 7.60 clear: 0.20/side over the envelope
HALF_BATT = CELL_W / 2.0               # the cell body itself (reference shape)
HALF_CH = CELL_CH / 2.0                # rail inner face, 3.80
# Rails flush on the outside, each at least MIN_WALL thick in z:
#   board: 4.30 (8.60 channel) + 1.02 = 5.32
#   cell : 3.80 (7.60 channel) + 1.52 = 5.32
Z_OUT = Z_CH_BOARD + MIN_WALL
# The sleeve face is set by the wall over the deepest pocket, not by the rail fuse.
# The tallest B.Cu part (C3, |z| 3.43) forces a 3.60 pocket top, so a 1.02 mm ceiling
# puts the face at 4.62; that also leaves 0.32 of land over the rail's inner face for
# the fuse (it was 0.30 when the floor was 1.00).
Z_EXT = 4.62
CELL_CLR = 0.10        # cell seat to cell inner face: a real, controlled bond line
CELL_FACE = MM["cellInner"] - CELL_CLR     # 10.400; the 10.50 cell sits 0.10 out
CELL_T_MAX = 1.55      # datasheet max, not the 1.50 nominal
RIM_GAP = 0.05         # rim beyond a 1.55 cell; the design's case cavity is R12.10
CELL_TOP = MM["cellInner"] + CELL_T_MAX + RIM_GAP  # 12.200
# Ceiling/floor of any through pocket is clamped to this: one MIN_WALL from the
# sleeve's face.  Without it, a pocket that ends 0.08 short of the face (P1/P2/P3)
# leaves a 0.08 mm film over the opening, and P6/P7 leave 0.67-0.78 plates.
Z_POCKET_MAX = Z_EXT - MIN_WALL        # 3.60
TAPER = 12.0           # deg over which the battery channel narrows 8.2 -> 7.2 mm
# Relief under the cell: deep at the BAT1 pads (tail + solder), flush under the tongue
# so the tongue's F.Cu plate touches the cell. Ramped between them, never stepped.
TAIL_FLOOR = 10.10                          # 0.30 below the cell face, 1.28 floor
TONGUE_FLOOR = MM["cellInner"] - MM["flex"]  # 10.228: tongue B.Cu on the floor
TH1_ARC = 27.3         # TH1 sits 5 mm along the 6 mm tongue
TH1_R = 1.4 / 2
BOARD_END = MM["board"] * MM["DPM"]
CELL_A1 = MM["cellStartX"] * MM["DPM"] + \
          MM["cellLength"] / (MM["R_CI"] + 1.5) * DEG
if CELL_A1 > 360.0:
    raise RuntimeError("cell overruns the seam: %.2f deg; check cellStartX/length"
                       % CELL_A1)

# the PCB tongue (TH1, 6 x 2 mm, x 39..45) folds onto the cell's inner face and must
# touch it; it runs under the cell, so the sleeve needs a shallow relief there
TONGUE_ARC = 33.0      # 6 mm of tongue at R cellInner, as an arc
TONGUE_HALF_Z = 1.0    # 2 mm wide

# ---------------------------------------------------------------- flat-island seat
# The seat follows the board's *formed* shape (2026-11-22): each stiff island rests
# flat and each meshed bend takes the turn.  The turn at a gap is the viewer's rule
# (the mid-angle difference of the two islands), so the board's two ends land on the
# same 207.86 deg the viewer draws.  The fillet radius follows from the gap length,
# r = gap / turn, which keeps the developed length exactly the board length.
R_N = MM["R_BI"] + MM["flex"] / 2.0
ISLAND_X = [(i["x0"], i["x1"]) for i in BOARD["islands"]]
GAP_X = [(g["x0"], g["x1"]) for g in BOARD["gaps"]]


def _chain(islands, gaps, r_face, r_n):
    """Board arc as flats + bend fillets, in the viewer's clockwise convention."""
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
    flats = []
    for k in range(len(L)):
        mx, my = x + dx * L[k] / 2.0, y + dy * L[k] / 2.0
        flats.append((islands[k][0], islands[k][1], abs(mx * dy - my * dx), mx, my))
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
    dx, dy = rot(dx, dy, end_b)

    pts = [(px, -py) for px, py in pts]          # mirror: P3 measures th clockwise
    tab, xtab, run = [], [], 0.0
    for i, (px, py) in enumerate(pts):
        th = (-math.degrees(math.atan2(py, px))) % 360.0
        tab.append((th, math.hypot(px, py)))
        if i:
            qx, qy = pts[i - 1]
            run += math.hypot(px - qx, py - qy)
        xtab.append((run, th))
    flats = [(x0, x1, d, math.degrees(math.atan2(my, mx)) % 360.0)
             for x0, x1, d, mx, my in flats]
    return dict(turns=[math.degrees(t) for t in turns],
                radii=[G[k] / turns[k] for k in range(len(G))],
                tab=sorted(tab), xtab=xtab, flats=flats,
                a_end=math.degrees(sum(turns) + end_a + end_b),
                r_min=min(r for _, r in tab), r_max=max(r for _, r in tab))


CHAIN = _chain(ISLAND_X, GAP_X, MM["R_BI"], R_N)


def _interp(table, key):
    """Linear interpolation in a sorted (key, value) table."""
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


def r_chain(th):
    return _interp(CHAIN["tab"], th)


# the flat each pocket group sits on (max over its islands: the cut must reach)
GROUP_D = {}
for _name, _refs in GROUPS:
    _ds = []
    for _ref in _refs:
        _px = BYREF[_ref]["x"]
        for _x0, _x1, _d, _mid in CHAIN["flats"]:
            if _x0 - 1e-6 <= _px <= _x1 + 1e-6:
                _ds.append(_d)
                break
    GROUP_D[_name] = max(_ds) if _ds else MM["R_BI"]
print("flat-island seat: turns %s deg, fillet R %s, board arc %.2f deg"
      % ([round(t, 1) for t in CHAIN["turns"]],
         [round(r, 2) for r in CHAIN["radii"]], CHAIN["a_end"]))

BORE = MM["bore"]      # recomputed in build() once the blind reliefs are known


# ---------------------------------------------------------------- helpers
def P3(r, th, z=0.0):
    """Point at radius r, viewer angle th (deg, clockwise from east)."""
    a = math.radians(-th)
    return App.Vector(r * math.cos(a), r * math.sin(a), z)


def sector(r0, r1, a0, a1, z0, z1):
    """Constant-radius annular sector (reference shapes only)."""
    pts = [App.Vector(r0, 0, z0), App.Vector(r1, 0, z0),
           App.Vector(r1, 0, z1), App.Vector(r0, 0, z1)]
    face = Part.Face(Part.makePolygon(pts, True))
    s = face.revolve(App.Vector(0, 0, 0), App.Vector(0, 0, 1), a1 - a0)
    return s.rotate(App.Vector(0, 0, 0), App.Vector(0, 0, 1), -a1)


def band(a0, a1, z0, z1, r_in, r_out, step=1.0):
    """Solid between two radius functions over an angular range, extruded in z."""
    n = max(2, int(abs(a1 - a0) / step) + 1)
    th = [a0 + (a1 - a0) * i / (n - 1) for i in range(n)]
    pts = ([P3(r_in(t), t) for t in th] +
           [P3(r_out(t), t) for t in reversed(th)])
    return (Part.Face(Part.makePolygon(pts, True))
            .extrude(App.Vector(0, 0, z1 - z0))
            .translate(App.Vector(0, 0, z0)))


def flat_frame(a0, a1, d=None):
    """Mid angle and tangent-plane offset of a pocket.

    The seat is the flat-island chain: an island rests on its own plane at distance
    d from the axis, and the pocket is cut in that plane.  `d` comes from GROUP_D.
    """
    return (a0 + a1) / 2.0, (MM["R_BI"] if d is None else d)


def flat_box(a0, a1, z0, z1, r_from=None, r_to=None, rim=False, d=None):
    """Cut square to the local tangent plane — a rectangle in the board's own frame.

    s = R_BI*tan(theta - theta_mid) maps board x onto the tangent plane, so the cut
    is a true box in that frame; r_from/r_to are perpendicular distances from the
    ring axis (r = R_BI is the board's B.Cu face).
    """
    mid, d = flat_frame(a0, a1)
    # s is measured along increasing viewer angle; the box's local +y runs the other
    # way round the ring, hence the negation.
    sa = d * math.tan(math.radians(a0 - mid))
    sb = d * math.tan(math.radians(a1 - mid))
    y0, y1 = -max(sa, sb), -min(sa, sb)
    if r_from is None:                     # through the wall into the bore
        r_from = math.sqrt(max(BORE * BORE - max(y0 * y0, y1 * y1), 1.0)) - 0.5
    if r_to is None:                       # out past the face (and the rail if it reaches)
        r_to = (CELL_TOP if rim else d) + 0.4
    b = Part.makeBox(r_to - r_from, y1 - y0, z1 - z0)
    b.translate(App.Vector(r_from, y0, z0))
    b.rotate(App.Vector(0, 0, 0), App.Vector(0, 0, 1), -mid)

    # the cut has to land where the part is: check the box's own frame, cheaply
    u = App.Vector(math.cos(math.radians(-mid)), math.sin(math.radians(-mid)), 0)
    t = App.Vector(-u.y, u.x, 0)                 # box +y (decreasing viewer angle)
    zc = (z0 + z1) / 2.0
    xm = (r_from + r_to) / 2.0

    def hit(y):
        q = u.multiply(xm).add(t.multiply(y))
        q.z = zc
        return b.isInside(q, 1e-6, True)

    if not (hit((y0 + y1) / 2.0) and not hit(y0 - 0.05) and not hit(y1 + 0.05)):
        raise RuntimeError("flat_box %.2f..%.2f deg is not where it was asked for"
                           % (a0, a1))
    return b


def th_of(x):
    """Board x -> seat angle.  The islands are flat now, so x/angle is no longer
    linear; walk the chain's developed-length table instead."""
    return _interp(CHAIN["xtab"], min(max(x, 0.0), CHAIN["xtab"][-1][0]))


def spans(parts, clr):
    """θ/z span of a group of parts, viewer degrees / mm."""
    t0 = min(th_of(p["x"] - p["Lx"] / 2) for p in parts)
    t1 = max(th_of(p["x"] + p["Lx"] / 2) for p in parts)
    dt = math.degrees(clr / MM["R_BI"])          # clearance as an arc angle
    z0 = min(p["y"] - p["Wy"] / 2 for p in parts) - clr - Z_RIB
    z1 = max(p["y"] + p["Wy"] / 2 for p in parts) + clr - Z_RIB
    return t0 - dt, t1 + dt, z0, z1


def footprint_pads(ref):
    """Absolute pad centres/sizes of one footprint, from the same parser."""
    text = open(PCB, encoding="utf-8", newline="").read()
    for m in sync_pcb.RE_FP.finditer(text):
        st = text.index("(footprint", m.start())
        blk = text[st:sync_pcb._paren_end(text, st) + 1]
        if not re.search(r'\(property "Reference" "%s"' % re.escape(ref), blk):
            continue
        at = sync_pcb.RE_AT.search(blk)
        X, Y = float(at.group(1)), float(at.group(2))
        rot = float(at.group(3) or 0)
        a = math.radians(rot)
        out = []
        for p in sync_pcb.RE_PAD.finditer(blk):
            px, py = float(p.group(1)), float(p.group(2))
            out.append((X + px * math.cos(a) + py * math.sin(a),
                        Y - px * math.sin(a) + py * math.cos(a),
                        float(p.group(4)), float(p.group(5))))
        return out
    raise RuntimeError("footprint %s not found" % ref)


# ---------------------------------------------------------------- outer profile
def smoothstep(u):
    u = min(1.0, max(0.0, u))
    return u * u * (3 - 2 * u)


# handover tapers (deg): board cylinder -> cell seat, so no radial step
TAPER_E0 = 202.0
TAPER_E1 = MM["cellStartX"] * MM["DPM"]            # cell's leading edge, 205.1
TAPER_W0 = TAPER_E1 + MM["cellLength"] / (MM["R_CI"] + 1.5) * DEG
TAPER_W1 = th_of(0.45)                             # board's west free end, 2.4
E_START_R = None                                   # set below: the chain at TAPER_E0


def r_outer(th):
    """Outer seat: the board's flat-island chain, then the cell seat.

    Islands rest flat, the meshed bends take their turn (r = gap/turn); the two
    handovers taper from the chain's end radius down to the cell seat.
    """
    if th >= TAPER_W0 or th <= TAPER_W1:              # west handover (wraps 0)
        span = (TAPER_W1 - TAPER_W0) % 360.0
        u = smoothstep(((th - TAPER_W0) % 360.0) / span)
        return CELL_FACE + (E_START_R - CELL_FACE) * u
    if TAPER_E1 <= th <= TAPER_W0:                    # cell seat
        return CELL_FACE
    if TAPER_E0 <= th < TAPER_E1:                     # east handover
        u = smoothstep((th - TAPER_E0) / (TAPER_E1 - TAPER_E0))
        return E_START_R + (CELL_FACE - E_START_R) * u
    return r_chain(th)                                # flat-island board seat


E_START_R = r_chain(TAPER_E0)                         # the chain where the taper starts


def rail_in(th):
    """Inner face of the rail: the bore itself.

    2026-11-27 - this was `min(r_outer(th) - 0.20, CELL_TOP - RAIL_T)`, i.e. the rim
    lapped only 0.20 over the sleeve's outer face.  That left a real thin web, and
    PCBWay's thickness map read 0.37 along the whole joint:

      notch 1: (r_outer, channel face)      the board channel's outer corner
      notch 2: (r_outer - 0.20, Z_EXT)      the lap corner under the sleeve's face
      web    : sqrt(0.20^2 + 0.32^2) = 0.377   (board rails)
               sqrt(0.20^2 + 0.82^2) = 0.844   (cell rails)

    The web is the material between the two notches: a solid corner, but only 0.377
    across, so every ray/facing-surface probe that starts in it measures 0.377.
    Any lap short of 0.97 keeps the diagonal under 1.02, and 0.97 would leave a
    0.06 mm ledge at the bore mouth where the seat is flattest (r_outer = R_BI, so
    r_outer - BORE is only 1.03).  So the rim's inner face is carried all the way to
    the bore: notch 2 disappears into the bore's cylinder, the joint becomes a plain
    90 deg block, and the only notch left is the channel's, 1.67 mm from the bore.

    The sleeve's face at |z| = Z_EXT is then covered by the rim (the part's ends are
    closed annuli, BORE..CELL_TOP), which is the price: +131 mm3 of resin and no
    visible step inside the bore.  Nothing else changes - the cell is at |z| <= 3.60
    and the board channel at |z| <= 4.30, both inside Z_EXT.

    The face is BORE - 0.05, not BORE: the rim then has a real 0.05 volume overlap
    with the bore instead of a coincident face (a face-contact fuse leaves a seam and
    two non-manifold edges), and the bore is re-cut through the whole height after
    the fuse, so the inner surface is one clean cylinder."""
    return BORE - 0.05


def build_sleeve():
    """Disc from the profile, then a true cylindrical bore — never a faceted one.

    The sleeve is extruded to +-Z_EXT (Z_CH + 0.10), not +-Z_RIB (4.00): the extra
    0.10 is a land below the board's B.Cu at the edge, which overlaps the rail's
    inner face by 0.10 (a face-contact fuse leaves separate solids in OCCT) without
    entering the clear board channel.  The 0.10 land is also why no through pocket
    may end closer than MIN_WALL to the sleeve's face: see Z_POCKET_MAX.
    """
    n = 360
    th = [360.0 * i / n for i in range(n)]
    disc = (Part.Face(Part.makePolygon([P3(r_outer(t), t) for t in th], True))
            .extrude(App.Vector(0, 0, 2 * Z_EXT))
            .translate(App.Vector(0, 0, -Z_EXT)))
    bore = Part.makeCylinder(BORE, 2 * Z_EXT + 2,
                             App.Vector(0, 0, -Z_EXT - 1))
    return disc.cut(bore)


# ---------------------------------------------------------------- build
def build():
    global BORE

    # ---- pocket specs: [name, refs, a0, a1, z0, z1]
    specs = []
    for name, refs in GROUPS:
        parts = [BYREF[r] for r in refs]
        clr = CLR_IC if name in ("P1", "P3") else CLR_PASSIVE
        specs.append([name, refs] + list(spans(parts, clr)))

    # (P8 is not a spec: it is cut as a ramped band after the pockets, see below)

    # J2 (x 12.5) and TP2 (x 21.47) both sit at y 7.17, i.e. 0.93 mm inside the +z
    # board edge, and both are already inside their pocket's angular span (P1 for
    # J2, P3 for TP2).  So they need no window of their own: the host pocket covers
    # them.  Both pads face the bore (B.Cu), so a probe reaches them through it.
    #
    # Every through pocket is then clamped so that at least MIN_WALL of sleeve is
    # left between the pocket and the sleeve's face (Z_EXT).  This is what kills the
    # 0.08 mm film the old "flush with the rail" override left over P1/P2/P3 (a
    # 1.12 mm cantilever one layer thick), and the 0.67-0.78 mm plates P6/P7 and P3
    # would otherwise leave.  A legal 1.00 ceiling is also a printable bridge.
    byname = {s[0]: s for s in specs}
    for probe, host in (("J2", "P1"), ("TP2", "P3")):
        host = byname[host]
        host[5] = Z_POCKET_MAX            # 3.60: covers the pads, 1.00 ceiling
    for s in specs:
        s[4] = max(s[4], -Z_POCKET_MAX)
        s[5] = min(s[5], Z_POCKET_MAX)
        for ref in s[1]:
            p = BYREF[ref]
            pz0 = p["y"] - p["Wy"] / 2.0 - Z_RIB
            pz1 = p["y"] + p["Wy"] / 2.0 - Z_RIB
            if pz0 < s[4] + 0.15 - 1e-9 or pz1 > s[5] - 0.15 + 1e-9:
                raise RuntimeError("%s does not clear %s in z (%.2f..%.2f vs %.2f..%.2f)"
                                   % (ref, s[0], pz0, pz1, s[4], s[5]))
        print("  %-3s th %6.1f..%6.1f  z %6.2f..%5.2f  ceiling %.2f"
              % (s[0], s[2], s[3], s[4], s[5],
                 min(Z_EXT - s[5], Z_EXT + s[4])))

    blind = {}
    floors = {}

    # ---- bore: thick enough that even the relieved floor keeps MIN_WALL
    rmin = min(r_outer(t) for t in (i * 0.5 for i in range(720)))
    rmin = min(rmin, TAIL_FLOOR)
    # the window's floor is r_outer - WINDOW_BITE, so the bore gives up the same bite
    # and the sleeve under the window is still exactly MIN_WALL
    BORE = rmin - MIN_WALL - WINDOW_BITE
    print("bore R%.3f (RING bore %.3f, dropped %.3f; thinnest floor R%.2f)" %
          (BORE, MM["bore"], MM["bore"] - BORE, rmin))

    body = build_sleeve()
    print("sleeve %.1f mm3, %d solids" % (body.Volume, len(body.Solids)))

    # Guard rails: flush outside (|z| = Z_OUT = 5.32); only the channel face moves.
    # `inner` is the CLEAR half-width (no hidden 0.05 subtraction):
    #   board 4.30 -> 8.60 clear, rail 1.00
    #   cell  3.80 -> 7.60 clear, rail 1.50
    # MUST be fused BEFORE the cuts, or they refill every notch in the rail band.
    def rail(a0, a1, inner):
        out = []
        for side in (1, -1):
            lo, hi = (inner, Z_OUT) if side > 0 else (-Z_OUT, -inner)
            out.append(band(a0, a1, lo, hi,
                            rail_in,
                            lambda t: CELL_TOP))
        return out

    # The two handovers are quantised into 16 and 8 bands: 0.0625 mm per step, i.e.
    # below the layer height, so the channel reads as a taper instead of a staircase.
    N_E, N_W = 16, 8
    walls = rail(0.0, BOARD_END, Z_CH_BOARD) + \
        rail(BOARD_END + TAPER, 358.0, HALF_CH)
    for i in range(N_E):                     # taper 8.6 -> 7.6 mm channel
        inner = Z_CH_BOARD + (HALF_CH - Z_CH_BOARD) * (i + 1.0) / N_E
        walls += rail(BOARD_END + i * TAPER / N_E,
                      BOARD_END + (i + 1) * TAPER / N_E, inner)
    for i in range(N_W):                     # and back out to 8.6 mm at the seam
        inner = HALF_CH + (Z_CH_BOARD - HALF_CH) * (i + 1.0) / N_W
        walls += rail(358.0 + i * 2.0 / N_W, 358.0 + (i + 1) * 2.0 / N_W, inner)

    # Retention clip at the ANT1 end: a short flange over each edge of the board.
    # The west tip slides under it and the rest is laid round like a track. Clears
    # ANT1 (its body stops at |z| 3.55) and the bare 0.45 mm at the board's west end.
    # F.Cu at the edge is R10.880; the clip's inner face is R+0.62 = 11.24, so the
    # radial clearance is 0.35 (was 0.20, i.e. inside SLA's +-0.2 -> could short).
    # It also laps 0.30 over the board edge (3.70 to 4.00) instead of 0.20.
    for s in (1, -1):
        lo, hi = sorted((s * 3.70, s * Z_OUT))
        walls.append(band(5.0, 13.0, lo, hi,
                          lambda t: r_outer(t) + 0.62,
                          lambda t: CELL_TOP))
    w = walls[0]
    for x in walls[1:]:
        w = w.fuse(x)
    body = body.fuse(w)
    print("rails fused: %.1f mm3, %d solids" % (body.Volume, len(body.Solids)))

    # Re-cut the bore through the whole height.  The rim's inner face is BORE - 0.05
    # (see rail_in), so this removes that 0.05 lip and leaves one clean cylinder from
    # -Z_OUT to +Z_OUT instead of a coincident-face seam at |z| = Z_EXT.
    body = body.cut(Part.makeCylinder(BORE, 2 * Z_OUT + 2,
                                      App.Vector(0, 0, -Z_OUT - 1)))
    print("bore re-cut through %.2f: %.1f mm3, %d solids" %
          (2 * Z_OUT, body.Volume, len(body.Solids)))

    # ---- rule: any ligament thinner than MIN_WALL is removed (pockets merge)
    def rule_span(s):
        return s[2], s[3], max(s[4], -Z_RIB), min(s[5], Z_RIB)

    def align(A, B, i0, i1):
        """Give a merged pair the same edge where one extent contains the other,
        otherwise a hairline sliver survives beside the wider pocket."""
        if A[i0] >= B[i0] - 1e-9 and A[i1] <= B[i1] + 1e-9:
            A[i0], A[i1] = B[i0], B[i1]
        elif B[i0] >= A[i0] - 1e-9 and B[i1] <= A[i1] + 1e-9:
            B[i0], B[i1] = A[i0], A[i1]

    pairs = []
    for i, A in enumerate(specs):
        a0, a1, az0, az1 = rule_span(A)
        for B in specs[i + 1:]:
            b0, b1, bz0, bz1 = rule_span(B)
            if min(az1, bz1) - max(az0, bz0) > 0:            # side by side in θ
                gmm = (max(a0, b0) - min(a1, b1)) * math.pi / 180.0 * MM["R_BI"]
                if 0 < gmm < MIN_WALL:
                    pairs.append(("th", A, B, gmm))
            if min(a1, b1) - max(a0, b0) > 0:                # stacked in z
                gap = max(az0, bz0) - min(az1, bz1)
                if 0 < gap < MIN_WALL:
                    pairs.append(("z", A, B, gap))

    for kind, A, B, _g in pairs:
        align(A, B, 2, 3) if kind == "z" else align(A, B, 4, 5)

    bridges = []
    for kind, A, B, g in pairs:
        a0, a1, az0, az1 = rule_span(A)
        b0, b1, bz0, bz1 = rule_span(B)
        # union of the two pockets, always ordered (a merged pair can arrive with
        # either pocket first, and align() may have copied an extent across)
        t0, t1 = min(a0, b0, a1, b1), max(a0, b0, a1, b1)
        zlo, zhi = min(az0, bz0, az1, bz1), max(az0, bz0, az1, bz1)
        if kind == "th":                       # θ gap; full z of both
            bridges.append((min(a1, b0), max(a1, b0), zlo, zhi,
                            A[0] + "/" + B[0], g))
        else:                                  # z gap; full θ of both
            bridges.append((t0, t1, min(az1, bz0), max(az1, bz0),
                            A[0] + "/" + B[0], g))

    # ---- cut
    # No pocket is cut with rim=True: that flag extends the box radially out to
    # CELL_TOP and would take the rail with it.  Every pocket stops at the rail's
    # inner face (or at d + 0.4), so the rim stays continuous round the ring.
    for name, refs, a0, a1, z0, z1 in specs:
        if name in blind:
            # a relief floor must follow the curve: a box's flat floor sits *inside*
            # the wall at the ends of a wide span, so the ends never get cut
            seats = [r_outer(a0 + (a1 - a0) * i / 8.0) for i in range(9)]
            floor = floors.get(name, min(seats) - blind[name])
            body = body.cut(sector(floor, max(seats) + 1.0, a0, a1, z0, z1))
        else:
            body = body.cut(flat_box(a0, a1, z0, z1, d=GROUP_D.get(name)))
        print("  %-4s th %6.1f..%6.1f  z %6.2f..%5.2f  %-7s on its island flat" %
              (name, a0, a1, z0, z1, "blind" if name in blind else "through"))

    for a0, a1, z0, z1, tag, gap in bridges:
        na, nb = (tag.split("/") + [""])[:2]
        if na in blind and nb in blind:          # both shallow: relief too
            seats = [r_outer(a0 + (a1 - a0) * i / 8.0) for i in range(9)]
            body = body.cut(sector(min(seats) - min(blind[na], blind[nb]),
                                   max(seats) + 1.0, a0, a1, z0, z1))
        else:
            body = body.cut(flat_box(a0, a1, z0, z1,
                                     d=max(GROUP_D.get(na, MM["R_BI"]),
                                           GROUP_D.get(nb, MM["R_BI"]))))
        print("  bridge %-10s th %6.1f..%6.1f  z %6.2f..%5.2f" % (tag, a0, a1, z0, z1))

    # J1: two round holes, radial axis (dock pogo).  The depth must follow the local
    # seat, not a fixed 3.0 mm: on the OR island the flat is at R11.109, so a 3 mm
    # hole from R8.03 stopped 0.08 mm short and left a skin over each pad.
    thj = th_of(29.327)
    seat_j = r_outer(thj)
    for z in (-2.2, 2.2):
        hole = Part.makeCylinder(2.45 / 2, (seat_j + 0.6) - (BORE - 1.0),
                                 App.Vector(BORE - 1.0, 0, z), App.Vector(1, 0, 0))
        body = body.cut(hole.rotate(App.Vector(0, 0, 0), App.Vector(0, 0, 1), -thj))
    print("J1   th %.1f  x2 holes, through to the seat R%.2f" % (thj, seat_j))
    # TH1 sits on the tongue's B.Cu face, which now lies on the relief floor: a hole
    # so the 0.30 mm part is not squashed between tongue and shell
    h = Part.makeCylinder(TH1_R, 3.0, App.Vector(BORE - 1.0, 0, 0.0), App.Vector(1, 0, 0))
    body = body.cut(h.rotate(App.Vector(0, 0, 0), App.Vector(0, 0, 1),
                             -(BOARD_END + TH1_ARC)))

    # Relief under the cell: 0.30 at the BAT1 pads, flush for the tongue, ramped in
    # between so there is no step (a step reads as a bump in the bore view). Starts at
    # P7's east edge so no sub-1.0 ligament is left between them.
    def relief_floor(t):
        lo, hi = BOARD_END - 2.7, BOARD_END
        if t <= lo:
            return TAIL_FLOOR
        if t >= hi:
            return TONGUE_FLOOR
        return TAIL_FLOOR + (TONGUE_FLOOR - TAIL_FLOOR) * (t - lo) / (hi - lo)

    p6 = [s for s in specs if s[0] == "P6"][0]        # the charger pocket is one rect now
    relief_a0 = min(th_of(36.49 - 0.3), p6[3])       # 0.3 mm, not 0.3 deg
    body = body.cut(band(relief_a0, BOARD_END + TONGUE_ARC, -2.55, 2.55,
                         relief_floor, lambda t: r_outer(t) + 1.0, step=0.5))
    print("  P8   relief th %6.1f..%6.1f  floor %.2f -> %.2f (ramped)" %
          (relief_a0, BOARD_END + TONGUE_ARC, TAIL_FLOOR, TONGUE_FLOOR))

    # No adhesive channel: the cell is bonded straight to the 10.40 seat.  A 0.10 mm
    # groove was below every print process's resolution anyway (0.4 mm line width,
    # or 2 x 0.05 layers), so it bought nothing and only thinned the seat wall.

    # IR window: the ONLY -z rim hole.  D1 (SFH4646 sidelooker) emits out its -y
    # face, so the -z rail is opened over the LED body's own x span and from its
    # emitting face outward.  No 0.2 mm pad-only margin and no 0.45 mm shelf.
    #
    # 2026-11-25: the floor follows the SEAT, not a plane.  A plane-offset floor
    # (the old r_lo = BORE + MIN_WALL) cannot open a window over a flat island: the
    # rail starts at rail_in, a *radial* offset, so on a flat the plane sits
    # 0.22 inside the rail's inner face and the cut left a 0.14-0.22 mm tongue of
    # rail hanging in the light path.  (PCBWay's 0.22/0.23 flags were section cut
    # edges at the rail ends, not this tongue - see README, PCBWay thickness map.)
    # Cutting from r_outer(t) removes the rail to its full depth; WINDOW_BITE sinks the floor just
    # inside the seat so the cut face is not coincident with the seat face, and the
    # bore carries the same bite, which leaves exactly MIN_WALL under the window.
    d71 = [p for p in BOARD["parts"] if p["ref"] == "D1"][0]
    # The mouth's width is a straight length on the island's flat: a = mid +/- atan(half/d).
    _fl = [f for f in CHAIN["flats"] if f[0] - 1e-6 <= d71["x"] <= f[1] + 1e-6][0]
    mid_isl, d_isl = _fl[3], _fl[2]
    half = d71["Lx"] / 2.0 + 0.20
    wa0 = mid_isl - math.degrees(math.atan2(half, d_isl))
    wa1 = mid_isl + math.degrees(math.atan2(half, d_isl))
    z_face = d71["y"] - d71["Wy"] / 2.0 - Z_RIB      # emitting face, ~ -3.31
    # Two floors.  Outside the sleeve's face (|z| > Z_EXT) only the rail exists, and the
    # rail begins at r_outer - 0.2, so the cut has to start there or it leaves a 0.2 mm
    # fin of rail down the whole band (that fin is what the old window left).  Inside the
    # sleeve the floor follows the seat instead, which keeps MIN_WALL to the bore.
    # One cutter, not two sequential cuts.  Two volumes that only touch at |z| = Z_EXT
    # leave a coincident internal face there; the probe reads the 0.70 of rail below it
    # as a wall.  Overlapping them by 0.005 (into the air below the sleeve face, where
    # there is no sleeve to undercut) makes the fuse one solid, and a single cut has no
    # seam to leave behind.
    win_rail = band(wa0, wa1, -Z_OUT - 0.1, -Z_EXT,
                    rail_in,
                    lambda t: CELL_TOP + 0.1, step=0.5)
    win_seat = band(wa0, wa1, -Z_EXT - 0.005, z_face,
                    lambda t: r_outer(t) - WINDOW_BITE,
                    lambda t: CELL_TOP + 0.1, step=0.5)
    win = win_rail.fuse(win_seat)
    print("  window cutter: %d solid(s), %.3f mm3" % (len(win.Solids), win.Volume))
    if len(win.Solids) != 1:
        raise RuntimeError("window cutter fused to %d solids" % len(win.Solids))
    body = body.cut(win)
    print("  IR   window th %6.1f..%6.1f  z %.2f..%.2f  floor seat-%.2f "
          "(inside |z| %.2f), rail face (outside)" %
          (wa0, wa1, -Z_OUT - 0.1, z_face, WINDOW_BITE, Z_EXT))

    # The +z rim must be continuous all the way round now (no J2/TP2 notch); the -z
    # rim has only the IR window.  Probe a ring just inside the outer face on each side.
    gaps = {}
    for side in (1, -1):
        z = side * (Z_OUT - 0.3)
        slab = body.common(Part.makeBox(2.2 * CELL_TOP, 2.2 * CELL_TOP, 0.2,
                                        App.Vector(-1.1 * CELL_TOP, -1.1 * CELL_TOP,
                                                   z - 0.1)))
        gaps[side] = [t for t in range(360)
                      if not slab.isInside(P3(CELL_TOP - 0.15, float(t), z), 1e-6, True)]

    stray = ([t for t in gaps[-1] if not (wa0 - 2.0 <= t <= wa1 + 2.0)] + gaps[1])
    print("  rim: +z %s | -z %s" % (
        "continuous" if not gaps[1] else "BROKEN at " + ",".join(map(str, gaps[1])),
        "window only" if not [t for t in gaps[-1] if not (wa0 - 2.0 <= t <= wa1 + 2.0)]
        else "BROKEN at " + ",".join(map(str, gaps[-1]))))
    if stray:
        raise RuntimeError("rim broken: %s" % sorted(set(stray)))

    print("  J1   th %6.1f  x2 holes" % th_of(29.327))

    body = Part.makeCompound([s for s in body.Solids if s.Volume > 0.01]) \
        if len(body.Solids) > 1 else body
    print("final: %.1f mm3, %d solids, valid=%s" %
          (body.Volume, len(body.Solids), body.isValid()))
    return body, specs, bridges


BODY, SPECS, BRIDGES = build()

# ---------------------------------------------------------------- document
if DOC_NAME in App.listDocuments():
    App.closeDocument(DOC_NAME)
doc = App.newDocument(DOC_NAME)
obj = doc.addObject("Part::Feature", "InnerShell")
obj.Shape = BODY
obj.Label = "Inner shell (B.Cu side)"

for shape, name, label in (
        (sector(MM["R_BI"], MM["R_FO"], 0.0, BOARD_END,
                -Z_RIB, Z_RIB), "Ref_Flex", "Flex (reference)"),
        (sector(MM["cellInner"], CELL_TOP,
                MM["cellStartX"] * MM["DPM"], CELL_A1,
                -HALF_BATT, HALF_BATT), "Ref_Cell", "Cell (reference)"),
):
    o = doc.addObject("Part::Feature", name)
    o.Shape = shape
    o.Label = label

envs = []
for p in BCU:
    a0, a1, z0, z1 = spans([p], 0.0)
    envs.append(sector(MM["R_BI"] - p["H"], MM["R_BI"], a0, a1, z0, z1))
o = doc.addObject("Part::Feature", "Ref_BcuParts")
o.Shape = Part.makeCompound(envs)
o.Label = "B.Cu parts (reference)"

# default view: the shell alone, framed. Refs are reference only.
# (ViewObject is None under freecadcmd, so this build also runs headless.)
def _show(o, vis):
    if getattr(o, "ViewObject", None):
        o.ViewObject.Visibility = vis


for ref in ("Ref_Flex", "Ref_Cell", "Ref_BcuParts"):
    _show(doc.getObject(ref), False)
_show(obj, True)

doc.recompute()
App.setActiveDocument(DOC_NAME)
try:
    Gui.ActiveDocument = Gui.getDocument(DOC_NAME)
    Gui.getDocument(DOC_NAME).ActiveView.viewIsometric()
    Gui.getDocument(DOC_NAME).ActiveView.fitAll()
except Exception:
    pass                                  # headless


# ---------------------------------------------------------------- verify
def report():
    out = []
    bb = BODY.BoundBox
    out.append("volume %.1f mm3 | bbox %.2f x %.2f x %.2f | solids %d" %
               (BODY.Volume, bb.XLength, bb.YLength, bb.ZLength, len(BODY.Solids)))
    for name, refs, a0, a1, z0, z1 in SPECS:
        out.append("  %-4s %-24s th %6.1f..%6.1f  z %6.2f..%5.2f" %
                   (name, ",".join(refs)[:24], a0, a1, z0, z1))
    for b in BRIDGES:
        out.append("  merged %s (ligament was %.2f mm)" % (b[4], b[5]))

    bad = []
    for name, refs, a0, a1, z0, z1 in SPECS:
        if name in ("P8", "J2", "TP2", "P9"):
            continue
        for ref in refs:
            e0, e1, ez0, ez1 = spans([BYREF[ref]], 0.0)
            if not (a0 <= e0 + 1e-6 and e1 <= a1 + 1e-6 and
                    z0 <= ez0 + 1e-6 and ez1 <= z1 + 1e-6):
                bad.append(ref)
    out.append("envelope containment: %s" %
               ("FAIL " + ",".join(bad) if bad else "ok, all %d parts" % len(BCU)))

    # thinnest shell left between the bore and the outer surface, plus the sleeve
    # left between every through pocket and the sleeve's face (the check that would
    # have caught the 0.08 mm film over P1/P2/P3)
    thin = [
        (MM["R_BI"] - BORE, "board"),
        (CELL_FACE - BORE, "cell seat"),
        (TAIL_FLOOR - BORE, "P8 relief"),
    ]
    for name, refs, a0, a1, z0, z1 in SPECS:
        thin.append((min(Z_EXT - z1, Z_EXT + z0), name + " ceiling"))
    thin.sort()
    out.append("thinnest shell: " + ", ".join("%s %.2f" % (t, w) for w, t in thin[:4]))
    flag = ["%s %.2f" % (t, w) for w, t in thin if w < MIN_WALL - 1e-6]
    out.append("BELOW %.1f: %s" % (MIN_WALL, ", ".join(flag) if flag else "none"))
    out.append("bore R%.2f (RING R%.2f, dropped %.2f for the wall rule)" %
               (BORE, MM["bore"], MM["bore"] - BORE))
    out.append("channels: board %.2f clear / cell %.2f clear; rails %.2f / %.2f; "
               "rim top R%.2f; overall width %.2f" %
               (BOARD_CH, CELL_CH, Z_OUT - Z_CH_BOARD, Z_OUT - HALF_CH,
                CELL_TOP, 2 * Z_OUT))

    bridged = {b[4] for b in BRIDGES}
    gaps = []
    for i, a in enumerate(SPECS):
        for b in SPECS[i + 1:]:
            if (a[0] + "/" + b[0]) in bridged or (b[0] + "/" + a[0]) in bridged:
                continue
            # A rib only exists where the two pockets face each other: a z gap counts
            # only when they overlap in θ, a θ gap only when they overlap in z. Without
            # that, two pockets 30 degrees apart report a "rib" that is solid wall.
            if min(a[3], b[3]) - max(a[2], b[2]) > 0:      # theta overlap
                dz = max(a[4] - b[5], b[4] - a[5])
                if dz > 0:
                    gaps.append((dz, a[0], b[0], "z"))
            if min(a[5], b[5]) - max(a[4], b[4]) > 0:      # z overlap
                dth = max(a[2] - b[3], b[2] - a[3])
                if dth > 0:
                    gaps.append((dth * math.pi / 180 * MM["R_BI"], a[0], b[0], "th"))
    gaps.sort()
    out.append("tightest ribs left: " + ", ".join(
        "%s/%s %.2f mm (%s)" % (g[1], g[2], g[0], g[3]) for g in gaps[:3]))
    return "\n".join(out)


REPORT = report()
print(REPORT)

# ---------------------------------------------------------------- wall gate
# Nothing reaches the disk unless the *shape itself* measures at least MIN_WALL.
# The gate is thick3d.py, not check_wall.py: a normal-ray probe cannot see a corner
# web (that is how rev6 shipped with a 0.377 mm rim/sleeve joint while the probe
# reported 1.020 and "below 1.00: 0").  thick3d measures face-pair distances and
# exact radial sections, both direction-free, and only counts a chord that runs
# through material.  A failing build raises here, before doc.saveAs, so the released
# STEP/STL/FCStd are left untouched.
import thick3d  # noqa: E402  (same folder as this script)

try:
    MEASURED_WALL, WALL_LINES = thick3d.gate(BODY, floor=MIN_WALL, step_deg=2.0)
except Exception as exc:                     # a broken gate must not pass silently
    raise RuntimeError("wall gate could not run: %s: %s"
                       % (type(exc).__name__, exc))
print("wall gate (thick3d, floor %.2f): %s" % (MIN_WALL, "; ".join(WALL_LINES)))
if MEASURED_WALL < MIN_WALL - 5e-3:
    raise RuntimeError(
        "wall gate FAILED: measured %.3f mm < %.2f mm floor - refusing to save "
        "(nothing written; run thick3d.py on the shape to see the chord)"
        % (MEASURED_WALL, MIN_WALL))
print("wall gate: PASS  measured %.3f mm" % MEASURED_WALL)


def fresh_view():
    """Fit the 3D view to the part after a rebuild.

    build() closes and recreates the document, so the viewer comes back on a default
    camera parked 1 mm from the origin with focalDistance 5 — the part is off-screen and
    the orbit pivot and zoom step are two orders of magnitude too small. Always refit.
    """
    try:
        import FreeCADGui
        view = FreeCADGui.getDocument(doc.Name).ActiveView
        if view is None:
            return
        view.viewAxonometric()
        view.fitAll()
    except Exception:
        pass                      # no GUI (headless build) - nothing to fit


fresh_view()

# Build stamp: the volume is the fastest way to tell a current document from a
# stale one.  A FreeCAD GUI session that still has an old inner_shell open and is
# saved afterwards will silently write that old shape over this file (that is how
# the J2/TP2 rim notches came back into a "fresh" FCStd on 2026-11-13: 725.6 mm3
# instead of 771.8).  Select InnerShell and read *Built* in the Data panel.
try:
    if not hasattr(obj, "Built"):
        obj.addProperty("App::PropertyString", "Built", "Build",
                        "Build stamp - compare before trusting the view")
    obj.Built = ("rev7 %s | %.1f mm3 | %.2f x %.2f x %.2f | board %.2f / cell %.2f "
                 "ch | rails %.2f / %.2f | walls %.2f (measured %.3f) | bore R%.2f | "
                 "rim +z closed, -z IR window only"
                 % (time.strftime("%Y-%m-%d %H:%M"), BODY.Volume,
                    BODY.BoundBox.XLength, BODY.BoundBox.YLength, BODY.BoundBox.ZLength,
                    BOARD_CH, CELL_CH, Z_OUT - Z_CH_BOARD, Z_OUT - HALF_CH,
                    MIN_WALL, MEASURED_WALL, BORE))
except Exception as exc:
    print("stamp failed:", exc)

doc.saveAs(FCSTD)
print("saved", os.path.basename(FCSTD),
      "(%.1f mm3 - a document showing a different volume is stale)"
      % BODY.Volume)
for fn, fnc in ((STEP, lambda: BODY.exportStep(STEP)),
                (STL, lambda: BODY.exportStl(STL))):
    try:
        fnc()
        print("saved", os.path.basename(fn), os.path.getsize(fn), "bytes")
    except Exception as exc:
        print("EXPORT FAILED", fn, type(exc).__name__, exc)
