"""Agent maze router for the ring flex.

Grid A* over F.Cu / In2.Cu / B.Cu (In1 is the ground plane, never routed).
Vias: through 0.45/0.30. Existing fanout microvias are treated as same-net cells.
Usage: python route_agent.py <board.kicad_pcb> [max_seconds]
Writes the routed board in place and a log next to it.
"""
import pcbnew, os, sys, math, time, heapq, collections

GRID = 0.05           # mm - needed to express 0.05 tracks through 0.2 mm gaps
TRACK_W = 0.05        # mm
VIA_W, VIA_D = 0.60, 0.30      # fab: 0.30 drill / 0.60 pad -> annular 0.15 (>= 0.10)
VIA_KEEPOUT = 0.50
VIA_COST = 8.0        # mm-equivalent
# fab floor used throughout (PCBWay / JLCPCB flex, checked 2026-10-22):
#   track/space 0.05 absolute (0.075 comfortable), microvia 0.10 drill / 0.30 pad,
#   through via 0.30 drill / 0.60 pad, annular >= 0.10
TURN_COST = 0.05
MARGIN = 0.10         # track half + clearance + grid round-off (0.05 grid)
PAD_MARGIN = 0.08     # pads: must be >= track half (0.025) + clearance (0.05); 0.2+2*0.08 < 0.4 keeps 0.4 pitch neighbours apart
EDGE_MARGIN = 0.25

LAYERS = [pcbnew.F_Cu, pcbnew.In2_Cu, pcbnew.B_Cu]
LNUM = {pcbnew.F_Cu: 0, pcbnew.In2_Cu: 1, pcbnew.B_Cu: 2}

_args = [a for a in sys.argv[1:] if not a.startswith("--")]
VIZ = "--viz" in sys.argv
SEED = 0
for _a in sys.argv:
    if _a.startswith('--seed='): SEED = int(_a.split('=')[1])
JITTER = 0.03
board_path = _args[0]
max_seconds = float(_args[1]) if len(_args) > 1 else 600.0
LOG = open(board_path + ".route.log", "w", encoding="utf-8")
def log(*a):
    LOG.write(" ".join(str(x) for x in a) + "\n"); LOG.flush()

b = pcbnew.LoadBoard(board_path)
MM = 1000000.0
bb = b.GetBoardEdgesBoundingBox()
X0, Y0 = bb.GetX()/MM, bb.GetY()/MM
X1, Y1 = bb.GetRight()/MM, bb.GetBottom()/MM
log("board bbox %.1f-%.1f x %.1f-%.1f" % (X0, X1, Y0, Y1))

NX = int((X1-X0)/GRID)+1
NY = int((Y1-Y0)/GRID)+1
NL = 3
log("grid", NX, NY, NL)

FREE, HARD = 0, -1
DUMP = [False]
VOK = set()
NC0 = [0]
occ = [[[0]*NY for _ in range(NX)] for _ in range(NL)]
via_block = [[False]*NY for _ in range(NX)]   # net code per cell, 0 free, -1 blocked

def ci(x): return int(round((x-X0)/GRID))
def cj(y): return int(round((y-Y0)/GRID))

def mark_disc(l, cx, cy, r2, net, clear_cells=1):
    i0 = max(0, ci(cx-r2)); i1 = min(NX-1, ci(cx+r2))
    j0 = max(0, cj(cy-r2)); j1 = min(NY-1, cj(cy+r2))
    for i in range(i0, i1+1):
        for j in range(j0, j1+1):
            if (X0+i*GRID-cx)**2 + (Y0+j*GRID-cy)**2 <= r2*r2:
                if occ[l][i][j] == 0:
                    occ[l][i][j] = net
                elif occ[l][i][j] != net:
                    occ[l][i][j] = HARD

# ---- mark hard blocks: edge margin + rule areas
for i in range(NX):
    for j in range(NY):
        x, y = X0+i*GRID, Y0+j*GRID
        if x < X0+EDGE_MARGIN or x > X1-EDGE_MARGIN or y < Y0+EDGE_MARGIN or y > Y1-EDGE_MARGIN:
            for l in range(NL): occ[l][i][j] = HARD

for z in b.Zones():
    if not z.GetIsRuleArea(): continue
    if not z.GetDoNotAllowTracks(): continue
    bbz = z.GetBoundingBox()
    x0, x1 = bbz.GetX()/MM, bbz.GetRight()/MM
    y0, y1 = bbz.GetY()/MM, bbz.GetBottom()/MM
    lset = z.GetLayerSet()
    hit = []
    for l, lid in enumerate(LAYERS):
        if lset.Contains(lid): hit.append(l)
    if not hit:
        log("rule area skipped (In1-only) %.1f-%.1f" % (x0, x1)); continue
    for i in range(max(0, ci(x0)), min(NX-1, ci(x1))+1):
        for j in range(max(0, cj(y0)), min(NY-1, cj(y1))+1):
            for l in hit:
                occ[l][i][j] = HARD
    log("rule area blocks %s over %.1f-%.1f" % (hit, x0, x1))

# ---- pads
pads_by_net = collections.defaultdict(list)
for fp in b.GetFootprints():
    for p in fp.Pads():
        nc = p.GetNetCode()
        c = p.GetPosition(); sz = p.GetSize()
        r = max(sz.x, sz.y)/2/MM
        rx = sz.x/2/MM; ry = sz.y/2/MM
        on = [l for l, lid in enumerate(LAYERS) if p.GetLayerSet().Contains(lid)]
        if not on: continue
        if nc <= 0:
            # unconnected / unused balls are still physical copper - hard-block them
            for l in on:
                i0 = max(0, ci(c.x/MM-rx-MARGIN)); i1 = min(NX-1, ci(c.x/MM+rx+MARGIN))
                j0 = max(0, cj(c.y/MM-ry-MARGIN)); j1 = min(NY-1, cj(c.y/MM+ry+MARGIN))
                for i in range(i0, i1+1):
                    for j in range(j0, j1+1):
                        occ[l][i][j] = HARD
            NC0[0] += 1
            continue
        # mark pad area on its layers (tighter margin: at 0.4 mm pitch a 0.10 margin
        # makes neighbouring pads share a boundary cell and they fight over it)
        PM = PAD_MARGIN
        for l in on:
            i0 = max(0, ci(c.x/MM-rx-PM)); i1 = min(NX-1, ci(c.x/MM+rx+PM))
            j0 = max(0, cj(c.y/MM-ry-PM)); j1 = min(NY-1, cj(c.y/MM+ry+PM))
            for i in range(i0, i1+1):
                for j in range(j0, j1+1):
                    occ[l][i][j] = nc
        pads_by_net[nc].append((l, c.x/MM, c.y/MM))

# ---- existing tracks and vias
for t in b.GetTracks():
    nc = t.GetNetCode()
    if isinstance(t, pcbnew.PCB_VIA):
        c = t.GetPosition()
        try:
            vw = t.GetWidth(pcbnew.F_Cu)/MM
        except Exception:
            vw = t.GetWidth()/MM
        for l in range(NL):
            mark_disc(l, c.x/MM, c.y/MM, vw/2 + MARGIN, nc, 0)
        # keepout scaled to the via: 0.50 mm is a through-via number and at 0.4 mm
        # pitch one microvia would block every neighbour, so the array can never
        # fan out vertically. A 0.2 mm microvia only needs ~0.25 mm.
        _vk = 0.25 if vw <= 0.30 else VIA_KEEPOUT
        for ii in range(max(0, ci(c.x/MM-_vk)), min(NX-1, ci(c.x/MM+_vk))+1):
            for jj in range(max(0, cj(c.y/MM-_vk)), min(NY-1, cj(c.y/MM+_vk))+1):
                if (X0+ii*GRID-c.x/MM)**2 + (Y0+jj*GRID-c.y/MM)**2 <= _vk*_vk:
                    via_block[ii][jj] = True
    else:
        l = LNUM.get(t.GetLayer())
        if l is None: continue
        s_, e_ = t.GetStart(), t.GetEnd()
        ax, ay, bx, by = s_.x/MM, s_.y/MM, e_.x/MM, e_.y/MM
        n = max(2, int(math.hypot(bx-ax, by-ay)/GRID))
        for k in range(n+1):
            px, py = ax+(bx-ax)*k/n, ay+(by-ay)*k/n
            mark_disc(l, px, py, t.GetWidth()/2/MM + MARGIN, nc, 0)

# ---- re-mark pads last: endpoints must never be sealed by via/track clearance
for fp in b.GetFootprints():
    for p in fp.Pads():
        nc = p.GetNetCode()
        if nc <= 0: continue
        c = p.GetPosition(); sz = p.GetSize()
        rx = sz.x/2/MM; ry = sz.y/2/MM
        on = [l for l, lid in enumerate(LAYERS) if p.GetLayerSet().Contains(lid)]
        for l in on:
            i0 = max(0, ci(c.x/MM-rx-PAD_MARGIN)); i1 = min(NX-1, ci(c.x/MM+rx+PAD_MARGIN))
            j0 = max(0, cj(c.y/MM-ry-PAD_MARGIN)); j1 = min(NY-1, cj(c.y/MM+ry+PAD_MARGIN))
            for i in range(i0, i1+1):
                for j in range(j0, j1+1):
                    occ[l][i][j] = nc

for l in range(NL):
    free_ct = sum(1 for i in range(NX) for j in range(NY) if occ[l][i][j] == 0)
    log('layer', l, 'free cells', free_ct, 'of', NX*NY)
log('net-0 (unused-ball) pads hard-blocked:', NC0[0])

# ---- via keepout bitmask: nets whose copper is within VIA_CLEAR of a cell
VMASK = [[0]*NY for _ in range(NX)]
VIA_CLEAR_CELLS = int(0.30/GRID)
def mark_vmask(cx, cy, r, nc):
    bit = (1 << nc) if nc > 0 else 1
    i0 = max(0, ci(cx-r)); i1 = min(NX-1, ci(cx+r))
    j0 = max(0, cj(cy-r)); j1 = min(NY-1, cj(cy+r))
    for i in range(i0, i1+1):
        for j in range(j0, j1+1):
            if (X0+i*GRID-cx)**2 + (Y0+j*GRID-cy)**2 <= r*r:
                VMASK[i][j] |= bit
_r = 0.33
for fp in b.GetFootprints():
    for p in fp.Pads():
        c = p.GetPosition(); sz = p.GetSize()
        mark_vmask(c.x/MM, c.y/MM, max(sz.x, sz.y)/2/MM + _r, p.GetNetCode())
for t in b.GetTracks():
    if isinstance(t, pcbnew.PCB_VIA):
        c = t.GetPosition()
        try: w = t.GetWidth(pcbnew.F_Cu)/MM
        except Exception: w = t.GetWidth()/MM
        mark_vmask(c.x/MM, c.y/MM, w/2 + _r, t.GetNetCode())
    else:
        s_, e_ = t.GetStart(), t.GetEnd()
        ax, ay, bx, by = s_.x/MM, s_.y/MM, e_.x/MM, e_.y/MM
        n = max(2, int(math.hypot(bx-ax, by-ay)/GRID))
        for k in range(n+1):
            mark_vmask(ax+(bx-ax)*k/n, ay+(by-ay)*k/n, t.GetWidth()/2/MM + _r, t.GetNetCode())
# Microvia mask: a 0.2/0.1 via needs only 0.10 radius + 0.05 clearance. Applying the
# 0.33 through-via radius to every pad puts the neighbours of a 0.4 mm-pitch pad
# inside its own keepout, so no layer change is ever legal there and the array can
# never fan out. Fine-region In2<->B microvias use this smaller mask instead.
VMASK_MICRO = [[0]*NY for _ in range(NX)]
def mark_vmask_micro_box(cx, cy, rx, ry, nc):
    bit = (1 << nc) if nc > 0 else 1
    i0 = max(0, ci(cx-rx)); i1 = min(NX-1, ci(cx+rx))
    j0 = max(0, cj(cy-ry)); j1 = min(NY-1, cj(cy+ry))
    for i in range(i0, i1+1):
        for j in range(j0, j1+1):
            VMASK_MICRO[i][j] |= bit
for fp in b.GetFootprints():
    for p in fp.Pads():
        c = p.GetPosition(); sz = p.GetSize()
        # rectangle, not a circle of the long radius: a 0.2 x 0.6 QFN pad would
        # otherwise cast a 0.46 mm circle that swallows its 0.4 mm-pitch neighbours
        mark_vmask_micro_box(c.x/MM, c.y/MM, sz.x/2/MM + 0.15, sz.y/2/MM + 0.15, p.GetNetCode())
log('via bitmask built')

# ---- FINE regions: 0.4 mm-pitch arrays use 0.2 mm microvias, never 0.45 through vias
FINE = [[False]*NY for _ in range(NX)]
for _ref in ("U1", "U3", "U4", "U5"):
    _fp = b.FindFootprintByReference(_ref)
    if not _fp: continue
    for _p in _fp.Pads():
        _c = _p.GetPosition(); _sz = _p.GetSize()
        _r = max(_sz.x, _sz.y)/2/MM + 0.60
        for _i in range(max(0, ci(_c.x/MM-_r)), min(NX-1, ci(_c.x/MM+_r))+1):
            for _j in range(max(0, cj(_c.y/MM-_r)), min(NY-1, cj(_c.y/MM+_r))+1):
                if (X0+_i*GRID-_c.x/MM)**2 + (Y0+_j*GRID-_c.y/MM)**2 <= _r*_r:
                    FINE[_i][_j] = True
log('fine-region cells:', sum(1 for i in range(NX) for j in range(NY) if FINE[i][j]))

GNDNC = b.FindNet('GND').GetNetCode() if b.FindNet('GND') else -1
# ---- GND pre-stitch: tie every ground pad to In1 with a via (no GND traces)
if GNDNC > 0:
    _g = 0
    for fp in b.GetFootprints():
        for p in fp.Pads():
            if p.GetNetCode() != GNDNC: continue
            c = p.GetPosition(); sz = p.GetSize()
            mn = min(sz.x, sz.y)/MM
            onF = p.GetLayerSet().Contains(pcbnew.F_Cu)
            onB = p.GetLayerSet().Contains(pcbnew.B_Cu)
            v = pcbnew.PCB_VIA(b)
            v.SetPosition(c); v.SetNetCode(GNDNC)
            if onF and mn >= 0.26:
                v.SetWidth(int(0.30*MM)); v.SetDrill(int(0.10*MM))
                v.SetViaType(pcbnew.VIATYPE_MICROVIA); v.SetLayerPair(pcbnew.F_Cu, pcbnew.In1_Cu)
            elif onB and mn >= 0.46:
                v.SetWidth(int(0.60*MM)); v.SetDrill(int(0.30*MM))
                v.SetViaType(pcbnew.VIATYPE_THROUGH); v.SetLayerPair(pcbnew.F_Cu, pcbnew.B_Cu)
            else:
                continue
            b.Add(v); _g += 1
            # mark the stitch via into the grid: it is added after the mask build,
            # so without this the router treats it as empty space and routes through it
            for _l in range(NL):
                mark_disc(_l, c.x/MM, c.y/MM, 0.25/2 + MARGIN, GNDNC, 0)
            _vk = 0.25
            for _ii in range(max(0, ci(c.x/MM-_vk)), min(NX-1, ci(c.x/MM+_vk))+1):
                for _jj in range(max(0, cj(c.y/MM-_vk)), min(NY-1, cj(c.y/MM+_vk))+1):
                    if (X0+_ii*GRID-c.x/MM)**2 + (Y0+_jj*GRID-c.y/MM)**2 <= _vk*_vk:
                        via_block[_ii][_jj] = True
    log('GND pad->plane vias:', _g)
# ---- one-shot diagnostic: what does the router actually see at a QFN pad?
if "--diag" in sys.argv:
    for _ref in ("U3", "U4", "U5"):
        _u = b.FindFootprintByReference(_ref)
        if not _u: continue
        _ps = [q for q in _u.Pads() if q.GetNumber() == "1"]
        if not _ps: continue
        _p = _ps[0]; _c = _p.GetPosition(); _i = ci(_c.x/MM); _j = cj(_c.y/MM)
        _on = [l for l, lid in enumerate(LAYERS) if _p.GetLayerSet().Contains(lid)]
        _nc = _p.GetNetCode()
        log("DIAG %s.1 net=%s at %.2f,%.2f cell=%d,%d layers=%s" % (_ref, _nc, _c.x/MM, _c.y/MM, _i, _j, _on))
        log("   FINE=%s via_block=%s VMASK=%d VMASK_MICRO=%d" % (FINE[_i][_j], via_block[_i][_j], VMASK[_i][_j], VMASK_MICRO[_i][_j]))
        for _l in range(NL):
            _nb = [occ[_l][_i+dx][_j+dy] for dx, dy in ((1,0),(-1,0),(0,1),(0,-1))]
            log("   layer %d occ=%s neighbours=%s" % (_l, occ[_l][_i][_j], _nb))
        log("   via allowed now: %s" % (not (VMASK_MICRO[_i][_j] & ~(1 << _nc)) and not via_block[_i][_j]))
# ---- existing fanout microvias: let A* change layers AT them (the docstring promise).
# Without this, pre-placed In2<->B vias are inert and get pruned as dangling.
for _t in b.GetTracks():
    if isinstance(_t, pcbnew.PCB_VIA) and _t.TopLayer() == pcbnew.In2_Cu and _t.BottomLayer() == pcbnew.B_Cu:
        VOK.add((ci(_t.GetPosition().x/MM), cj(_t.GetPosition().y/MM), _t.GetNetCode()))
log('fanout vias usable as layer bridges:', len(VOK))
blocked = sum(1 for l in range(NL) for i in range(NX) for j in range(NY) if occ[l][i][j] == HARD)
log("hard-blocked cells %d of %d" % (blocked, NX*NY*NL))

# ---- A*
DIRS = [(1,0),(-1,0),(0,1),(0,-1),(1,1),(1,-1),(-1,1),(-1,-1)]

def astar(net, start, goal, t_end):
    (sl, si, sj) = start
    (gl, gi, gj) = goal
    if occ[gl][gi][gj] not in (0, net):
        log("   astar reject: goal l=%d i=%d j=%d val=%s net=%s | start val=%s" %
            (gl, gi, gj, occ[gl][gi][gj], net, occ[sl][si][sj]))
        return None
    openq = [(0.0, 0.0, si, sj, sl, -1)]
    best = {(si, sj, sl): (0.0, None)}
    gx, gy = X0+gi*GRID, Y0+gj*GRID
    # bounded search window: ~4 mm around the pair (routing rarely detours further)
    WIN = int(4.0/GRID)
    mi0 = max(0, min(si, gi) - WIN); mi1 = min(NX-1, max(si, gi) + WIN)
    mj0 = max(0, min(sj, gj) - WIN); mj1 = min(NY-1, max(sj, gj) + WIN)
    nodes = 0
    while openq:
        nodes += 1
        if nodes % 20000 == 0 and time.time() > t_end: return None
        if nodes > 400000: return None
        f, g, i, j, l, par = heapq.heappop(openq)
        key = (i, j, l)
        cur = best.get(key)
        if cur is None or g > cur[0] + 1e-9: continue
        if i == gi and j == gj and l == gl:
            # rebuild
            path = []
            k = key
            while k is not None:
                path.append(k); k = best[k][1]
            path.reverse(); return path
        x, y = X0+i*GRID, Y0+j*GRID
        for dx, dy in DIRS:
            ni, nj = i+dx, j+dy
            if ni < 0 or nj < 0 or ni >= NX or nj >= NY: continue
            if ni < mi0 or ni > mi1 or nj < mj0 or nj > mj1: continue
            v = occ[l][ni][nj]
            if v != 0 and v != net: continue
            if dx and dy:
                # no corner cutting: a diagonal step needs both orthogonal side
                # cells clear, else the track squeezes through a 0.05 mm corner
                if occ[l][i+dx][j] not in (0, net) or occ[l][i][j+dy] not in (0, net):
                    continue
            step = GRID*(1.4142 if dx and dy else 1.0)
            if SEED:
                step += JITTER * ((((ni*73856093) ^ (nj*19349663) ^ (l*83492791) ^ (SEED*2654435761)) & 0xffff) / 65535.0)
            if isinstance(par, tuple) and (par[0]-i, par[1]-j) != (-dx, -dy): step += TURN_COST
            ng = cur[0] + step
            nk = (ni, nj, l)
            if nk not in best or ng < best[nk][0]:
                best[nk] = (ng, key)
                _dx = abs(X0+ni*GRID-gx); _dy = abs(Y0+nj*GRID-gy)
                h = 1.15*((_dx+_dy) + 0.4142*min(_dx,_dy))
                heapq.heappush(openq, (ng+h, ng, ni, nj, l, key))
        # layer changes
        for dl in (-1, 1):
            nl = l+dl
            if nl < 0 or nl >= NL: continue
            if FINE[i][j] and {l, nl} != {1, 2}: continue   # arrays: only In2<->B microvia
            if (i, j, net) in VOK:
                pass          # an existing same-net microvia already bridges these two layers
            else:
                if via_block[i][j]: continue
                _m = VMASK_MICRO if (FINE[i][j] and {l, nl} == {1, 2}) else VMASK
                if _m[i][j] & ~(1 << net): continue
            v = occ[nl][i][j]
            if v != 0 and v != net: continue
            ng = cur[0] + VIA_COST
            nk = (i, j, nl)
            if nk not in best or ng < best[nk][0]:
                best[nk] = (ng, key)
                _dx = abs(x-gx); _dy = abs(y-gy)
                h = 1.15*((_dx+_dy) + 0.4142*min(_dx,_dy))
                heapq.heappush(openq, (ng+h, ng, i, j, nl, key))
    if not DUMP[0]:
        DUMP[0] = True
        log('  DUMP start l=%d i=%d j=%d val=%s net=%s' % (sl, si, sj, occ[sl][si][sj], net))
        for dj in range(-5, 6):
            row = ''
            for di in range(-5, 6):
                ni, nj = si+di, sj+dj
                v = occ[sl][ni][nj] if (0 <= ni < NX and 0 <= nj < NY) else 'X'
                row += ('%4s' % v)
            log('   ', row)
    log('   astar exhausted after', nodes, 'nodes')
    return None

def commit(l, i, j, net):
    for di in (-2,-1, 0, 1, 2):
        for dj in (-2,-1, 0, 1, 2):
            ni, nj = i+di, j+dj
            if 0 <= ni < NX and 0 <= nj < NY:
                if occ[l][ni][nj] == 0: occ[l][ni][nj] = net

# ---- net ordering
nets = {}
for fp in b.GetFootprints():
    pass
GNDNC = b.FindNet('GND').GetNetCode() if b.FindNet('GND') else -1
for nc, pts in pads_by_net.items():
    # GND is routed too: B-side 0201 pads cannot take a 0.45 mm through via
    if len(pts) < 2: continue
    xs = [p[1] for p in pts]; ys = [p[2] for p in pts]
    span = (max(xs)-min(xs)) + (max(ys)-min(ys))
    nets[nc] = (len(pts), span, pts)
order = sorted(nets.items(), key=lambda kv: (kv[1][0], kv[1][1]))
log("nets to route:", len(order))

t_start = time.time(); t_end = t_start + max_seconds
routed = failed = 0
new_tracks = []
for nc, (np_, span, pts) in order:
    if time.time() > t_end: log("time budget reached"); break
    tree = [pts[0]]
    remaining = pts[1:]
    ok = True
    while remaining:
        # try every (remaining pad, tree node) pair, nearest first
        pairs = []
        for p in remaining:
            for q in tree:
                d = abs(p[1]-q[1]) + abs(p[2]-q[2]) + (0 if p[0] == q[0] else 5)
                pairs.append((d, p, q))
        pairs.sort(key=lambda t: t[0])
        progress = False
        for d, p, q in pairs:
            start = (q[0], ci(q[1]), cj(q[2]))
            goal  = (p[0], ci(p[1]), cj(p[2]))
            path = astar(nc, start, goal, t_end)
            if path is None:
                continue
            path = [(pp[2], pp[0], pp[1]) for pp in path]
            for (l, i, j) in path: commit(l, i, j, nc)
            for a_, b_ in zip(path, path[1:]):
                if a_[0] != b_[0]:
                    vx, vy = X0+a_[1]*GRID, Y0+a_[2]*GRID
                    for ii in range(max(0, ci(vx-VIA_KEEPOUT)), min(NX-1, ci(vx+VIA_KEEPOUT))+1):
                        for jj in range(max(0, cj(vy-VIA_KEEPOUT)), min(NY-1, cj(vy+VIA_KEEPOUT))+1):
                            if (X0+ii*GRID-vx)**2 + (Y0+jj*GRID-vy)**2 <= VIA_KEEPOUT**2:
                                via_block[ii][jj] = True
            new_tracks.append((nc, path))
            tree.append(p); remaining.remove(p)
            progress = True
            break
        if not progress:
            ok = False; break

    if ok: routed += 1
    else:
        failed += 1
        log("FAILED net", nc)

log("routed", routed, "failed", failed, "in %.0fs" % (time.time()-t_start))

# ---- write tracks
def _emit_run(nc, run):
    """Emit one track per straight run of the path.

    The old code drew a single segment from run[0] to run[-1], which for a
    staircase path is a chord straight through pads and vias - the source of the
    'shorting_items' and 'tracks_crossing' DRC classes.
    """
    if len(run) < 2:
        return
    l = run[0][0]
    start = run[0]
    prev = run[0]
    pdir = None
    for node in run[1:]:
        d = (node[1] - prev[1], node[2] - prev[2])
        if pdir is not None and d != pdir:
            t = pcbnew.PCB_TRACK(b)
            t.SetStart(pcbnew.VECTOR2I(int((X0 + start[1] * GRID) * MM), int((Y0 + start[2] * GRID) * MM)))
            t.SetEnd(pcbnew.VECTOR2I(int((X0 + prev[1] * GRID) * MM), int((Y0 + prev[2] * GRID) * MM)))
            t.SetWidth(int(TRACK_W * MM)); t.SetLayer(LAYERS[l]); t.SetNetCode(nc)
            b.Add(t)
            start = prev
        pdir = d
        prev = node
    t = pcbnew.PCB_TRACK(b)
    t.SetStart(pcbnew.VECTOR2I(int((X0 + start[1] * GRID) * MM), int((Y0 + start[2] * GRID) * MM)))
    t.SetEnd(pcbnew.VECTOR2I(int((X0 + prev[1] * GRID) * MM), int((Y0 + prev[2] * GRID) * MM)))
    t.SetWidth(int(TRACK_W * MM)); t.SetLayer(LAYERS[l]); t.SetNetCode(nc)
    b.Add(t)

for nc, path in new_tracks:
    run = []
    for k, (l, i, j) in enumerate(path):
        if run and run[-1][0] != l:
            _emit_run(nc, run)
            run = []
        run.append((l, i, j))
    _emit_run(nc, run)
    # vias at layer changes
    for a, c in zip(path, path[1:]):
        if a[0] != c[0]:
            v = pcbnew.PCB_VIA(b)
            v.SetPosition(pcbnew.VECTOR2I(int((X0+a[1]*GRID)*MM), int((Y0+a[2]*GRID)*MM)))
            _pair = {a[0], c[0]}
            if FINE[a[1]][a[2]] and _pair == {1, 2}:
                v.SetWidth(int(0.30*MM)); v.SetDrill(int(0.10*MM))
                v.SetViaType(pcbnew.VIATYPE_MICROVIA); v.SetLayerPair(pcbnew.In2_Cu, pcbnew.B_Cu)
            else:
                v.SetWidth(int(VIA_W*MM)); v.SetDrill(int(VIA_D*MM))
                v.SetViaType(pcbnew.VIATYPE_THROUGH); v.SetLayerPair(pcbnew.F_Cu, pcbnew.B_Cu)
            v.SetNetCode(nc); b.Add(v)

# ---- prune fanout microvias that ended up with no In2 copper
in2_pts = []
for t in b.GetTracks():
    if isinstance(t, pcbnew.PCB_VIA): continue
    if t.GetLayerName() != "In2.Cu": continue
    for p in (t.GetStart(), t.GetEnd()):
        in2_pts.append((p.x/MM, p.y/MM, t.GetNetCode()))
dead_v = []
for t in b.GetTracks():
    if not isinstance(t, pcbnew.PCB_VIA): continue
    if t.GetDrillValue() > 110000: continue
    c = t.GetPosition(); nc = t.GetNetCode()
    if nc == GNDNC: continue   # GND vias tie to the In1 plane - keep
    if not any(abs(c.x/MM-x) < 0.12 and abs(c.y/MM-y) < 0.12 and n == nc for (x, y, n) in in2_pts):
        dead_v.append(t)
for t in dead_v: b.Remove(t)
log("dangling microvias pruned:", len(dead_v))

pcbnew.ZONE_FILLER(b).Fill(b.Zones())
log('zones refilled')
pcbnew.SaveBoard(board_path, b)
log("saved", board_path)

if VIZ:
    import subprocess
    kcli = r"C:\Program Files\KiCad\10.0\bin\kicad-cli.exe"
    stem = os.path.splitext(board_path)[0]
    try:
        subprocess.run([kcli, "pcb", "export", "svg", "--layers", "F.Cu,In2.Cu,B.Cu,Edge.Cuts",
                        "--output", stem + "_layers.svg", board_path],
                       capture_output=True, timeout=120)
        subprocess.run([kcli, "pcb", "render", "--side", "front", "--zoom", "4",
                        "--output", stem + "_front.png", board_path],
                       capture_output=True, timeout=180)
        subprocess.run([kcli, "pcb", "render", "--side", "back", "--zoom", "4",
                        "--output", stem + "_back.png", board_path],
                       capture_output=True, timeout=180)
        log("viz:", stem + "_layers.svg", stem + "_front.png", stem + "_back.png")
    except Exception as e:
        log("viz failed:", e)

LOG.close()
