#!/usr/bin/env python3
"""
ring_footprint_audit.py - pin/pad/land-pattern audit for the ring PCB.

Reads reference.yaml (the authoritative, datasheet-derived description of every
component's land pattern) and checks three sources of truth against it:

  * ring.kicad_pcb          - placed footprint instances (copper side, paste,
                              mask, pad size, pad position, pad nets)
  * Library.pretty          - the project footprints that get placed
  * ring.kicad_sch          - ref/value/footprint/lib_id/datasheet fields

It also compares board instances against the library (mirror-aware) and checks
schematic <-> board reference parity.

Run it with KiCad's Python (pcbnew is not installable elsewhere):

    "C:\\Program Files\\KiCad\\10.0\\bin\\python.exe" ring_footprint_audit.py
    run_checks.cmd                      (same thing, default args)

Exit codes
    0  no findings
    1  at least one un-waived ERROR
    2  only KNOWN findings (all matched known_issues in reference.yaml)
    3  reference/tooling error (bad YAML, missing pcbnew, missing file)

The YAML reader supports the deliberately small subset used by reference.yaml:
nested maps by indentation, "- " sequences, inline [a, b] lists, quoted and
plain scalars, comments. It is not a general YAML parser.
"""

from __future__ import annotations

import argparse
import fnmatch
import json
import math
import os
import re
import sys

try:
    import pcbnew
except Exception:  # pragma: no cover - message is the point
    sys.stderr.write(
        "error: pcbnew is not importable.\n"
        "Run this script with KiCad's bundled interpreter, e.g.\n"
        '  "C:\\Program Files\\KiCad\\10.0\\bin\\python.exe" ring_footprint_audit.py\n'
    )
    raise SystemExit(3)


# --------------------------------------------------------------------------
# Tiny YAML subset reader
# --------------------------------------------------------------------------

class YamlError(Exception):
    pass


def _strip_comment(line: str) -> str:
    out = []
    quote = None
    for i, ch in enumerate(line):
        if quote:
            out.append(ch)
            if ch == quote:
                quote = None
            continue
        if ch in ("'", '"'):
            quote = ch
            out.append(ch)
        elif ch == "#" and (i == 0 or line[i - 1].isspace()):
            break
        else:
            out.append(ch)
    return "".join(out).rstrip()


def _split_key(content: str):
    """Split 'key: value' on the first top-level ': ' (or trailing ':')."""
    quote = None
    depth = 0
    for i, ch in enumerate(content):
        if quote:
            if ch == quote:
                quote = None
            continue
        if ch in ("'", '"'):
            quote = ch
        elif ch == "[":
            depth += 1
        elif ch == "]":
            depth -= 1
        elif ch == ":" and depth == 0:
            if i == len(content) - 1 or content[i + 1].isspace():
                key = content[:i].strip()
                if len(key) >= 2 and key[0] == key[-1] and key[0] in ("'", '"'):
                    key = key[1:-1]
                return key, content[i + 1:].strip()
    return None, None


def _scalar(text: str):
    text = text.strip()
    if text == "":
        return None
    if len(text) >= 2 and text[0] == text[-1] and text[0] in ("'", '"'):
        body = text[1:-1]
        if text[0] == '"':
            body = body.replace('\\"', '"').replace("\\\\", "\\")
        return body
    if text in ("null", "Null", "NULL", "~"):
        return None
    if text in ("true", "True", "TRUE"):
        return True
    if text in ("false", "False", "FALSE"):
        return False
    if re.fullmatch(r"[-+]?\d+", text):
        return int(text)
    if re.fullmatch(r"[-+]?(\d+\.\d*|\.\d+)([eE][-+]?\d+)?", text):
        return float(text)
    return text


def _split_inline(text: str):
    parts, cur, quote, depth = [], [], None, 0
    for ch in text:
        if quote:
            cur.append(ch)
            if ch == quote:
                quote = None
            continue
        if ch in ("'", '"'):
            quote = ch
            cur.append(ch)
        elif ch == "[":
            depth += 1
            cur.append(ch)
        elif ch == "]":
            depth -= 1
            cur.append(ch)
        elif ch == "," and depth == 0:
            parts.append("".join(cur))
            cur = []
        else:
            cur.append(ch)
    if "".join(cur).strip():
        parts.append("".join(cur))
    return parts


def _value(text: str):
    text = text.strip()
    if text.startswith("["):
        if not text.endswith("]"):
            raise YamlError("unterminated inline list: %r" % text)
        return [_value(p) for p in _split_inline(text[1:-1])]
    return _scalar(text)


def _parse_block(lines, i, indent):
    if i >= len(lines):
        return None, i
    if lines[i][1].startswith("-"):
        return _parse_seq(lines, i, indent)
    return _parse_map(lines, i, indent)


def _parse_map(lines, i, indent):
    result = {}
    while i < len(lines) and lines[i][0] == indent and not lines[i][1].startswith("-"):
        content = lines[i][1]
        key, rest = _split_key(content)
        if key is None:
            raise YamlError("expected 'key: value', got %r" % content)
        if rest == "":
            if i + 1 < len(lines) and lines[i + 1][0] > indent:
                val, i = _parse_block(lines, i + 1, lines[i + 1][0])
            else:
                val, i = None, i + 1
        else:
            val, i = _value(rest), i + 1
        if key in result:
            raise YamlError("duplicate key %r" % key)
        result[key] = val
    if i < len(lines) and lines[i][0] > indent:
        raise YamlError("unexpected indent at %r" % (lines[i][1],))
    return result, i


def _parse_seq(lines, i, indent):
    result = []
    while i < len(lines) and lines[i][0] == indent and lines[i][1].startswith("-"):
        content = lines[i][1][1:].strip()
        if content == "":
            if i + 1 >= len(lines) or lines[i + 1][0] <= indent:
                result.append(None)
                i += 1
            else:
                val, i = _parse_block(lines, i + 1, lines[i + 1][0])
                result.append(val)
            continue
        key, rest = _split_key(content)
        if key is None:
            result.append(_value(content))
            i += 1
            continue
        # '- key: value' starts a map item; absorb the more-indented lines
        item_lines = [(indent + 2, content)]
        j = i + 1
        while j < len(lines) and lines[j][0] > indent:
            item_lines.append(lines[j])
            j += 1
        val, consumed = _parse_map(item_lines, 0, indent + 2)
        if consumed != len(item_lines):
            raise YamlError("bad sequence item at %r" % content)
        result.append(val)
        i = j
    return result, i


def parse_yaml(text: str):
    lines = []
    for raw in text.splitlines():
        s = _strip_comment(raw.expandtabs(2))
        if not s.strip() or s.strip() in ("---", "..."):
            continue
        indent = len(s) - len(s.lstrip(" "))
        lines.append((indent, s.strip()))
    if not lines:
        return {}
    val, i = _parse_block(lines, 0, lines[0][0])
    if i != len(lines):
        raise YamlError("trailing content at %r" % (lines[i][1],))
    return val


def load_yaml(path: str):
    with open(path, "r", encoding="utf-8") as fh:
        return parse_yaml(fh.read())


# --------------------------------------------------------------------------
# Reference model
# --------------------------------------------------------------------------

NUM_RANGE = re.compile(r"^(\d+)-(\d+)$")
LET_RANGE = re.compile(r"^([A-Za-z])-([A-Za-z])$")


def expand_numbers(spec):
    if isinstance(spec, list):
        return [str(x) for x in spec]
    spec = str(spec).strip()
    m = NUM_RANGE.match(spec)
    if m:
        a, b = int(m.group(1)), int(m.group(2))
        step = 1 if b >= a else -1
        return [str(n) for n in range(a, b + step, step)]
    return [p.strip() for p in spec.split(",") if p.strip()]


def expand_letters(spec):
    if isinstance(spec, list):
        return [str(x) for x in spec]
    spec = str(spec).strip()
    m = LET_RANGE.match(spec)
    if m:
        a, b = ord(m.group(1).upper()), ord(m.group(2).upper())
        step = 1 if b >= a else -1
        return [chr(c) for c in range(a, b + step, step)]
    return [p.strip() for p in spec.split(",") if p.strip()]


def expected_pads(spec, paste_mode):
    """
    Turn the YAML pad description into {number: {x,y,w,h,shape,paste,layers}}.
    Coordinates are footprint-local, front-side convention (+y down), which is
    how .kicad_mod files store them.
    """
    pads = {}
    groups = spec.get("pads") or []
    for group in groups:
        layout = group.get("layout", "explicit")
        numbers = expand_numbers(group.get("numbers", []))
        size = group.get("size")
        shape = group.get("shape")
        if layout == "explicit":
            at = group.get("at")
            if at is None:
                raise YamlError("explicit pad group needs 'at'")
            add = {numbers[0]: (float(at[0]), float(at[1]))}
        elif layout == "row":
            pitch = float(group["pitch"])
            axis = group.get("axis", "x")
            n = len(numbers)
            add = {}
            for k, num in enumerate(numbers):
                off = (k - (n - 1) / 2.0) * pitch
                add[num] = (off, 0.0) if axis == "x" else (0.0, off)
        elif layout == "quad":
            per = int(group.get("per_side", len(numbers) // 4))
            pitch = float(group["pitch"])
            inner = float(group["inner_edge"])
            length, width = float(size[0]), float(size[1])
            radial = inner + length / 2.0
            half = (per - 1) * pitch / 2.0
            if len(numbers) != 4 * per:
                raise YamlError("quad layout needs 4*per_side numbers")
            add = {}
            seq = 0
            for k in range(per):  # left, top -> bottom
                add[numbers[seq]] = (-radial, -half + k * pitch); seq += 1
            for k in range(per):  # bottom, left -> right
                add[numbers[seq]] = (-half + k * pitch, radial); seq += 1
            for k in range(per):  # right, bottom -> top
                add[numbers[seq]] = (radial, half - k * pitch); seq += 1
            for k in range(per):  # top, right -> left
                add[numbers[seq]] = (half - k * pitch, -radial); seq += 1
            # left/right pads are radial in x; top/bottom radial in y
            for num, (x, y) in list(add.items()):
                w, h = (length, width) if abs(x) > abs(y) else (width, length)
                pads[num] = {"x": x, "y": y, "w": w, "h": h, "shape": shape,
                             "paste": paste_mode, "number": num}
            continue
        elif layout == "grid":
            rows = expand_letters(group["rows"])
            cols = expand_numbers(group["cols"])
            pitch = float(group["pitch"])
            w = h = float(size[0]) if not isinstance(size, list) else float(size[0])
            if isinstance(size, list) and len(size) > 1:
                h = float(size[1])
            add = {}
            for ri, row in enumerate(rows):
                for ci, col in enumerate(cols):
                    x = (ci - (len(cols) - 1) / 2.0) * pitch
                    y = (ri - (len(rows) - 1) / 2.0) * pitch
                    add["%s%s" % (row, col)] = (x, y)
            for num, (x, y) in add.items():
                pads[num] = {"x": x, "y": y, "w": w, "h": h, "shape": shape,
                             "paste": paste_mode, "number": num}
            continue
        else:
            raise YamlError("unknown pad layout %r" % layout)

        w, h = float(size[0]), float(size[1])
        for num, (x, y) in add.items():
            pads[num] = {"x": x, "y": y, "w": w, "h": h, "shape": shape,
                         "paste": paste_mode, "number": num}
    return pads


def expected_gauges(spec):
    g = spec.get("paste_gauges")
    if not g:
        return []
    out = []
    for at in g.get("at", []):
        out.append({"x": float(at[0]), "y": float(at[1]),
                    "w": float(g["size"][0]), "h": float(g["size"][1])})
    return out


# --------------------------------------------------------------------------
# pcbnew helpers
# --------------------------------------------------------------------------

SHAPES = {0: "circle", 1: "rect", 2: "oval", 3: "trapezoid",
         4: "roundrect", 5: "chamfered_rect", 6: "custom"}


def layer_name(board, layer):
    return str(board.GetLayerName(layer))


def to_local(fp, pad):
    """Pad position in the footprint's front-side frame (mirror aware)."""
    pos = pad.GetPosition()
    ox, oy = fp.GetPosition().x, fp.GetPosition().y
    dx = pcbnew.ToMM(pos.x - ox)
    dy = pcbnew.ToMM(pos.y - oy)
    th = math.radians(fp.GetOrientationDegrees())
    lx = dx * math.cos(th) - dy * math.sin(th)
    ly = dx * math.sin(th) + dy * math.cos(th)
    if fp.GetLayer() == pcbnew.B_Cu:
        ly = -ly
    return round(lx, 4), round(ly, 4)


def pad_size(fp, pad):
    size = pad.GetSize()
    w, h = pcbnew.ToMM(size.x), pcbnew.ToMM(size.y)
    rel = (pad.GetOrientationDegrees() - fp.GetOrientationDegrees()) % 180.0
    if abs(rel - 90.0) < 1.0:
        w, h = h, w
    return round(w, 4), round(h, 4)


def pad_layers(pad):
    ls = pad.GetLayerSet()
    out = set()
    for name, lid in (("F.Cu", pcbnew.F_Cu), ("B.Cu", pcbnew.B_Cu),
                      ("F.Mask", pcbnew.F_Mask), ("B.Mask", pcbnew.B_Mask),
                      ("F.Paste", pcbnew.F_Paste), ("B.Paste", pcbnew.B_Paste)):
        if ls.Contains(lid):
            out.add(name)
    return out


def expected_layers(side, paste):
    prefix = "B" if side.upper() == "B" else "F"
    if paste == "gauge":
        return {"%s.Cu" % prefix, "%s.Mask" % prefix}
    layers = {"%s.Cu" % prefix, "%s.Mask" % prefix}
    if paste is True:
        layers.add("%s.Paste" % prefix)
    return layers


def shape_bbox(fp, layer):
    xs, ys = [], []
    for item in fp.GraphicalItems():
        if item.GetLayer() != layer:
            continue
        if "TEXT" in type(item).__name__.upper():
            continue
        bb = item.GetBoundingBox()
        xs += [bb.GetLeft(), bb.GetRight()]
        ys += [bb.GetTop(), bb.GetBottom()]
    if not xs:
        return None
    return (pcbnew.ToMM(max(xs) - min(xs)), pcbnew.ToMM(max(ys) - min(ys)))


def silk_has_marker(fp, side, point, tol=0.15):
    layer = pcbnew.B_SilkS if side.upper() == "B" else pcbnew.F_SilkS
    # expected marker point is in the front-side local frame; bring it to world
    lx, ly = float(point[0]), float(point[1])
    if fp.GetLayer() == pcbnew.B_Cu:
        ly = -ly
    th = math.radians(fp.GetOrientationDegrees())
    dx = lx * math.cos(th) + ly * math.sin(th)
    dy = -lx * math.sin(th) + ly * math.cos(th)
    px = pcbnew.ToMM(fp.GetPosition().x) + dx
    py = pcbnew.ToMM(fp.GetPosition().y) + dy
    for item in fp.GraphicalItems():
        if item.GetLayer() != layer:
            continue
        if "TEXT" in type(item).__name__.upper():
            continue
        bb = item.GetBoundingBox()
        x0, y0 = pcbnew.ToMM(bb.GetLeft()), pcbnew.ToMM(bb.GetTop())
        x1, y1 = pcbnew.ToMM(bb.GetRight()), pcbnew.ToMM(bb.GetBottom())
        if (x0 - tol) <= px <= (x1 + tol) and (y0 - tol) <= py <= (y1 + tol):
            if (x1 - x0) < 1.0 and (y1 - y0) < 1.0:  # marker-sized, not the outline
                return True
    return False


# --------------------------------------------------------------------------
# Schematic reader
# --------------------------------------------------------------------------

def blocks(src, head):
    out = []
    for m in re.finditer(head, src):
        start = m.start()
        depth = 0
        i = start
        while i < len(src):
            if src[i] == "(":
                depth += 1
            elif src[i] == ")":
                depth -= 1
                if depth == 0:
                    break
            i += 1
        out.append((m, src[start:i + 1]))
    return out


def read_schematic(path):
    src = open(path, encoding="utf-8").read()
    symbols = {}
    for m, block in blocks(src, r'\(symbol\s*\n?\s*\(lib_id\s+"([^"]+)"'):
        props = {}
        for pm in re.finditer(r'\(property\s+"([^"]+)"\s+"([^"]*)"', block):
            props.setdefault(pm.group(1), pm.group(2))
        ref = props.get("Reference", "")
        if not ref or ref.startswith("#"):
            continue
        symbols[ref] = {
            "lib_id": m.group(1),
            "value": props.get("Value", ""),
            "footprint": props.get("Footprint", ""),
            "datasheet": props.get("Datasheet", ""),
            "props": props,
        }
    return symbols


# --------------------------------------------------------------------------
# Report
# --------------------------------------------------------------------------

SEV = {"ERROR": 0, "KNOWN": 1, "WARN": 2, "INFO": 3}


class Report:
    def __init__(self):
        self.findings = []
        self.passed = 0
        self.skipped = 0
        self.current_ref = "-"
        self.passes_by_ref = {}

    def ok(self):
        self.passed += 1
        r = self.current_ref
        self.passes_by_ref[r] = self.passes_by_ref.get(r, 0) + 1

    def add(self, ref, check, sev, message):
        self.findings.append({"ref": ref or "-", "check": check,
                              "sev": sev, "message": message})

    def fail(self, ref, check, message):
        self.add(ref, check, "ERROR", message)

    def warn(self, ref, check, message):
        self.add(ref, check, "WARN", message)


def apply_waivers(findings, waivers):
    for f in findings:
        for w in waivers or []:
            if str(f["ref"]) != str(w.get("ref", f["ref"])):
                continue
            if not fnmatch.fnmatch(f["check"], str(w.get("check", ""))):
                continue
            if f["sev"] == "ERROR":
                f["sev"] = "KNOWN"
                f["waiver"] = w.get("why", "")
            break
    return findings


# --------------------------------------------------------------------------
# Checks
# --------------------------------------------------------------------------

def resolve(spec, footprints):
    fpname = spec.get("footprint") or spec.get("use")
    if not fpname:
        raise YamlError("part has no footprint/use")
    base = dict(footprints.get(fpname, {}))
    merged = dict(base)
    for k, v in spec.items():
        if k in ("use", "footprint"):
            continue
        merged[k] = v
    merged["name"] = fpname
    return merged


def check_pads(ctx, rep, ref, spec, fp, is_lib):
    prefix = "lib" if is_lib else "board"
    side = str(spec.get("side", "F")).upper()
    # project footprints are authored on F.Cu and flipped at placement
    if is_lib:
        side = "F"
    paste_mode = spec.get("paste", True)
    tol = ctx.tol

    exp_pads = expected_pads(spec, paste_mode)
    exp_gauges = expected_gauges(spec)

    actual_num = {}
    actual_unnum = []
    duplicates = []
    for pad in fp.Pads():
        num = str(pad.GetNumber())
        if num == "":
            actual_unnum.append(pad)
            continue
        if num in actual_num:
            duplicates.append(num)
        actual_num[num] = pad

    if duplicates:
        rep.fail(ref, "%s.pads.set" % prefix,
                 "duplicate pad numbers: %s" % ", ".join(sorted(set(duplicates))))

    missing = sorted(set(exp_pads) - set(actual_num), key=lambda s: (len(s), s))
    extra = sorted(set(actual_num) - set(exp_pads), key=lambda s: (len(s), s))
    if missing:
        rep.fail(ref, "%s.pads.set" % prefix,
                 "missing pads: %s" % ", ".join(missing[:8]) +
                 (" (+%d)" % (len(missing) - 8) if len(missing) > 8 else ""))
    if extra:
        rep.fail(ref, "%s.pads.set" % prefix,
                 "unexpected pads: %s" % ", ".join(extra[:8]))

    geom_bad = []
    layer_bad = []
    shape_bad = []
    for num in sorted(set(exp_pads) & set(actual_num), key=lambda s: (len(s), s)):
        exp = exp_pads[num]
        pad = actual_num[num]
        x, y = to_local(fp, pad)
        w, h = pad_size(fp, pad)
        if (abs(x - exp["x"]) > tol or abs(y - exp["y"]) > tol or
                abs(w - exp["w"]) > tol or abs(h - exp["h"]) > tol):
            geom_bad.append("%s: %.3fx%.3f @ (%.3f,%.3f) != %.3fx%.3f @ (%.3f,%.3f)" % (
                num, w, h, x, y, exp["w"], exp["h"], exp["x"], exp["y"]))
        want_shape = exp.get("shape")
        got_shape = SHAPES.get(int(pad.GetShape()), str(int(pad.GetShape())))
        if want_shape and want_shape != got_shape:
            shape_bad.append("%s: %s != %s" % (num, got_shape, want_shape))
        want_layers = expected_layers(side, paste_mode)
        got_layers = pad_layers(pad)
        if got_layers != want_layers:
            layer_bad.append("%s: [%s] != [%s]" % (
                num, ",".join(sorted(got_layers)), ",".join(sorted(want_layers))))

    if geom_bad:
        rep.fail(ref, "%s.pads.geometry" % prefix,
                 "%d pad(s) differ: %s" % (len(geom_bad), "; ".join(geom_bad[:4]) +
                 (" (+%d more)" % (len(geom_bad) - 4) if len(geom_bad) > 4 else "")))
    else:
        rep.ok()
    if shape_bad:
        rep.fail(ref, "%s.pads.shape" % prefix, "; ".join(shape_bad[:4]))
    if layer_bad:
        copper = "B.Cu" if side == "B" else "F.Cu"
        rep.fail(ref, "%s.pads.layers" % prefix,
                 "%d pad(s) have the wrong layer set (footprint side %s, paste=%s, copper=%s): %s"
                 % (len(layer_bad), "B" if side == "B" else "F", paste_mode, copper,
                    "; ".join(layer_bad[:4]) +
                    (" (+%d more)" % (len(layer_bad) - 4) if len(layer_bad) > 4 else "")))
    else:
        rep.ok()

    # every copper pad must be SMD (this board has no through-hole parts)
    if str(spec.get("mount", "smd")).lower() == "smd":
        pth = [num for num, pad in actual_num.items()
               if int(pad.GetAttribute()) != pcbnew.PAD_ATTRIB_SMD]
        if pth:
            rep.fail(ref, "%s.pads.mount" % prefix,
                     "non-SMD pad(s): %s" % ", ".join(sorted(pth)[:8]))
        else:
            rep.ok()

    # copper-to-copper gap between pads of the same footprint
    rects = []
    for num, pad in actual_num.items():
        x, y = to_local(fp, pad)
        w, h = pad_size(fp, pad)
        rects.append((x - w / 2, y - h / 2, x + w / 2, y + h / 2, num))
    worst = (1e9, None, None)
    for a in range(len(rects)):
        ax0, ay0, ax1, ay1, an = rects[a]
        for b in range(a + 1, len(rects)):
            bx0, by0, bx1, by1, bn = rects[b]
            gx = max(ax0 - bx1, bx0 - ax1, 0.0)
            gy = max(ay0 - by1, by0 - ay1, 0.0)
            gap = math.hypot(gx, gy)
            if gap < worst[0]:
                worst = (gap, an, bn)
    if worst[0] < ctx.min_pad_gap - 1e-9:
        rep.fail(ref, "%s.pads.clearance" % prefix,
                 "min pad gap %.3f mm between %s and %s (rule %.3f)"
                 % (worst[0], worst[1], worst[2], ctx.min_pad_gap))
    else:
        rep.ok()

    # unnumbered paste gauges
    if len(actual_unnum) != len(exp_gauges):
        rep.fail(ref, "%s.pads.unnumbered" % prefix,
                 "%d unnumbered pad(s), expected %d paste gauge(s)"
                 % (len(actual_unnum), len(exp_gauges)))
    else:
        bad = []
        for pad in actual_unnum:
            x, y = to_local(fp, pad)
            w, h = pad_size(fp, pad)
            want = {"%s.Paste" % ("B" if side == "B" else "F")}
            if pad_layers(pad) != want:
                bad.append("layers %s != %s" % (",".join(sorted(pad_layers(pad))),
                                                ",".join(sorted(want))))
                continue
            match = [g for g in exp_gauges
                     if abs(g["x"] - x) <= tol and abs(g["y"] - y) <= tol]
            if not match:
                bad.append("%.3fx%.3f @ (%.3f,%.3f) unknown" % (w, h, x, y))
        if bad:
            rep.fail(ref, "%s.pads.unnumbered" % prefix, "; ".join(bad[:4]))
        else:
            rep.ok()

    # nets
    nets = spec.get("nets") or {}
    net_bad = []
    if not is_lib:
        for num, want in nets.items():
            num = str(num)
            if num not in actual_num:
                continue
            got = str(actual_num[num].GetNetname())
            got_n = got[1:] if got.startswith("/") else got
            if want is None:
                if got_n and not got_n.startswith("unconnected-"):
                    net_bad.append("%s: %r, expected no net" % (num, got))
            else:
                want_s = str(want)
                want_n = want_s[1:] if want_s.startswith("/") else want_s
                if "*" in want_n:
                    if not fnmatch.fnmatch(got_n, want_n):
                        net_bad.append("%s: %r !~ %r" % (num, got, want))
                elif got_n != want_n:
                    net_bad.append("%s: %r != %r" % (num, got, want))
    if net_bad:
        rep.fail(ref, "%s.pads.nets" % prefix, "; ".join(net_bad[:6]))
    elif nets and not is_lib:
        rep.ok()


def check_board_part(ctx, rep, ref, spec, fp):
    side = str(spec.get("side", "F")).upper()
    want_layer = pcbnew.B_Cu if side == "B" else pcbnew.F_Cu
    if fp.GetLayer() != want_layer:
        rep.fail(ref, "board.side", "footprint is on %s, expected %s"
                 % (layer_name(ctx.board, fp.GetLayer()), "B.Cu" if side == "B" else "F.Cu"))
    else:
        rep.ok()

    if str(fp.GetFPID().GetLibItemName()) != str(spec["name"]):
        rep.fail(ref, "board.footprint", "board footprint %r != %r"
                 % (str(fp.GetFPID().GetLibItemName()), spec["name"]))
    else:
        rep.ok()

    check_pads(ctx, rep, ref, spec, fp, is_lib=False)

    point = spec.get("pin1_at")
    if point:
        if silk_has_marker(fp, side, (float(point[0]), float(point[1]))):
            rep.ok()
        else:
            rep.fail(ref, "board.pin1",
                     "no pin-1 silk marker near (%.2f, %.2f)" % (float(point[0]), float(point[1])))

    body = spec.get("body")
    if body:
        fab_layer = pcbnew.B_Fab if side == "B" else pcbnew.F_Fab
        bb = shape_bbox(fp, fab_layer)
        if bb is None:
            rep.warn(ref, "board.body", "no F.Fab/B.Fab body geometry to measure")
        else:
            bw, bh = bb
            want_w, want_h = float(body[0]), float(body[1])
            if abs(round(fp.GetOrientationDegrees()) % 180 - 90) < 1:
                want_w, want_h = want_h, want_w
            tol_body = float(ctx.options.get("body_tol_mm", 0.16))
            if abs(bw - want_w) > tol_body or abs(bh - want_h) > tol_body:
                rep.fail(ref, "board.body", "body %.2f x %.2f, expected %.2f x %.2f"
                         % (bw, bh, want_w, want_h))
            else:
                rep.ok()


def check_lib_part(ctx, rep, ref, spec, fp):
    if fp.GetLayer() != pcbnew.F_Cu:
        rep.fail(ref, "lib.side",
                 "library footprint is on %s; build project footprints on F.Cu "
                 "(flip at placement), otherwise pads invert when placed on B.Cu"
                 % layer_name(ctx.board, fp.GetLayer()))
    else:
        rep.ok()
    check_pads(ctx, rep, ref, spec, fp, is_lib=True)

    point = spec.get("pin1_at")
    if point:
        if silk_has_marker(fp, "F", (float(point[0]), float(point[1]))):
            rep.ok()
        else:
            rep.fail(ref, "lib.pin1",
                     "no pin-1 silk marker near (%.2f, %.2f)"
                     % (float(point[0]), float(point[1])))


def check_drift(ctx, rep, ref, board_fp, lib_fp):
    b = {}
    for pad in board_fp.Pads():
        num = str(pad.GetNumber())
        if num == "":
            continue
        b[num] = (to_local(board_fp, pad), pad_size(board_fp, pad))
    l = {}
    for pad in lib_fp.Pads():
        num = str(pad.GetNumber())
        if num == "":
            continue
        l[num] = (to_local(lib_fp, pad), pad_size(lib_fp, pad))

    problems = []
    for num in sorted(set(b) & set(l), key=lambda s: (len(s), s)):
        (bx, by), (bw, bh) = b[num]
        (lx, ly), (lw, lh) = l[num]
        if (abs(bx - lx) > 0.006 or abs(by - ly) > 0.006 or
                abs(bw - lw) > 0.006 or abs(bh - lh) > 0.006):
            problems.append("%s board (%.3f,%.3f) %.3fx%.3f != lib (%.3f,%.3f) %.3fx%.3f"
                            % (num, bx, by, bw, bh, lx, ly, lw, lh))
    if set(b) != set(l):
        problems.append("pad numbers differ: board-only %s, lib-only %s"
                        % (sorted(set(b) - set(l)), sorted(set(l) - set(b))))
    if problems:
        rep.fail(ref, "drift.pads", "; ".join(problems[:4]))
    else:
        rep.ok()


def check_schematic(ctx, rep, ref, spec, board_fp):
    sch = ctx.sch.get(ref)
    if sch is None:
        rep.fail(ref, "sch.present", "no schematic symbol")
        return
    rep.ok()
    s = spec.get("schematic") or {}

    if "value" in s:
        if sch["value"] != str(s["value"]):
            rep.fail(ref, "sch.value", "value %r != %r" % (sch["value"], s["value"]))
        else:
            rep.ok()
    if "lib_id" in s:
        if sch["lib_id"] != str(s["lib_id"]):
            rep.fail(ref, "sch.lib_id", "lib_id %r != %r" % (sch["lib_id"], s["lib_id"]))
        else:
            rep.ok()
    if "lib_id_not_contains" in s:
        if str(s["lib_id_not_contains"]).lower() in sch["lib_id"].lower():
            rep.fail(ref, "sch.lib_id",
                     "lib_id %r still contains %r" % (sch["lib_id"], s["lib_id_not_contains"]))
        else:
            rep.ok()
    expected_fp = s.get("footprint")
    if expected_fp is None and board_fp is not None:
        fpid = board_fp.GetFPID()
        nick = str(fpid.GetLibNickname())
        item = str(fpid.GetLibItemName())
        expected_fp = ("%s:%s" % (nick, item)) if nick else item
    if expected_fp:
        if sch["footprint"] != expected_fp:
            rep.fail(ref, "sch.footprint", "footprint %r != %r"
                     % (sch["footprint"], expected_fp))
        else:
            rep.ok()
    if "datasheet_contains" in s:
        needle = str(s["datasheet_contains"]).lower()
        if needle not in sch["datasheet"].lower():
            rep.fail(ref, "sch.datasheet",
                     "datasheet %r does not contain %r" % (sch["datasheet"], s["datasheet_contains"]))
        else:
            rep.ok()
    if "datasheet_not_contains" in s:
        needle = str(s["datasheet_not_contains"]).lower()
        if needle in sch["datasheet"].lower():
            rep.fail(ref, "sch.datasheet",
                     "datasheet %r still contains %r" % (sch["datasheet"], s["datasheet_not_contains"]))
        else:
            rep.ok()


def check_global(ctx, rep):
    refs = set(ctx.parts)
    board_refs = {str(fp.GetReference()) for fp in ctx.board.GetFootprints()}
    sch_refs = set(ctx.sch)

    if refs != board_refs:
        rep.fail("-", "global.board_refs",
                 "board-only %s, reference-only %s"
                 % (sorted(board_refs - refs), sorted(refs - board_refs)))
    else:
        rep.ok()
    if refs != sch_refs:
        rep.fail("-", "global.sch_refs",
                 "schematic-only %s, reference-only %s"
                 % (sorted(sch_refs - refs), sorted(refs - sch_refs)))
    else:
        rep.ok()


# --------------------------------------------------------------------------
# Main
# --------------------------------------------------------------------------

class Ctx:
    pass


def load_stock_index(stock_dir):
    index = {}
    if not os.path.isdir(stock_dir):
        return index
    for root, _dirs, files in os.walk(stock_dir):
        for fn in files:
            if fn.endswith(".kicad_mod"):
                index.setdefault(fn[:-10], os.path.join(root, fn))
    return index


def main(argv=None):
    here = os.path.dirname(os.path.abspath(__file__))
    ap = argparse.ArgumentParser(description="ring PCB pad/footprint audit")
    ap.add_argument("--reference", default=os.path.join(here, "reference.yaml"))
    ap.add_argument("--pcb")
    ap.add_argument("--sch")
    ap.add_argument("--lib")
    ap.add_argument("--stock")
    ap.add_argument("--only", help="comma-separated refs")
    ap.add_argument("--format", choices=("text", "json"), default="text")
    ap.add_argument("--no-waivers", action="store_true",
                    help="show known_issues as errors")
    ap.add_argument("--verbose", action="store_true", help="also list passing checks")
    args = ap.parse_args(argv)

    try:
        ref = load_yaml(args.reference)
    except (OSError, YamlError) as exc:
        sys.stderr.write("reference error: %s\n" % exc)
        return 3

    meta = ref.get("meta") or {}
    paths = meta.get("paths") or {}
    options = dict(meta.get("options") or {})
    base = os.path.dirname(os.path.abspath(args.reference))

    def resolve_path(cli, key, default=None):
        if cli:
            return os.path.abspath(cli)
        p = paths.get(key) or default
        if p is None:
            return None
        return os.path.normpath(os.path.join(base, str(p)))

    pcb_path = resolve_path(args.pcb, "pcb", "../ring.kicad_pcb")
    sch_path = resolve_path(args.sch, "sch", "../ring.kicad_sch")
    lib_path = resolve_path(args.lib, "lib", "../../../../lib/Library.pretty")
    stock_path = resolve_path(args.stock, "stock",
                              r"C:\Program Files\KiCad\10.0\share\kicad\footprints")

    for label, path in (("pcb", pcb_path), ("schematic", sch_path), ("library", lib_path)):
        if not os.path.exists(path):
            sys.stderr.write("missing %s: %s\n" % (label, path))
            return 3

    ctx = Ctx()
    ctx.tol = float(options.get("tol_mm", 0.011))
    ctx.min_pad_gap = float(options.get("min_pad_gap_mm", 0.05))
    ctx.options = options
    ctx.board = pcbnew.LoadBoard(pcb_path)
    ctx.sch = read_schematic(sch_path)
    ctx.parts = ref.get("parts") or {}
    ctx.footprints = ref.get("footprints") or {}
    ctx.stock = load_stock_index(stock_path)
    ctx.lib_path = lib_path

    rep = Report()
    only = set(x.strip() for x in args.only.split(",")) if args.only else None

    # global set parity
    if not only:
        rep.current_ref = "-"
        check_global(ctx, rep)

    board_by_ref = {str(fp.GetReference()): fp for fp in ctx.board.GetFootprints()}

    for name in sorted(ctx.parts, key=lambda r: (r[0], int("".join(c for c in r if c.isdigit()) or 0))):
        if only and name not in only:
            rep.skipped += 1
            continue
        spec = resolve(ctx.parts[name], ctx.footprints)
        spec["name"] = spec.get("name") or spec.get("footprint") or ctx.parts[name].get("use")

        rep.current_ref = name
        fp = board_by_ref.get(name)

        # schematic first (works even if the board instance is missing)
        check_schematic(ctx, rep, name, spec, fp)

        if fp is None:
            rep.fail(name, "board.present", "no footprint on the board")
        else:
            check_board_part(ctx, rep, name, spec, fp)

        # library lookup
        lib_source = str(spec.get("lib", "project"))
        lib_file = None
        lib_dir = None
        if lib_source == "stock":
            lib_file = ctx.stock.get(spec["name"])
            if lib_file:
                lib_dir = os.path.dirname(lib_file)
        else:
            candidate = os.path.join(lib_path, spec["name"] + ".kicad_mod")
            if os.path.exists(candidate):
                lib_file = candidate
                lib_dir = lib_path
        if not lib_file:
            rep.fail(name, "lib.present", "library footprint %r not found (%s)"
                     % (spec["name"], lib_source))
            continue
        lib_fp = pcbnew.FootprintLoad(lib_dir, spec["name"])
        if lib_fp is None:
            rep.fail(name, "lib.load", "could not load %s" % lib_file)
            continue
        check_lib_part(ctx, rep, name, spec, lib_fp)
        if fp is not None:
            check_drift(ctx, rep, name, fp, lib_fp)

    findings = rep.findings
    if not args.no_waivers:
        apply_waivers(findings, ref.get("known_issues"))

    errors = [f for f in findings if f["sev"] == "ERROR"]
    known = [f for f in findings if f["sev"] == "KNOWN"]
    warns = [f for f in findings if f["sev"] == "WARN"]

    if args.format == "json":
        print(json.dumps({
            "pcb": pcb_path,
            "schematic": sch_path,
            "library": lib_path,
            "passed": rep.passed,
            "skipped": rep.skipped,
            "errors": errors,
            "known": known,
            "warnings": warns,
        }, indent=2))
    else:
        print("ring footprint audit")
        print("  reference: %s" % args.reference)
        print("  pcb:       %s (%d footprints)" % (pcb_path, len(ctx.board.GetFootprints())))
        print("  schematic: %s (%d symbols)" % (sch_path, len(ctx.sch)))
        print("  library:   %s" % lib_path)
        print("")
        if args.verbose:
            print("  %-6s %-26s %-6s %s" % ("REF", "CHECK", "SEV", "DETAIL"))
        shown = findings if args.verbose else [f for f in findings if f["sev"] != "INFO"]
        for f in sorted(shown, key=lambda f: (SEV.get(f["sev"], 9), f["ref"], f["check"])):
            print("  %-6s %-26s %-6s %s" % (f["ref"], f["check"], f["sev"], f["message"]))
        if not shown:
            print("  all checks passed")
        if args.verbose:
            bad = {f["ref"] for f in findings if f["sev"] in ("ERROR", "KNOWN")}
            print("")
            for r in sorted(rep.passes_by_ref):
                if r not in bad:
                    print("  PASS  %-6s %d checks" % (r, rep.passes_by_ref[r]))
        print("")
        print("  passed %d | errors %d | known %d | warnings %d | skipped %d"
              % (rep.passed, len(errors), len(known), len(warns), rep.skipped))
        if known and not errors:
            print("  exit 2: only documented known_issues remain")
        elif errors:
            print("  exit 1: %d un-waived error(s)" % len(errors))

    if errors:
        return 1
    if known:
        return 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
