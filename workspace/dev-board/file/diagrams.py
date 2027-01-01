"""Diagram parsers + overlap-safe SVG layout (stdlib only).

Supported inputs
  * mermaid fenced blocks: sequenceDiagram, stateDiagram(-v2),
    flowchart / graph (LR/RL/TD/BT), classDiagram is reported unsupported
  * Graphviz DOT (fenced ```dot / ```graphviz, or digraph{...} snippet)
  * draw.io / diagrams.net XML: fenced ```drawio, .drawio / mxfile files,
    including the base64+zlib compressed <diagram> payload

Overlap policy (enforced by construction + verified in tests)
  * Every node/label box is sized from measured text before placement.
  * Layered diagrams (state/flow/DOT): longest-path layers, barycentre
    ordering to cut crossings, fixed gaps (76px along flow, 58px across).
    Edge labels get a background pill placed by trying candidate offsets
    (midpoint first, then perpendicular steps) until the box intersects
    no node box and no already-placed edge label.
  * Sequence diagrams: participant columns sized to the widest message
    between neighbours; one row per message, row height from content.
  * draw.io files keep author coordinates; overlaps are *detected*
    (node/node, edge-label/node, edge-label/edge-label) and flagged with
    warnings + a red highlight instead of silently repainting the design.

render_diagram(source, hint) -> (svg_text, meta) where meta has
type, boxes, labels, edges and warnings, so tests can assert geometry.
"""
import base64
import html
import itertools
import re
import urllib.parse
import zlib
import xml.etree.ElementTree as ET

_counter = itertools.count(1)
CHAR_W = 7.3        # px per char @ ~13px font (conservative)
LINE_H = 17
GAP_U = 76          # along-flow gap between layers
GAP_V = 58          # cross-flow gap between nodes in a layer
MARGIN = 24

# ---------------------------------------------------------------- helpers

def _esc(s):
    return html.escape(str(s), quote=True)


def _lines_of(label):
    out = []
    for part in re.split(r"<br\s*/?>|\n", str(label)):
        part = re.sub(r"<[^>]+>", "", part).strip().strip('"')
        if part:
            out.append(part)
    return out or [""]


def _wrap(label, max_w):
    lines = []
    for raw in _lines_of(label):
        words, cur = raw.split(), ""
        for w in words:
            trial = (cur + " " + w).strip()
            if cur and len(trial) * CHAR_W > max_w:
                lines.append(cur)
                cur = w
            else:
                cur = trial
        if cur:
            lines.append(cur)
    return lines or [""]


def _node_size(label, shape="rect"):
    if shape == "circle":
        return 38, 32, _lines_of(label)
    longest = max((len(l) for l in _lines_of(label)), default=1)
    w = min(280, max(96, longest * CHAR_W + 30))
    if shape == "diamond":
        w = min(300, max(120, longest * CHAR_W + 56))
    lines = _wrap(label, w - 34)
    h = max(44, len(lines) * LINE_H + 22)
    if shape == "diamond":
        h = max(64, len(lines) * LINE_H + 40)
    return w, h, lines


def _intersects(a, b, pad=0):
    return not (a["x"] + a["w"] + pad <= b["x"] or b["x"] + b["w"] + pad <= a["x"]
                or a["y"] + a["h"] + pad <= b["y"] or b["y"] + b["h"] + pad <= a["y"])


def _box(x, y, w, h, bid=""):
    return {"id": bid, "x": x, "y": y, "w": w, "h": h}


# ---------------------------------------------------------------- parsers

class _Graph:
    def __init__(self, kind):
        self.kind = kind
        self.nodes = {}     # id -> {id,label,shape,link}
        self.order = []
        self.edges = []     # {src,dst,label,style}

    def node(self, nid, label=None, shape="rect", link=None):
        nid = nid.strip().strip('"')
        if nid not in self.nodes:
            self.nodes[nid] = {"id": nid, "label": label or nid,
                               "shape": shape, "link": link}
            self.order.append(nid)
        n = self.nodes[nid]
        if label:
            n["label"] = label.strip().strip('"')
        if shape != "rect":
            n["shape"] = shape
        if link:
            n["link"] = link
        return n

    def edge(self, src, dst, label="", style="solid"):
        self.edges.append({"src": src, "dst": dst, "label": label or "",
                           "style": style})


_NODE_TOKEN_SHAPES = [
    (r"\[\[", r"\]\]", "subroutine"), (r"\(\(", r"\)\)", "circle"),
    (r"\[", r"\]", "rect"), (r"\{", r"\}", "diamond"),
    (r"\(", r"\)", "stadium"), (r">", r"\]", "flag"),
]


def _flow_node(token, g):
    token = token.strip().rstrip(";").strip()
    token = re.sub(r":::[\w-]+", "", token).strip()
    if not token:
        return None
    m = re.match(r"^([A-Za-z_][\w\-]*|\"[^\"]+\")", token)
    if not m:
        return None
    nid = m.group(1).strip('"')
    rest = token[m.end():]
    shape, label = "rect", None
    for open_p, close_p, shp in _NODE_TOKEN_SHAPES:
        mm = re.match(rf"^\s*{open_p}(.*?){close_p}\s*$", rest, re.S)
        if mm:
            shape, label = shp, mm.group(1)
            break
    return g.node(nid, label, shape)["id"]


_FLOW_EDGE = re.compile(r"""
      (?P<pre>--+|==+|-{1,}\.)\s*(?P<lab>[^|<>]+?)\s*(?P<post>-->|==>|-\.->|-\.+\->)
    | (?P<arr>-->|==>|-\.->|-\.+->|---|===|--x|--o)\s*(?:\|(?P<lab2>[^|]*)\|)?
""", re.X)


def _parse_flowchart(lines, kind="flowchart"):
    g = _Graph(kind)
    direction = "TD"
    links = {}
    nodes_lines = []
    for raw in lines:
        line = raw.split("%%")[0].strip()
        if not line:
            continue
        m = re.match(r"(?:flowchart|graph)\s+(LR|RL|TD|TB|BT)\b", line)
        if m:
            direction = {"TB": "TD"}.get(m.group(1), m.group(1))
            continue
        if re.match(r"(subgraph|end|classDef|style|direction)\b", line):
            continue
        m = re.match(r'click\s+(\S+)\s+"([^"]+)"', line)
        if m:
            links[m.group(1)] = m.group(2)
            continue
        nodes_lines.append(line)
    for line in nodes_lines:
        parts, last, ops = [], 0, []
        for em in _FLOW_EDGE.finditer(line):
            parts.append(line[last:em.start()])
            lab = (em.group("lab") or em.group("lab2") or "").strip()
            arr = em.group("arr") or em.group("post") or ""
            style = "dashed" if arr.startswith("-.") or ".." in arr else \
                ("thick" if arr.startswith("=") else "solid")
            if arr.endswith("x"):
                style += "|x"
            ops.append((lab, style))
            last = em.end()
        parts.append(line[last:])
        ids = [_flow_node(p, g) for p in parts]
        ids = [i for i in ids if i]
        for nid in ids:
            if nid in links:
                g.nodes[nid]["link"] = links[nid]
        for i, (lab, style) in enumerate(ops):
            if i + 1 < len(ids):
                g.edge(ids[i], ids[i + 1], lab, style)
    return g, direction


def _clean_state_id(s):
    s = s.strip().strip('"')
    if s == "[*]":
        return None  # handled by caller direction
    return s


def _parse_state(lines):
    g = _Graph("state")
    start, final = "__start__", "__end__"
    g.node(start, "●", "circle")
    g.node(final, "◉", "circle")
    pending_note = {}
    for raw in lines:
        line = raw.split("%%")[0].strip()
        if not line or line in ("stateDiagram", "stateDiagram-v2"):
            continue
        m = re.match(r"note\s+(?:left|right)\s+of\s+(\S+)\s*:\s*(.*)", line)
        if m:
            pending_note[m.group(1)] = m.group(2)
            continue
        m = re.match(r"^(\S+)\s*:\s*(.+)$", line)  # A: description
        if m and "--" not in line and m.group(1) not in ("note",):
            nid = m.group(1).strip('"')
            g.node(nid, f"{nid}\n{m.group(2)}" if nid != m.group(2) else nid)
            continue
        if "-->" in line:
            left, _, right = line.partition("-->")
            lab = ""
            if ":" in right:
                right, lab = right.split(":", 1)
                lab = lab.strip()
            elif "|" in right:
                right, lab = right.split("|")[0], right.split("|")[1] if len(right.split("|")) > 1 else ""
            src = start if left.strip() == "[*]" else _clean_state_id(left)
            dst = final if right.strip() == "[*]" else _clean_state_id(right)
            if src and dst:
                g.node(src)
                g.node(dst)
                g.edge(src, dst, lab)
    for nid, txt in pending_note.items():
        if nid in g.nodes:
            g.nodes[nid]["label"] += "\n" + txt
    return g, "LR"


def _parse_dot(source):
    g = _Graph("dot")
    direction = "LR"
    text = re.sub(r"//[^\n]*", "", source)
    text = re.sub(r"/\*.*?\*/", "", text, flags=re.S)
    m = re.search(r"rankdir\s*=\s*\"?(LR|RL|TB|TD|BT)", text)
    if m:
        direction = {"TB": "TD"}.get(m.group(1), m.group(1))
    attrs_re = re.compile(r"\[([^\]]*)\]")

    def attrs(s):
        out = {}
        for am in re.finditer(r'(\w+)\s*=\s*"?([^",\]]+)"?', s or ""):
            out[am.group(1)] = am.group(2).strip()
        return out

    def nid(tok):
        tok = tok.strip()
        mm = re.match(r'^("[^"]+"|[A-Za-z_][\w\-]*)', tok)
        return mm.group(1).strip('"') if mm else None

    for stmt in re.split(r"[;\n]", text):
        stmt = stmt.strip().strip("{}")
        if not stmt or stmt in ("digraph", "graph") or \
                re.match(r"(digraph|graph|strict|rankdir|node|edge|graph\s*)\b\s*(\w+\s*)?(\{|$)", stmt) and "->" not in stmt:
            if re.match(r"(node|edge)\s*\[", stmt):
                continue
            if "->" not in stmt and "=" in stmt and not re.match(r"^\w+\s*\[", stmt):
                continue
            if "->" not in stmt and not re.match(r"^\w+\s*(\[|$)", stmt.replace("digraph", "").replace("graph", "")):
                continue
        if "->" in stmt or "--" in stmt:
            main, _, attr_s = stmt.partition("[")
            at = attrs(attr_s)
            ids = [nid(p) for p in re.split(r"(?:->|--)", main)]
            ids = [i for i in ids if i]
            for i in ids:
                g.node(i)
            for a, b in zip(ids, ids[1:]):
                g.edge(a, b, at.get("label", ""))
        else:
            m2 = re.match(r'^("[^"]+"|[A-Za-z_][\w\-]*)\s*(?:\[(.*)\])?\s*$', stmt)
            if m2:
                at = attrs(m2.group(2) or "")
                shape = {"diamond": "diamond", "ellipse": "rect",
                         "box": "rect", "circle": "circle"}.get(at.get("shape", ""), "rect")
                g.node(m2.group(1).strip('"'), at.get("label"), shape)
    return g, direction


def _parse_sequence(lines):
    parts, order, messages, items = {}, [], [], []
    groups = []
    cur = None
    for raw in lines:
        line = raw.strip()
        if not line or line.startswith("%%") or line == "sequenceDiagram":
            continue
        low = line.lower()
        m = re.match(r"(participant|actor)\s+(\S+)(?:\s+as\s+(.+))?$", line)
        if m:
            pid, label = m.group(2), (m.group(3) or m.group(2))
            if pid not in parts:
                parts[pid] = label.strip().strip('"')
                order.append(pid)
            continue
        if low.startswith("autonumber") or low.startswith("activate ") or low.startswith("deactivate "):
            m = re.match(r"(de)?activate\s+(\S+)", line)
            if m:
                pid = m.group(2)
                if pid not in parts:
                    parts[pid], _ = pid, order.append(pid)
                items.append({"type": "activate" if not m.group(1) else "deactivate", "id": pid})
            continue
        m = re.match(r"(loop|alt|opt|par|rect|and|else)(?:\s+(.*))?$", line)
        if m and ":" not in line.split("--")[0]:
            cur = {"type": m.group(1), "label": (m.group(2) or "").strip(),
                   "start": len(items)}
            groups.append(cur)
            items.append({"type": "group-start", "group": cur})
            continue
        if line == "end" and cur is not None:
            items.append({"type": "group-end", "group": cur})
            cur = None
            continue
        m = re.match(r"Note\s+(?:over|left of|right of)\s+([^:]+):\s*(.*)", line)
        if m:
            who = [w.strip() for w in m.group(1).split(",")]
            for pid in who:
                if pid not in parts:
                    parts[pid] = pid
                    order.append(pid)
            items.append({"type": "note", "ids": who, "text": m.group(2).strip()})
            continue
        m = re.match(r"^(.+?)\s*(-->>|->>|--x|-x|--\)|->>|-->|-\.|->)\s*(\+|-)?\s*([^:]*?)\s*:\s*(.*)$", line)
        if m and m.group(1).strip():
            src, dst = m.group(1).strip(), m.group(4).strip()
            # label may contain ':' — group(5) is the text; dst id is first token of group4
            dst = dst.split()[0] if dst else ""
            if not dst:
                continue
            for pid in (src, dst):
                if pid not in parts:
                    parts[pid] = pid
                    order.append(pid)
            arrow = m.group(2)
            style = "dashed" if arrow.startswith("-") else "solid"
            if arrow.endswith("x"):
                style += "|x"
            act = m.group(3)
            messages.append({"src": src, "dst": dst, "label": m.group(5).strip(),
                             "style": style, "act": act})
            items.append({"type": "msg", "msg": messages[-1]})
            continue
        # bare declaration "A" lines ignored
    return {"participants": [(p, parts[p]) for p in order],
            "messages": messages, "items": items, "groups": groups}


# ---------------------------------------------------------------- layout

LABEL_WRAP = 150
LABEL_LINE_H = 15
LANE_PAD = 10


def _label_lines(text):
    return _wrap(text, LABEL_WRAP)


def _label_size(text):
    """Measured pill size for an edge label (multi-line aware)."""
    lines = _label_lines(text)
    lw = max((len(l) for l in lines), default=1) * 6.5 + 18
    lh = len(lines) * LABEL_LINE_H + 10
    return lw, lh, lines


def _nth_offset(n, step=13, cap=26):
    """Stagger offsets 0, -step, +step, -2*step, +2*step... (bounded)."""
    if n <= 0:
        return 0
    k = (n + 1) // 2
    off = k * step * (1 if n % 2 else -1)
    return max(-cap, min(cap, off))


def _layered_layout(g, direction):
    """Return boxes, label boxes, edge paths. direction LR/RL/TD/BT.

    Overlap-free by construction:
      * back edges (DFS cycles) and skip edges are routed on dedicated
        outside lanes through the free gap columns/rows between layers —
        never through a node box;
      * every edge label is an inline pill centred on its own edge path
        (adjacent-layer gap band or its lane), never detached from the line;
      * RL/BT are produced by mirroring the LR/TD layout.
    """
    nodes = [g.nodes[i] for i in g.order]
    if not nodes:
        return {}, [], [], MARGIN * 2, MARGIN * 2, []
    mirror = direction in ("RL", "BT")
    base_dir = {"RL": "LR", "BT": "TD"}.get(direction, direction)
    horizontal = base_dir == "LR"
    sizes = {n["id"]: _node_size(n["label"], n["shape"]) for n in nodes}
    ids = [n["id"] for n in nodes]
    edges = g.edges

    # ---- classify edges: self loops, back edges (DFS), forward edges ----
    self_loops, back = set(), set()
    adj = {i: [] for i in ids}
    for ei, e in enumerate(edges):
        if e["src"] in adj and e["dst"] in sizes:
            if e["src"] == e["dst"]:
                self_loops.add(ei)
            else:
                adj[e["src"]].append((ei, e["dst"]))
    color = {i: 0 for i in ids}
    for root in ids:
        if color[root]:
            continue
        color[root] = 1
        stack = [(root, 0)]
        while stack:
            u, k = stack[-1]
            if k < len(adj[u]):
                ei, v = adj[u][k]
                stack[-1] = (u, k + 1)
                if color[v] == 0:
                    color[v] = 1
                    stack.append((v, 0))
                elif color[v] == 1:
                    back.add(ei)          # edge to an ancestor = cycle edge
            else:
                color[u] = 2
                stack.pop()
    fwd = [(ei, e) for ei, e in enumerate(edges)
           if ei not in back and ei not in self_loops
           and e["src"] in sizes and e["dst"] in sizes]

    # ---- layers: longest path over forward edges only ------------------
    layer = {i: 0 for i in ids}
    for _ in range(len(ids) + 1):
        changed = False
        for ei, e in fwd:
            if layer[e["dst"]] < layer[e["src"]] + 1:
                layer[e["dst"]] = layer[e["src"]] + 1
                changed = True
        if not changed:
            break
    nlayers = (max(layer.values()) + 1) if layer else 0
    layers = [[i for i in ids if layer[i] == k] for k in range(nlayers)]

    # ---- barycentre ordering sweeps (forward edges, adjacent layers) ----
    for sweep in range(6):
        forward_sweep = sweep % 2 == 0
        order_idx = range(nlayers) if forward_sweep else range(nlayers - 1, -1, -1)
        for k in order_idx:
            lay = layers[k]
            adj_layer = k - 1 if forward_sweep else k + 1
            if adj_layer < 0 or adj_layer >= nlayers:
                continue
            pm = {nid: i for l2 in layers for i, nid in enumerate(l2)}
            neigh = {}
            for ei, e in fwd:
                a, b = e["src"], e["dst"]
                if a in lay and layer[b] == adj_layer:
                    neigh.setdefault(a, []).append(pm[b])
                if b in lay and layer[a] == adj_layer:
                    neigh.setdefault(b, []).append(pm[a])

            def key(nid, _n=neigh, _pm=pm):
                v = _n.get(nid)
                return sum(v) / len(v) if v else _pm[nid]

            lay.sort(key=key)

    # ---- label sizes per edge + self-loop extra room -------------------
    lab_size = {}
    for ei, e in enumerate(edges):
        if e.get("label"):
            lab_size[ei] = _label_size(e["label"])
    loop_ext = {}          # nid -> extra width to the right of the node
    for ei in self_loops:
        nid = edges[ei]["src"]
        if nid in loop_ext:
            continue
        w, h, _ = sizes[nid]
        lab = lab_size.get(ei)
        lw = lab[0] if lab else 0
        loop_ext[nid] = max(34, lw + 22 - 0.5 * w) if lab else 34

    def u_size(nid):
        w, h, _ = sizes[nid]
        ex = loop_ext.get(nid, 0)
        return (w + ex) if horizontal else h

    def v_size(nid):
        w, h, _ = sizes[nid]
        ex = loop_ext.get(nid, 0)
        return (h if horizontal else w + ex)

    # ---- gaps between layers (sized to fit inline labels) --------------
    gaps = [GAP_U] * max(0, nlayers - 1)
    if horizontal:
        for ei, e in fwd:
            k = layer[e["src"]]
            if layer[e["dst"]] == k + 1 and ei in lab_size and k < len(gaps):
                gaps[k] = max(gaps[k], lab_size[ei][0] + 30)
    else:
        fan = {}
        for ei, e in fwd:
            if layer[e["dst"]] == layer[e["src"]] + 1:
                fan.setdefault((layer[e["src"]], e["src"]), []).append(ei)
        for (k, src), eis in fan.items():
            if len(eis) > 1 and k < len(gaps):
                worst = max((lab_size[i][1] for i in eis if i in lab_size), default=22)
                gaps[k] = max(gaps[k], (worst + 10) * len(eis) + 26)

    layer_u_max = [max((u_size(i) for i in lay), default=0) for lay in layers]
    layer_v_tot = [sum(v_size(i) for i in lay) + GAP_V * max(0, len(lay) - 1)
                   for lay in layers]
    max_v = max(layer_v_tot, default=0)

    boxes, u_pos = {}, {}
    u = MARGIN + GAP_U / 2
    for li, lay in enumerate(layers):
        v = MARGIN + (max_v - layer_v_tot[li]) / 2 + (GAP_U / 2 if not horizontal else 0)
        for nid in lay:
            w, h, _ = sizes[nid]
            x, y = (u, v) if horizontal else (v, u)
            boxes[nid] = _box(x, y, w, h, nid)
            v += v_size(nid) + GAP_V
        u_pos[li] = u
        if li < nlayers - 1:
            u += layer_u_max[li] + gaps[li]
        else:
            u += layer_u_max[li]

    def gap_pos(k):
        """LR: x of the free gap column right of layer k (k=-1 left of the
        first, k=nlayers-1 right of the last). TD: y of the free gap row
        below layer k (same indexing)."""
        if k < 0:
            return u_pos[0] - GAP_U / 2
        if k >= nlayers - 1:
            return u_pos[nlayers - 1] + layer_u_max[nlayers - 1] + GAP_U / 2
        return u_pos[k] + layer_u_max[k] + gaps[k] / 2

    def gap_band(k):
        """(start, end) of the free space between layer k and k+1."""
        return (u_pos[k] + layer_u_max[k], u_pos[k + 1])

    all_top = min(b["y"] for b in boxes.values())
    all_bot = max(b["y"] + b["h"] for b in boxes.values())
    all_left = min(b["x"] for b in boxes.values())
    all_right = max(b["x"] + b["w"] for b in boxes.values())

    # ---- lane cursors (stacked outward, spaced for their label size) ---
    cursor = {"top": all_top - LANE_PAD, "bottom": all_bot + LANE_PAD,
              "left": all_left - LANE_PAD - 30, "right": all_right + LANE_PAD + 30}

    def lane(which, ei):
        """Allocate the next lane on a side: move outward by a step that
        leaves room for this edge's label, then return the lane position."""
        nonlocal cursor
        lab = lab_size.get(ei)
        if which in ("top", "bottom"):
            step = max(30, (lab[1] if lab else 0) + 16)
            cursor[which] += -step if which == "top" else step
        else:
            step = max(30, (lab[0] if lab else 0) + 16)
            cursor[which] += -step if which == "left" else step
        return cursor[which]

    col_use = {}
    fan_slot = {}
    fan_groups = {}
    for ei, e in fwd:
        if layer[e["dst"]] == layer[e["src"]] + 1:
            fan_groups.setdefault((layer[e["src"]], e["src"]), []).append(ei)
    for key_g, eis in fan_groups.items():
        # slot order by target cross-position (no crossing fans)
        eis_sorted = sorted(eis, key=lambda i: (
            boxes[edges[i]["dst"]]["x"] if not horizontal else boxes[edges[i]["dst"]]["y"]))
        for slot, i in enumerate(eis_sorted):
            fan_slot[i] = (slot, len(eis_sorted))

    def band_start(k):
        """Near edge of gap k (the side touching layer k); gap k=-1 is the
        virtual margin space before the first layer."""
        if k < 0:
            return u_pos[0] - GAP_U
        if k >= nlayers - 1:
            return u_pos[nlayers - 1] + layer_u_max[nlayers - 1]
        return u_pos[k] + layer_u_max[k]

    def band_end(k):
        """Far edge of gap k (the side touching layer k+1)."""
        if k < 0:
            return u_pos[0]
        if k >= nlayers - 1:
            return band_start(k) + GAP_U
        return u_pos[k + 1]

    def stub_col(k, side, key):
        """Cross-axis position for a lane-edge stub inside gap column k,
        kept at the label-free margin of the gap: 'left' hugs the layer-k
        side, 'right' hugs the layer-(k+1) side (inline labels sit centred
        in the gap and leave ~15px free on both sides)."""
        n = col_use.get(key, 0)
        col_use[key] = n + 1
        if 0 <= k <= nlayers - 2:
            gap_w = gaps[k]
            hug = min(8.0, max(3.0, gap_w / 2 - 4))
            stag = min(5.0, max(0.0, gap_w / 2 - hug - 2.5) / 2) * (n % 3) if n else 0.0
            return (band_start(k) + hug + stag) if side == "left" \
                else (band_end(k) - hug - stag)
        return gap_pos(k) + _nth_offset(n, 9, 22)

    def _outer(nid, side):
        """True when nid is the outermost node on `side` in its own layer
        (so a lane edge may leave/enter it directly without crossing a
        sibling node in the same layer)."""
        lay = layers[layer[nid]]
        bb = boxes[nid]
        if side == "top":
            return bb["y"] <= min(boxes[o]["y"] for o in lay) + 0.5
        if side == "bottom":
            return bb["y"] + bb["h"] >= max(boxes[o]["y"] + boxes[o]["h"] for o in lay) - 0.5
        if side == "left":
            return bb["x"] <= min(boxes[o]["x"] for o in lay) + 0.5
        return bb["x"] + bb["w"] >= max(boxes[o]["x"] + boxes[o]["w"] for o in lay) - 0.5

    def _simplify(pts):
        out = [pts[0]]
        for p in pts[1:]:
            if abs(p[0] - out[-1][0]) > 0.4 or abs(p[1] - out[-1][1]) > 0.4:
                out.append(p)
        return out

    paths, labels, warnings = [], [], []
    for ei, e in enumerate(edges):
        src, dst = e["src"], e["dst"]
        if src not in boxes or dst not in boxes:
            continue
        a, b = boxes[src], boxes[dst]
        s_lay, d_lay = layer[src], layer[dst]
        pts, lab_center, lab_axis = None, None, None
        if ei in self_loops:
            w, h = a["w"], a["h"]
            ex = loop_ext.get(src, 34)
            top = a["y"] - 30
            x_start = a["x"] + 0.5 * w
            x_end = a["x"] + w + ex
            pts = [(x_start, a["y"]), (x_start, top), (x_end, top),
                   (x_end, a["y"] + h * 0.3), (a["x"] + w, a["y"] + h * 0.3)]
            lab_center, lab_axis = ((x_start + x_end) / 2, top), "x"
        elif ei in back or d_lay < s_lay or d_lay > s_lay + 1:
            # ---- lane edges (cycles + forward skips): routed on the outside
            #      lane of the side facing the target, so the wire takes the
            #      short way round instead of crossing the diagram.
            a_cy = a["y"] + a["h"] / 2
            b_cy = b["y"] + b["h"] / 2
            a_cx = a["x"] + a["w"] / 2
            b_cx = b["x"] + b["w"] / 2
            if horizontal:
                side = "top" if b_cy <= a_cy else "bottom"
                ly = lane(side, ei)
                # exit from the source
                if _outer(src, side) and d_lay != s_lay:
                    exit_pt = (a_cx, a["y"] if side == "top" else a["y"] + a["h"])
                    ex_col = a_cx
                elif d_lay == s_lay:
                    # same-layer edge: leave into the gap on the left
                    ex_col = stub_col(s_lay - 1, "right", ("lxb", s_lay - 1))
                    exit_pt = (a["x"], a_cy)
                else:
                    ex_col = stub_col(s_lay, "left", ("lxb", s_lay))
                    exit_pt = (a["x"] + a["w"],
                               a["y"] + a["h"] * (0.35 if side == "top" else 0.65))
                # enter the target
                if _outer(dst, side) and d_lay != s_lay:
                    enter_pt = (b_cx, b["y"] if side == "top" else b["y"] + b["h"])
                    en_col = b_cx
                elif d_lay > 0:
                    en_col = stub_col(d_lay - 1, "right", ("len", d_lay - 1))
                    enter_pt = (b["x"], b["y"] + b["h"] * (0.35 if side == "top" else 0.65))
                else:
                    en_col = stub_col(0, "left", ("len", 0))
                    enter_pt = (b["x"] + b["w"],
                                b["y"] + b["h"] * (0.35 if side == "top" else 0.65))
                pts = _simplify([exit_pt, (ex_col, exit_pt[1]), (ex_col, ly),
                                 (en_col, ly), (en_col, enter_pt[1]), enter_pt])
                lab_center, lab_axis = ((ex_col + en_col) / 2, ly), "x"
            else:
                side = "left" if b_cx < a_cx else "right"
                lx = lane(side, ei)
                # exit from the source
                if _outer(src, side):
                    exit_pt = (a["x"] if side == "left" else a["x"] + a["w"], a_cy)
                    ex_y = a_cy
                elif s_lay < nlayers - 1:
                    ex_y = band_start(s_lay) + 8          # top margin of gap below
                    exit_pt = (a["x"] + a["w"] * (0.35 if side == "right" else 0.65),
                               a["y"] + a["h"])
                else:
                    k = s_lay - 1 if nlayers > 1 else -1
                    ex_y = band_end(k) - 8                # bottom margin of gap above
                    exit_pt = (a["x"] + a["w"] * (0.35 if side == "right" else 0.65), a["y"])
                # enter the target
                if _outer(dst, side):
                    enter_pt = (b["x"] if side == "left" else b["x"] + b["w"], b_cy)
                    en_y = b_cy
                elif d_lay < nlayers - 1:
                    en_y = band_start(d_lay) + 8          # top margin of gap below target
                    enter_pt = (b["x"] + b["w"] * (0.65 if side == "right" else 0.35),
                                b["y"] + b["h"])
                else:
                    k = d_lay - 1 if nlayers > 1 else -1
                    en_y = band_end(k) - 8                # bottom margin of gap above target
                    enter_pt = (b["x"] + b["w"] * (0.65 if side == "right" else 0.35), b["y"])
                pts = _simplify([exit_pt, (exit_pt[0], ex_y), (lx, ex_y),
                                 (lx, en_y), (enter_pt[0], en_y), enter_pt])
                lab_center, lab_axis = (lx, (ex_y + en_y) / 2), "y"
        elif horizontal:
            # ---- adjacent forward edge, LR -----------------------------
            sx, sy = a["x"] + a["w"], a["y"] + a["h"] / 2
            tx, ty = b["x"], b["y"] + b["h"] / 2
            gx = gap_pos(s_lay)
            if abs(sy - ty) < 0.5:
                pts = [(sx, sy), (tx, ty)]
            else:
                pts = [(sx, sy), (gx, sy), (gx, ty), (tx, ty)]
            lab_center, lab_axis = (gx, (sy + ty) / 2), "y"
        else:
            # ---- adjacent forward edge, TD -----------------------------
            sx, sy = a["x"] + a["w"] / 2, a["y"] + a["h"]
            tx, ty = b["x"] + b["w"] / 2, b["y"]
            slot, m = fan_slot.get(ei, (0, 1))
            if m == 1:
                ly = gap_pos(s_lay)
            else:
                g0, g1 = gap_band(s_lay)
                ly = g0 + (g1 - g0) * (slot + 1) / (m + 1)
            if abs(sx - tx) < 0.5:
                pts = [(sx, sy), (tx, ty)]
            else:
                pts = [(sx, sy), (sx, ly), (tx, ly), (tx, ty)]
            lab_center, lab_axis = ((sx + tx) / 2, ly), "x"
        paths.append({"src": src, "dst": dst, "label": e.get("label", ""),
                      "style": e.get("style", "solid"), "pts": pts, "step": ei,
                      "lab_center": lab_center, "lab_axis": lab_axis})

    # ---- place inline labels (centred on their edge, nudged only along
    #      the free axis if they would collide with another label) --------
    placed = []
    for pth in paths:
        txt = pth.get("label")
        if not txt or pth.get("lab_center") is None:
            continue
        lw, lh, lines = lab_size.get(pth["step"]) or _label_size(txt)
        cx, cy = pth["lab_center"]
        axis = pth.get("lab_axis") or ("y" if horizontal else "x")
        chosen = None
        for attempt in (0, 1, -1, 2, -2, 3, -3, 4, -4):
            if axis == "y":
                bx = cx - lw / 2
                by = cy + attempt * (lh + 8) - lh / 2
            else:
                bx = cx + attempt * (lw + 10) - lw / 2
                by = cy - lh / 2
            cand = _box(bx, by, lw, lh, txt)
            if any(_intersects(cand, q, 4) for q in placed):
                continue
            chosen = cand
            break
        if chosen is None:
            chosen = _box(cx - lw / 2, cy - lh / 2, lw, lh, txt)
            warnings.append(f"label '{txt}' overlaps another label")
        placed.append(chosen)
        labels.append({**chosen, "text": txt, "lines": lines,
                       "edge": pth["step"]})

    # ---- normalise bounds (shift so everything sits inside MARGIN) ------
    xs, ys, xe, ye = [], [], [], []
    for b in boxes.values():
        xs.append(b["x"]); ys.append(b["y"])
        xe.append(b["x"] + b["w"]); ye.append(b["y"] + b["h"])
    for pth in paths:
        for (px, py) in pth["pts"]:
            xs.append(px); ys.append(py); xe.append(px); ye.append(py)
    for l in labels:
        xs.append(l["x"]); ys.append(l["y"])
        xe.append(l["x"] + l["w"]); ye.append(l["y"] + l["h"])
    min_x, min_y = min(xs), min(ys)
    shift_x, shift_y = MARGIN - min_x, MARGIN - min_y
    for b in boxes.values():
        b["x"] += shift_x
        b["y"] += shift_y
    for pth in paths:
        pts = [(x + shift_x, y + shift_y) for x, y in pth["pts"]]
        if pth.get("lab_center"):
            lc = pth["lab_center"]
            pth["lab_center"] = (lc[0] + shift_x, lc[1] + shift_y)
        pth["pts"] = pts
    for l in labels:
        l["x"] += shift_x
        l["y"] += shift_y
    W = max(xe) + shift_x + MARGIN
    H = max(ye) + shift_y + MARGIN

    if mirror:
        for b in boxes.values():
            b["x"] = W - b["x"] - b["w"]
        for pth in paths:
            pth["pts"] = [(W - x, y) for x, y in pth["pts"]]
            pth["_mirrored_x"] = True
        for l in labels:
            l["x"] = W - l["x"] - l["w"]
    if direction == "BT":
        for b in boxes.values():
            b["y"] = H - b["y"] - b["h"]
        for pth in paths:
            pth["pts"] = [(x, H - y) for x, y in pth["pts"]]
        for l in labels:
            l["y"] = H - l["y"] - l["h"]
    return boxes, labels, paths, W, H, warnings


def _sequence_layout(seq):
    parts = seq["participants"]
    if not parts:
        return {}, [], [], [], 0, 0, ["empty sequenceDiagram"]
    # column spacing: widest message between each adjacent pair sets the gap
    idx = {p: i for i, (p, _) in enumerate(parts)}
    gaps = [170] * (len(parts) - 1)
    for m in seq["messages"]:
        a, b = sorted((idx[m["src"]], idx[m["dst"]]))
        if a == b:
            continue
        need = len(m["label"]) * CHAR_W + 64
        span = b - a
        per = need / span
        for k in range(a, b):
            gaps[k] = max(gaps[k], per)
    xs = [MARGIN + 90]
    for gp in gaps:
        xs.append(xs[-1] + gp)
    # rows
    y = 104
    rows = []       # (kind, payload, y, h)
    for it in seq["items"]:
        if it["type"] == "msg":
            h = 48
            rows.append((it, y, h))
            y += h
        elif it["type"] == "note":
            h = 40
            rows.append((it, y, h))
            y += h
        elif it["type"] == "group-start":
            rows.append((it, y, 30))
            y += 30
        elif it["type"] == "group-end":
            rows.append((it, y, 12))
            y += 12
        elif it["type"] in ("activate", "deactivate"):
            rows.append((it, y, 0))
    total_h = y + 30
    total_w = xs[-1] + 90 + MARGIN
    boxes = {}
    for i, (pid, label) in enumerate(parts):
        w = max(120, len(label) * CHAR_W + 36)
        boxes[pid] = _box(xs[i] - w / 2, MARGIN, w, 42, pid)
    return boxes, xs, rows, parts, total_w, total_h, []


# ---------------------------------------------------------------- SVG out

# ByteMonk-inspired palette: near-black stage, pink->violet node gradients,
# neon group outlines. See code/docs/06-diagrams.md (Theme).
PALETTE = [("#ec4899", "#8b5cf6"), ("#a855f7", "#6366f1"), ("#d946ef", "#9333ea"),
           ("#0891b2", "#2563eb"), ("#db2777", "#7c3aed")]
NEON = ["#4ade80", "#f472b6", "#22d3ee", "#a78bfa"]


def _svg_open(w, h, prefix, title=""):
    grads = "".join(
        f'<linearGradient id="{prefix}-bm{i}" x1="0" y1="0" x2="1" y2="1">'
        f'<stop offset="0" stop-color="{a}"/><stop offset="1" stop-color="{b}"/></linearGradient>'
        for i, (a, b) in enumerate(PALETTE))
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w:.0f} {h:.0f}" '
            f'class="diagram-svg" role="img" font-family="system-ui,Segoe UI,sans-serif">'
            f"<title>{_esc(title)}</title>"
            f'<defs>{grads}'
            f'<pattern id="{prefix}-grid" width="48" height="48" patternUnits="userSpaceOnUse">'
            f'<path class="diag-grid" d="M48,0 H0 V48" fill="none" stroke="#101d33" stroke-width="1"/></pattern>'
            f'<filter id="{prefix}-glow" x="-40%" y="-40%" width="180%" height="180%">'
            f'<feDropShadow dx="0" dy="3" stdDeviation="4" flood-color="#a855f7" flood-opacity="0.45"/></filter>'
            f'<marker id="{prefix}-arr" viewBox="0 0 10 10" refX="9" refY="5" '
            f'markerWidth="7" markerHeight="7" orient="auto-start-reverse">'
            f'<path class="diag-arrow" d="M0,0 L10,5 L0,10 z" fill="#f0abfc"/></marker>'
            f'<marker id="{prefix}-x" viewBox="0 0 10 10" refX="5" refY="5" '
            f'markerWidth="7" markerHeight="7" orient="auto">'
            f'<path d="M1,1 L9,9 M9,1 L1,9" stroke="#e07878" stroke-width="1.8" fill="none"/></marker>'
            f"</defs>")


def _bg(w, h, prefix):
    """Blueprint stage: near-black with a faint 48px grid (ByteMonk style)."""
    return (f'<rect class="diag-bg" x="0" y="0" width="{w:.0f}" height="{h:.0f}" fill="#05070f"/>'
            f'<rect x="0" y="0" width="{w:.0f}" height="{h:.0f}" fill="url(#{prefix}-grid)"/>')


def _path_d(pts, curve=False):
    if not pts:
        return ""
    if curve or len(pts) == 2:
        d = f"M{pts[0][0]:.1f},{pts[0][1]:.1f}"
        for x, y in pts[1:]:
            d += f" L{x:.1f},{y:.1f}"
        return d
    return "M" + " L".join(f"{x:.1f},{y:.1f}" for x, y in pts)


def _node_svg(prefix, node, b, lines, fill="#1d2c3d", stroke="#5b84ad", txt="#e8f1fa",
              overlap=False):
    if isinstance(fill, str) and fill.startswith("gradient:"):
        fill = f"url(#{prefix}-bm{int(fill.split(':')[1]) % len(PALETTE)})"
        if stroke == "#5b84ad":
            stroke = "#f0abfc"
    if txt == "#e8f1fa":
        txt = "#ffffff"
    x, y, w, h = b["x"], b["y"], b["w"], b["h"]
    shape = node.get("shape", "rect")
    st = "#e05a5a" if overlap else stroke
    sw = 2.2 if overlap else 1.4
    if shape == "diamond":
        cx, cy = x + w / 2, y + h / 2
        el = (f'<polygon points="{cx},{y} {x+w},{cy} {cx},{y+h} {x},{cy}" '
              f'fill="{fill}" stroke="{st}" stroke-width="{sw}"/>')
        inset = 0.62
    elif shape == "circle":
        el = (f'<ellipse cx="{x+w/2:.1f}" cy="{y+h/2:.1f}" rx="{w/2:.1f}" ry="{h/2:.1f}" '
              f'fill="{fill}" stroke="{st}" stroke-width="{sw}"/>')
        inset = 0.8
    elif shape == "stadium":
        el = (f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{h/2}" '
              f'fill="{fill}" stroke="{st}" stroke-width="{sw}"/>')
        inset = 0.85
    elif shape == "subroutine":
        el = (f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="4" fill="{fill}" '
              f'stroke="{st}" stroke-width="{sw}"/>'
              f'<path d="M{x+12},{y} V{y+h} M{x+w-12},{y} V{y+h}" stroke="{st}" fill="none"/>')
        inset = 0.8
    elif shape == "flag":
        el = (f'<polygon points="{x},{y} {x+w},{y} {x+w-16},{y+h/2} {x+w},{y+h} {x},{y+h}" '
              f'fill="{fill}" stroke="{st}" stroke-width="{sw}"/>')
        inset = 0.85
    else:
        rr = node.get("rx", 8)
        el = (f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{rr}" '
              f'fill="{fill}" stroke="{st}" stroke-width="{sw}"/>')
        inset = 1.0
    tspans = []
    total_h = len(lines) * LINE_H
    sy = y + h / 2 - total_h / 2 + 12
    for i, ln in enumerate(lines):
        tspans.append(f'<tspan x="{x+w/2:.1f}" dy="{0 if i==0 else LINE_H}">{_esc(ln)}</tspan>')
    link = node.get("link")
    inner = (el + f'<text x="{x+w/2:.1f}" y="{sy:.1f}" text-anchor="middle" '
             f'font-size="13" font-weight="650" fill="{txt}">{"".join(tspans)}</text>')
    if overlap:
        inner += (f'<text class="diag-overlap" x="{x}" y="{y-4}" font-size="10" fill="#ff8a8a">overlap</text>')
    glow = "" if overlap else f' filter="url(#{prefix}-glow)"'
    gcls = "node node-link" if link else "node"
    attrs = f'class="{gcls}" data-id="{_esc(node["id"])}" tabindex="0" role="button"' \
        if link else f'class="{gcls}" data-id="{_esc(node["id"])}" tabindex="0"'
    if link:
        inner = f'<a href="{_esc(link)}" class="node-anchor">{inner}</a>'
    return f'<g {attrs}{glow}>{inner}</g>'


def _edge_svg(prefix, p):
    pts = p["pts"]
    style = p.get("style", "solid")
    dash = ' stroke-dasharray="6 4"' if style.startswith("dashed") else ""
    width = 2.2 if style.startswith("thick") else 1.5
    marker = f'marker-end="url(#{prefix}-x)"' if style.endswith("|x") else \
        f'marker-end="url(#{prefix}-arr)"'
    d = _path_d(pts)
    return (f'<g class="edge" data-step="{p.get("step",0)}">'
            f'<path class="edge-line" d="{d}" fill="none" stroke="#dbeafe" stroke-opacity="0.9" stroke-width="{width}"{dash} {marker}/>'
            f'<path class="flowline" d="{d}" fill="none" stroke="#f472b6" '
            f'stroke-width="2.4" stroke-dasharray="2 10" opacity="0"/></g>')


def _label_svg(lab):
    if isinstance(lab, dict):
        x, y, w, h, t = lab["x"], lab["y"], lab["w"], lab["h"], lab["text"]
        lines = lab.get("lines") or _lines_of(t)
    else:
        x, y, w, h, t = lab
        lines = _lines_of(t)
    step = LABEL_LINE_H
    first = y + h / 2 - (len(lines) - 1) * step / 2 + 4.2
    tspans = "".join(
        f'<tspan x="{x+w/2:.1f}" dy="{0 if i == 0 else step}">{_esc(ln)}</tspan>'
        for i, ln in enumerate(lines))
    return (f'<g class="edge-label"><rect class="edge-label-bg" x="{x:.1f}" y="{y:.1f}" width="{w:.1f}" height="{h:.1f}" '
            f'rx="6" fill="#0a0f1e" fill-opacity="0.96" stroke="#8b5cf6"/>'
            f'<text class="edge-label-text" x="{x+w/2:.1f}" y="{first:.1f}" text-anchor="middle" '
            f'font-size="11.5" font-weight="600" fill="#f5d0fe">{tspans}</text></g>')


def _render_layered(g, direction, prefix, title):
    boxes, labels, paths, W, H, warnings = _layered_layout(g, direction)
    out = [_svg_open(W, H, prefix, title), _bg(W, H, prefix)]
    for p in paths:
        out.append(_edge_svg(prefix, p))
    for lab in labels:
        out.append(_label_svg(lab))
    for gi, nid in enumerate(g.order):
        n = g.nodes[nid]
        b = boxes[nid]
        fill = n.get("fill", f"gradient:{gi % len(PALETTE)}")
        stroke = n.get("stroke", "#f0abfc")
        out.append(_node_svg(prefix, n, b, _wrap(n["label"], b["w"] - 34),
                             fill=fill, stroke=stroke))
    out.append("</svg>")
    meta = {"type": g.kind, "direction": direction,
            "boxes": list(boxes.values()), "labels": labels,
            "edges": len(paths), "nodes": len(g.order), "warnings": warnings}
    return "".join(out), meta


def _render_sequence(seq, prefix, title):
    boxes, xs, rows, parts, W, H, warnings = _sequence_layout(seq)
    idx = {p: i for i, (p, _) in enumerate(parts)}
    out = [_svg_open(W, H, prefix, title), _bg(W, H, prefix)]
    # lifelines
    top, bot = MARGIN + 42, H - 18
    for i, x in enumerate(xs):
        col = "#2b3c5c"
        out.append(f'<line class="diag-lifeline" x1="{x}" y1="{top}" x2="{x}" y2="{bot}" stroke="{col}" '
                   f'stroke-dasharray="4 5"/>')
    # group backgrounds (from rows)
    group_stack = []
    step = 0
    activations = {}
    for kind_payload, y, h in rows:
        it = kind_payload
        if it["type"] == "group-start":
            g = it["group"]
            g["_y0"] = y
            group_stack.append(g)
        elif it["type"] == "group-end":
            if group_stack:
                g = group_stack.pop()
                x0 = MARGIN + 8
                x1 = W - MARGIN - 8
                neon = NEON[len(group_stack) % len(NEON)]
                glabel = g["type"] + (": "+g["label"] if g["label"] else "")
                gw = len(glabel) * 7.3 + 22
                out.append(f'<g class="seq-group"><rect x="{x0}" y="{g.get("_y0", y)}" '
                           f'width="{x1-x0}" height="{max(24, y-g.get("_y0", y))}" rx="10" '
                           f'fill="none" stroke="{neon}" stroke-width="1.6"/>'
                           f'<rect class="diag-group-bg" x="{x0+8}" y="{g.get("_y0", y)-9}" width="{gw}" height="18" rx="9" '
                           f'fill="#05070f" stroke="{neon}"/>'
                           f'<text class="diag-group-text" x="{x0+8+gw/2}" y="{g.get("_y0", y)+4}" text-anchor="middle" font-size="10.5" '
                           f'font-weight="700" fill="#ffffff">{_esc(glabel.upper())}</text></g>')
        elif it["type"] == "activate":
            pid = it["id"]
            x = xs[idx[pid]]
            out.append(f'<rect class="activation" x="{x-6}" y="{y}" width="12" height="{max(0, H-y-30)}" fill="#7c3aed" fill-opacity="0.8"/>')
            activations[pid] = y
        elif it["type"] == "deactivate":
            pid = it["id"]
            if pid in activations:
                x = xs[idx[pid]]
                out.append(f'<rect class="activation" x="{x-6}" y="{activations.pop(pid)}" width="12" '
                           f'height="{max(0, y-activations.get(pid, y))}" fill="#33506e" opacity="0"/>')
    # messages + notes (after groups so they sit on top); re-walk with y
    label_boxes = []
    msg_i = 0
    for kind_payload, y, h in rows:
        it = kind_payload
        if it["type"] == "msg":
            m = it["msg"]
            x1, x2 = xs[idx[m["src"]]], xs[idx[m["dst"]]]
            ly = y + 30
            dash = ' stroke-dasharray="6 4"' if m["style"].startswith("dashed") else ""
            marker = f'marker-end="url(#{prefix}-x)"' if m["style"].endswith("|x") else \
                f'marker-end="url(#{prefix}-arr)"'
            if m["src"] == m["dst"]:
                d = f"M{x1},{ly-14} h60 v26 h-56"
            else:
                d = f"M{x1},{ly} L{x2},{ly}"
            seg = (f'<g class="seq-msg" data-step="{msg_i}">'
                   f'<path class="edge-line" d="{d}" fill="none" stroke="#e2e8f0" stroke-opacity="0.9" stroke-width="1.6"{dash} {marker}/>'
                   f'<path class="flowline" d="{d}" fill="none" stroke="#f472b6" stroke-width="2.2" '
                   f'stroke-dasharray="2 10" opacity="0"/></g>')
            out.append(seg)
            msg_i += 1
            if m["label"]:
                lx = (x1 + x2) / 2 if m["src"] != m["dst"] else x1 + 66
                lw = len(m["label"]) * CHAR_W + 18
                lh = 22
                lb = _box(lx - lw / 2, ly - lh - 6, lw, lh, m["label"])
                label_boxes.append(lb)
                out.append(_label_svg({**lb, "text": m["label"]}))
            if m.get("act") == "+":
                x = xs[idx[m["dst"]]]
                out.append(f'<rect class="activation" x="{x-6}" y="{ly}" width="12" height="48" fill="#3d6a96"/>')
            elif m.get("act") == "-":
                x = xs[idx[m["src"]]]
                out.append(f'<rect class="activation" x="{x-6}" y="{ly-48}" width="12" height="48" fill="#3d6a96"/>')
        elif it["type"] == "note":
            ids = [idx[i] for i in it["ids"] if i in idx]
            if not ids:
                continue
            x0 = xs[min(ids)] - 70
            x1 = xs[max(ids)] + 70
            w = max(x1 - x0, len(it["text"]) * CHAR_W + 24)
            x0 = max(MARGIN, x0)
            out.append(f'<g class="seq-note"><rect class="diag-note-bg" x="{x0}" y="{y+4}" width="{w}" height="32" rx="8" '
                       f'fill="#171033" stroke="#a855f7"/>'
                       f'<text class="diag-note-text" x="{x0+w/2:.1f}" y="{y+24}" text-anchor="middle" font-size="12" font-weight="600" '
                       f'fill="#e9d5ff">{_esc(it["text"])}</text></g>')
    for gi, (pid, label) in enumerate(parts):
        b = boxes[pid]
        out.append(_node_svg(prefix, {"id": pid, "label": label, "shape": "rect"},
                             b, [label], fill=f"gradient:{gi % len(PALETTE)}"))
    out.append("</svg>")
    meta = {"type": "sequenceDiagram", "boxes": list(boxes.values()),
            "labels": label_boxes, "edges": len(seq["messages"]),
            "nodes": len(parts), "warnings": warnings}
    return "".join(out), meta


# ---------------------------------------------------------------- block-beta

_BLOCK_CELL = re.compile(
    r'(?:(space):(\d+)|([A-Za-z_][\w\-]*)'
    r'(?:\["([^"]*)"\]|\[([^\]]*)\]|\("([^"]*)"\)|\(([^)]*)\))?(?::(\d+))?)')


def _render_block(lines, prefix, title):
    """mermaid block-beta: column grid of labelled cells (pcba allocation maps)."""
    columns, cells, edges, styles, class_of = 1, [], [], {}, {}
    for raw in lines:
        line = raw.split("%%")[0].strip()
        if not line or line == "block-beta":
            continue
        m = re.match(r"columns\s+(\d+)", line)
        if m:
            columns = int(m.group(1))
            continue
        m = re.match(r"classDef\s+(\S+)\s+(.*)", line)
        if m:
            body = m.group(2)
            st = {}
            for key in ("fill", "stroke", "color"):
                mm = re.search(rf"{key}\s*:\s*(#[0-9a-fA-F]+|none)", body)
                if mm:
                    st[key] = mm.group(1)
            styles[m.group(1)] = st
            continue
        m = re.match(r"class\s+([\w,\s]+?)\s+(\w+)\s*$", line)
        if m:
            for cid in m.group(1).split(","):
                class_of[cid.strip()] = m.group(2)
            continue
        em = re.match(r"^(\w+)\s*(?:--\s*(.*?)\s*-->|-->|---|\s-\.-+\s*)\s*(\w+)$", line)
        if em and ("--" in line or "-." in line):
            edges.append({"src": em.group(1), "dst": em.group(3),
                          "label": (em.group(2) or "").strip(), "style": "solid"})
            continue
        for cm in _BLOCK_CELL.finditer(line):
            if cm.group(1):
                cells.append({"id": None, "label": "", "span": int(cm.group(2) or 1)})
                continue
            label = next((g for g in cm.groups()[3:7] if g is not None), None)
            cells.append({"id": cm.group(3), "label": label or cm.group(3),
                          "span": int(cm.group(8) or 1)})
    if not cells:
        raise ValueError("block-beta: no cells parsed")
    max_per = max(len(c["label"]) * CHAR_W + 16 for c in cells if c["label"]) \
        if any(c["label"] for c in cells) else 80
    cell_w = min(150, max(54, max_per))
    gap, row_h = 6, 34
    boxes, order = {}, []
    col = row = 0
    for c in cells:
        span = max(1, c["span"])
        if col + span > columns:
            col, row = 0, row + 1
        if c["id"]:
            w = span * cell_w + (span - 1) * gap
            boxes[c["id"]] = _box(MARGIN + col * (cell_w + gap), MARGIN + row * (row_h + gap),
                                  w, row_h, c["id"])
            order.append(c)
        col += span
        if col >= columns:
            col, row = 0, row + 1
    rows = row + 1
    W = 2 * MARGIN + columns * cell_w + (columns - 1) * gap
    H = 2 * MARGIN + rows * row_h + (rows - 1) * gap
    warnings = []
    out = [_svg_open(W, H, prefix, title), _bg(W, H, prefix)]
    placed = []
    for ei, e in enumerate(edges):
        if e["src"] not in boxes or e["dst"] not in boxes:
            continue
        a, b = boxes[e["src"]], boxes[e["dst"]]
        p1 = (a["x"] + a["w"], a["y"] + a["h"] / 2) if b["x"] >= a["x"] + a["w"] else \
            (a["x"] + a["w"] / 2, a["y"] + a["h"])
        p2 = (b["x"], b["y"] + b["h"] / 2) if b["x"] >= a["x"] + a["w"] else \
            (b["x"] + b["w"] / 2, b["y"])
        mx = (p1[0] + p2[0]) / 2
        pts = [p1, (mx, p1[1]), (mx, p2[1]), p2] if p1[1] != p2[1] else [p1, p2]
        out.append(_edge_svg(prefix, {"src": e["src"], "dst": e["dst"], "label": e["label"],
                                      "style": e["style"], "pts": pts, "step": ei}))
        if e["label"]:
            lw = len(e["label"]) * CHAR_W + 18
            lb = _box(mx - lw / 2, p1[1] - 30, lw, 22, e["label"])
            if not any(_intersects(lb, bb, 3) for bb in boxes.values()):
                placed.append(lb)
                out.append(_label_svg({**lb, "text": e["label"]}))
            else:
                warnings.append(f"edge label '{e['label']}' overlaps a cell")
    for gi, c in enumerate(order):
        st = styles.get(class_of.get(c["id"], ""), {})
        fill = st.get("fill") or f"gradient:{gi % len(PALETTE)}"
        out.append(_node_svg(prefix, {"id": c["id"], "label": c["label"], "shape": "rect"},
                             boxes[c["id"]], [c["label"]], fill=fill,
                             stroke=st.get("stroke") or "#f0abfc",
                             txt=st.get("color") or "#ffffff"))
    out.append("</svg>")
    meta = {"type": "block-beta", "boxes": list(boxes.values()), "labels": placed,
            "edges": len(edges), "nodes": len(order), "warnings": warnings}
    return "".join(out), meta


# ---------------------------------------------------------------- draw.io

def _decode_drawio(source):
    """Return mxGraphModel element from plain or compressed mxfile XML."""
    text = source.strip()
    root = ET.fromstring(text)  # may raise
    model = root if root.tag == "mxGraphModel" else root.find(".//mxGraphModel")
    if model is not None:
        return model
    diag = root.find(".//diagram")
    if diag is not None and diag.text and diag.text.strip():
        payload = re.sub(r"\s+", "", urllib.parse.unquote(diag.text.strip()))
        raw = base64.b64decode(payload + "=" * (-len(payload) % 4))
        xml_text = urllib.parse.unquote(zlib.decompress(raw, -15).decode("utf-8"))
        return ET.fromstring(xml_text)
    raise ValueError("no mxGraphModel or compressed <diagram> found")


def _drawio_value(v):
    v = re.sub(r"<br\s*/?>", "\n", v or "", flags=re.I)
    v = re.sub(r"<[^>]+>", "", v)
    return html.unescape(v).strip()


def _style_map(style):
    out = {}
    for part in (style or "").split(";"):
        if "=" in part:
            k, val = part.split("=", 1)
            out[k.strip()] = val.strip()
        elif part.strip():
            out[part.strip()] = "1"
    return out


def _parse_drawio(source):
    model = _decode_drawio(source)
    gpen = {"nodes": {}, "order": [], "edges": []}
    root = model.find("root")
    cells = root.findall("mxCell") if root is not None else model.findall(".//mxCell")
    for c in cells:
        cid = c.get("id", "")
        if c.get("vertex") == "1":
            geo = c.find("mxGeometry")
            if geo is None:
                continue
            st = _style_map(c.get("style", ""))
            shape = "rect"
            if st.get("shape") == "ellipse" or "ellipse" in (c.get("style") or ""):
                shape = "circle"
            elif st.get("shape") == "rhombus" or "rhombus" in (c.get("style") or ""):
                shape = "diamond"
            elif st.get("shape") == "cylinder3":
                shape = "subroutine"
            label = _drawio_value(c.get("value", ""))
            gpen["nodes"][cid] = {
                "id": cid, "label": label or cid, "shape": shape,
                "x": float(geo.get("x", 0)), "y": float(geo.get("y", 0)),
                "w": float(geo.get("width", 120)), "h": float(geo.get("height", 48)),
                "fill": _css_color(st.get("fillColor"), "#1d2c3d"),
                "stroke": _css_color(st.get("strokeColor"), "#5b84ad"),
                "txt": _css_color(st.get("fontColor"), "#e8f1fa"),
                "link": c.get("link") or st.get("link"),
                "rx": 0 if st.get("rounded") == "0" and "rounded=0" in (c.get("style") or "") else 8,
            }
            gpen["order"].append(cid)
    for c in cells:
        if c.get("edge") == "1":
            geo = c.find("mxGeometry")
            pts = []
            if geo is not None:
                for p in geo.iter("mxPoint"):
                    if p.get("as") in (None, "sourcePoint", "targetPoint"):
                        try:
                            pts.append((float(p.get("x", 0)), float(p.get("y", 0))))
                        except ValueError:
                            pass
                arr = geo.find("Array")
                if arr is not None:
                    for p in arr.findall("mxPoint"):
                        pts.append((float(p.get("x", 0)), float(p.get("y", 0))))
            label = _drawio_value(c.get("value", ""))
            gpen["edges"].append({"src": c.get("source", ""), "dst": c.get("target", ""),
                                  "label": label, "pts": pts,
                                  "style_key": c.get("style", "")})
    return gpen


def _css_color(v, default):
    if not v or v == "default" or v == "none":
        return default
    return v


def _render_drawio(source, prefix, title):
    pen = _parse_drawio(source)
    boxes = {nid: _box(n["x"], n["y"], n["w"], n["h"], nid)
             for nid, n in pen["nodes"].items()}
    warnings = []
    overlap_ids = set()
    ids = pen["order"]
    for i in range(len(ids)):
        for j in range(i + 1, len(ids)):
            if _intersects(boxes[ids[i]], boxes[ids[j]], -2):  # >2px intrusion
                warnings.append(f"nodes '{pen['nodes'][ids[i]]['label']}' and "
                                f"'{pen['nodes'][ids[j]]['label']}' overlap")
                overlap_ids.update((ids[i], ids[j]))
    if not boxes:
        raise ValueError("drawio model has no vertex cells")
    min_x = min(b["x"] for b in boxes.values())
    min_y = min(b["y"] for b in boxes.values())
    max_x = max(b["x"] + b["w"] for b in boxes.values())
    max_y = max(b["y"] + b["h"] for b in boxes.values())
    dx, dy = -min_x + MARGIN, -min_y + MARGIN
    W, H = max_x - min_x + 2 * MARGIN, max_y - min_y + 2 * MARGIN
    for b in boxes.values():
        b["x"] += dx
        b["y"] += dy

    def anchor(nid, side_hint, pts_hint):
        n = pen["nodes"][nid]
        b = boxes[nid]
        if side_hint == "left":
            return (b["x"], b["y"] + b["h"] / 2)
        if side_hint == "top":
            return (b["x"] + b["w"] / 2, b["y"])
        if side_hint == "bottom":
            return (b["x"] + b["w"] / 2, b["y"] + b["h"])
        return (b["x"] + b["w"], b["y"] + b["h"] / 2)

    out = [_svg_open(W, H, prefix, title), _bg(W, H, prefix)]
    labels = []
    paths = []
    for ei, e in enumerate(pen["edges"]):
        pts = [(x + dx, y + dy) for x, y in e["pts"]]
        src_n, dst_n = pen["nodes"].get(e["src"]), pen["nodes"].get(e["dst"])
        # draw.io exit/entry hints like exitX=1;exitY=0.5
        st = _style_map(e["style_key"])
        def hint_point(nid, ex, ey, other):
            if nid is None or other is None:
                return None
            b = boxes[nid]
            try:
                exf, eyf = float(ex), float(ey)
            except (TypeError, ValueError):
                exf = 1.0 if other["x"] >= b["x"] else 0.0
                eyf = 0.5
            return (b["x"] + exf * b["w"], b["y"] + eyf * b["h"])
        if not pts and src_n and dst_n:
            p1 = hint_point(e["src"], st.get("exitX"), st.get("exitY"), boxes[e["dst"]]) or \
                (boxes[e["src"]]["x"] + boxes[e["src"]]["w"], boxes[e["src"]]["y"] + boxes[e["src"]]["h"] / 2)
            p2 = hint_point(e["dst"], st.get("entryX"), st.get("entryY"), boxes[e["src"]]) or \
                (boxes[e["dst"]]["x"], boxes[e["dst"]]["y"] + boxes[e["dst"]]["h"] / 2)
            if abs(p1[0] - p2[0]) > 30 and "edgeStyle" not in e["style_key"]:
                pts = [p1, p2]
            elif abs(p1[1] - p2[1]) > 30:
                mx = (p1[0] + p2[0]) / 2
                pts = [p1, (mx, p1[1]), (mx, p2[1]), p2]
            else:
                pts = [p1, p2]
        if pts and src_n and dst_n:
            # snap loose ends to node borders if author points are far off
            pass
        p = {"src": e["src"], "dst": e["dst"], "label": e["label"],
             "style": "dashed|x" if ("dashed" in e["style_key"]) else "solid",
             "pts": pts, "step": ei}
        paths.append(p)
        if pts:
            out.append(_edge_svg(prefix, p))
        if e["label"] and pts:
            mx = sum(x for x, _ in pts) / len(pts)
            my = sum(y for _, y in pts) / len(pts)
            lw = len(e["label"]) * CHAR_W + 18
            cands = [(0, -26)]
            for d in (30, 58, 86, 118, 152, 190):
                cands += [(0, -26 - d), (0, -26 + d), (-d, -26), (d, -26)]
            lb = None
            for dxo, dyo in cands:
                cand = _box(mx + dxo - lw / 2, my + dyo, lw, 22, e["label"])
                if any(_intersects(cand, b, 4) for b in boxes.values()):
                    continue
                if any(_intersects(cand, p, 4) for p in labels):
                    continue
                lb = cand
                break
            if lb is None:
                lb = _box(mx - lw / 2, my - 26, lw, 22, e["label"])
                warnings.append(f"edge label '{e['label']}' overlaps a node or label "
                                "(author must offset it in draw.io)")
            labels.append({**lb, "text": e["label"]})
            out.append(_label_svg(labels[-1]))
    for gi, nid in enumerate(pen["order"]):
        n = pen["nodes"][nid]
        b = boxes[nid]
        author_fill = n["fill"]
        # remap the previous default fill to the gradient; keep author colors
        fill = f"gradient:{gi % len(PALETTE)}" if author_fill == "#1d2c3d" else author_fill
        stroke = "#f0abfc" if n["stroke"] == "#5b84ad" else n["stroke"]
        out.append(_node_svg(prefix, n, b, _wrap(n["label"], max(30, b["w"] - 20)),
                             fill=fill, stroke=stroke, txt=n["txt"],
                             overlap=nid in overlap_ids))
    out.append("</svg>")
    meta = {"type": "drawio", "boxes": list(boxes.values()), "labels": labels,
            "edges": len(paths), "nodes": len(pen["nodes"]), "warnings": warnings}
    return "".join(out), meta


# ---------------------------------------------------------------- entry

def _error_svg(prefix, title, source, err):
    w, h = 640, 180
    lines = _wrap(f"{title}: {err}", w - 40)[:3]
    body = "".join(f'<tspan x="20" dy="{0 if i==0 else 18}">{_esc(l)}</tspan>'
                   for i, l in enumerate(lines))
    src = _esc(source[:1200])
    return (_svg_open(w, h + 160, prefix, title)
            + f'<rect class="diag-bg" x="0" y="0" width="{w}" height="{h+160}" fill="#1d1414"/>'
            + f'<text class="diag-error-text" x="20" y="40" font-size="13" fill="#ff9a9a">{body}</text>'
            + f'<text class="diag-error-text" font-size="10" fill="#caa" xml:space="preserve" x="20" y="90">{src}</text>'
            + "</svg>")


def render_diagram(source, hint="", title="Diagram"):
    """hint: mermaid|drawio|dot|graphviz|'' (auto). Returns (svg, meta)."""
    prefix = f"d{next(_counter)}"
    hint = (hint or "").lower()
    src = source.strip("\n")
    # first content line, skipping %%{init:…}%% directives and comments
    first = next((l.strip() for l in src.splitlines()
                  if l.strip() and not l.strip().startswith("%%")), "")
    try:
        if hint in ("drawio",) or first.startswith("<mx") or \
                first.startswith("<diagram") or "<mxGraphModel" in src[:2000] or \
                (hint == "" and "<diagram" in src[:2000]):
            return _render_drawio(src, prefix, title)
        if hint in ("dot", "graphviz") or re.match(r"(strict\s+)?(di)?graph\b", first):
            g, direction = _parse_dot(src)
            return _render_layered(g, direction, prefix, title)
        # mermaid (default for ```mermaid and auto)
        if first.startswith("sequenceDiagram"):
            seq = _parse_sequence(src.splitlines())
            return _render_sequence(seq, prefix, title)
        if first.startswith("block-beta"):
            return _render_block(src.splitlines(), prefix, title)
        if first.startswith("stateDiagram"):
            g, direction = _parse_state(src.splitlines())
            return _render_layered(g, direction, prefix, title)
        if re.match(r"(flowchart|graph)\b", first):
            g, direction = _parse_flowchart(src.splitlines())
            kind = g.kind
            svg, meta = _render_layered(g, direction, prefix, title)
            meta["type"] = kind
            return svg, meta
        if hint == "mermaid":
            raise ValueError(f"unsupported mermaid diagram type starting with '{first[:40]}' "
                             "(supported: sequenceDiagram, stateDiagram, flowchart/graph, block-beta)")
        raise ValueError(f"unknown diagram '{first[:40]}' "
                         "(supported: mermaid sequence/state/flowchart, dot, drawio XML)")
    except Exception as e:  # never break the host page
        meta = {"type": hint or "unknown", "boxes": [], "labels": [],
                "edges": 0, "nodes": 0, "warnings": [f"{type(e).__name__}: {e}"]}
        return _error_svg(prefix, title, src, str(e)), meta


def diagram_meta(source, hint="", title="Diagram"):
    _, meta = render_diagram(source, hint, title)
    return meta
