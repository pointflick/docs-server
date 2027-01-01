#!/usr/bin/env python3
"""Laser-marking style orientation decals for ring.glb.

Each directional part gets, on its outer face:
  * its marking text (ref + pin-1 function, or the real code for DZ1),
    oriented the way the real top marking reads when mounted correctly;
  * an underline beneath the text (the baseline), so the text rotation
    reads at a glance in any 3D viewer;
  * a small dot at the pin-1 corner;
  * DZ1 additionally gets the cathode marking bar at its north end.

Board-intent orientation (pcbnew pad globals + photo-verified marking
directions for correctly mounted parts; DZ1 = 180 deg from the PCBWay
photo, which has it reversed). Input ring.glb untouched ->
ring-annotated.glb. Usage: python annotate_glb.py [in.glb] [out.glb]
"""
import struct, json, sys, io
from PIL import Image, ImageDraw, ImageFont

FONT = r"C:\Windows\Fonts\arialbd.ttf"
SURF_T, SURF_B = 0.19, -0.07  # GLB board surface Y (mm)

# ref: (cx, cy, pin1x, pin1y, read_u, len_u_mm, len_up_mm, height_mm, text)
# centres/pin1: pcbnew pad globals (mm, y south). read_u: board-plane
# reading direction of the real top marking. len_* = body size along
# reading / text-up axes.
PARTS = {
    "U7":   (12.500, 3.258, 14.995, 1.458, (-1, 0), 5.00, 5.00, 0.85, "U7-1"),
    "U5":   (22.372, 1.826, 21.109, 2.576, ( 1, 0), 3.00, 2.50, 0.85, "U5-1"),
    "U1":   (36.832, 3.849, 36.632, 3.449, ( 0,-1), 1.61, 0.91, 0.55, "U1-A1"),
    "U4":   (36.013, 7.031, 36.354, 6.605, (-1, 0), 1.00, 1.00, 0.45, "U4-1"),
    "U8":   (35.632, 1.295, 36.182, 1.795, (-1, 0), 2.00, 2.00, 0.80, "U8-1"),
    "Q1":   (13.650, 3.995, 14.300, 3.108, (-1, 0), 2.00, 1.25, 1.10, "Q1-G"),
    "Q2":   (37.677, 1.155, 38.027, 0.730, (-1, 0), 1.10, 1.00, 0.42, "Q2-1"),
    "Q3":   (23.000, 2.000, 23.650, 1.113, (-1, 0), 2.00, 1.25, 1.10, "Q3-G"),
    "DZ1":  (35.546, 4.279, 35.546, 3.579, ( 0,-1), 1.20, 0.80, 0.65, "F0"),
    "D1":   (13.000, 1.538, 14.625, 1.538, ( 1, 0), 3.10, 2.25, 2.25, "A+"),
    "D3":   (9.623, 6.884, 10.023, 7.284, ( 1, 0), 0.95, 0.95, 0.68, "K-1"),
    "SW1":  (22.026, 5.175, 23.726, 5.175, ( 1, 0), 3.00, 2.50, 1.60, "SW1-1"),
    "ANT1": (2.550, 1.250, 1.250, 1.250, ( 1, 0), 3.25, 1.30, 1.30, "ANT1-1"),
}
BOTTOM = {"U7", "U5"}
# decal mode per real package marking: dot-only where the part has a
# pin-1 dot (U7, U5, U8, Q2 indication mark); text+underline where it
# has laser text only (U4, U1, Q1, Q3, DZ1); underline-only where the
# package has no marking at all (D1, D3, SW1, ANT1).
MODE = {r: "dot" for r in ("U7", "U5", "U8", "Q2")}
MODE.update({r: "text" for r in ("U4", "U1", "Q1", "Q3", "DZ1")})
MODE.update({r: "underline" for r in ("D1", "D3", "SW1", "ANT1")})

def text_png(text, dot=False):
    W, H = 512, 128
    im = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    if dot:
        d.ellipse([W//2-46, H//2-46, W//2+46, H//2+46], fill=(230, 230, 230, 255),
                  outline=(40, 40, 40, 255), width=5)
    else:
        f = ImageFont.truetype(FONT, 54)
        while d.textlength(text, font=f) > W - 20 and f.size > 18:
            f = ImageFont.truetype(FONT, f.size - 4)
        d.text((W//2, H//2), text, font=f, fill=(225, 225, 225, 255), anchor="mm",
               stroke_width=3, stroke_fill=(30, 30, 30, 200))
    b = io.BytesIO(); im.save(b, "PNG"); return b.getvalue()

def main():
    inp = sys.argv[1] if len(sys.argv) > 1 else "ring.glb"
    outp = sys.argv[2] if len(sys.argv) > 2 else "ring-annotated.glb"
    d = open(inp, "rb").read()
    ln = struct.unpack("<I", d[12:16])[0]
    j = json.loads(d[20:20+ln])
    off = 20 + ln
    assert d[off+4:off+8] == b"BIN\x00"
    blen = struct.unpack("<I", d[off+4:off+8])[0]
    buf = bytearray(d[off+8:off+8+blen])
    while len(buf) % 4: buf.append(0)

    def add_view(data):
        while len(buf) % 4: buf.append(0)
        o = len(buf); buf.extend(data)
        j["bufferViews"].append({"buffer": 0, "byteOffset": o, "byteLength": len(data)})
        return len(j["bufferViews"]) - 1

    def add_accessor(view, ct, count, typ, mn=None, mx=None):
        a = {"bufferView": view, "componentType": ct, "count": count, "type": typ}
        if mn is not None: a["min"], a["max"] = mn, mx
        j["accessors"].append(a); return len(j["accessors"]) - 1

    j.setdefault("textures", []); j.setdefault("images", []); j.setdefault("samplers", [])
    j["samplers"].append({"magFilter": 9729, "minFilter": 9987})
    samp = len(j["samplers"]) - 1
    root = j["nodes"][j["scenes"][j.get("scene", 0)]["nodes"][0]]
    children = root.setdefault("children", [])

    def textured_mat(name, png):
        v = add_view(png)
        j["images"].append({"bufferView": v, "mimeType": "image/png", "name": name})
        j["textures"].append({"source": len(j["images"]) - 1, "sampler": samp})
        j["materials"].append({"name": name, "doubleSided": True, "alphaMode": "BLEND",
            "pbrMetallicRoughness": {"baseColorTexture": {"index": len(j["textures"]) - 1},
                                     "roughnessFactor": 0.9, "metallicFactor": 0.0}})
        return len(j["materials"]) - 1

    j["materials"].append({"name": "marking-underline", "doubleSided": True,
        "pbrMetallicRoughness": {"baseColorFactor": [0.9, 0.9, 0.9, 1],
                                  "roughnessFactor": 0.7, "metallicFactor": 0.0},
        "emissiveFactor": [0.35, 0.35, 0.35]})
    line_mat = len(j["materials"]) - 1

    def quad(name, corners_xz, y, mat_idx, textured=False):
        # corners_xz: 4 (x,z) metres in UV order BL,BR,TR,TL
        vb = b"".join(struct.pack("<fff", x, y, z) for x, z in corners_xz)
        attrs = {"POSITION": add_accessor(add_view(vb), 5126, 4, "VEC3",
                   [min(c[0] for c in corners_xz), y, min(c[1] for c in corners_xz)],
                   [max(c[0] for c in corners_xz), y, max(c[1] for c in corners_xz)])}
        if textured:
            uvb = struct.pack("<8f", 0, 0, 1, 0, 1, 1, 0, 1)
            attrs["TEXCOORD_0"] = add_accessor(add_view(uvb), 5126, 4, "VEC2")
        ib = struct.pack("<6H", 0, 1, 2, 0, 2, 3)
        attrs_idx = add_accessor(add_view(ib), 5123, 6, "SCALAR")
        j["meshes"].append({"name": name, "primitives": [
            {"attributes": attrs, "indices": attrs_idx, "material": mat_idx}]})
        j["nodes"].append({"name": name, "mesh": len(j["meshes"]) - 1})
        children.append(len(j["nodes"]) - 1)

    def shifted(c, u, up, du, dup):
        return (c[0] + u[0]*du + up[0]*dup, c[1] + u[1]*du + up[1]*dup)

    for ref, (cxmm, cymm, px, py, u, lu, lup, hgt, text) in PARTS.items():
        bottom = ref in BOTTOM
        c = (cxmm/1000, cymm/1000)
        y = ((SURF_B - hgt - 0.04) if bottom else (SURF_T + hgt + 0.04)) / 1000
        # text-up in board plane; bottom parts mirror the up axis so the
        # decal front face points down and reads correctly from below
        gu = u
        gup = (u[1], -u[0])
        w = min(0.62*lu, 3.4)/1000
        hh = w*0.25
        mode = MODE[ref]
        if mode == "text":
            # --- marking text centred on package ---
            mat = textured_mat(f"mark-{ref}", text_png(text))
            corners = [shifted(c, gu, gup, -w/2, -hh/2), shifted(c, gu, gup, w/2, -hh/2),
                       shifted(c, gu, gup, w/2, hh/2), shifted(c, gu, gup, -w/2, hh/2)]
            quad(f"MARK-{ref}", corners, y, mat, textured=True)
        if mode in ("text", "underline"):
            # --- underline on the text baseline (or centred if no text) ---
            t = 0.00007
            off = (hh/2 + 0.00010) if bottom else -(hh/2 + 0.00010)
            uc = shifted(c, gu, gup, 0, off if mode == "text" else 0)
            L = w*0.92 if mode == "text" else lu*0.6/1000
            corners = [shifted(uc, gu, gup, -L/2, -t/2), shifted(uc, gu, gup, L/2, -t/2),
                       shifted(uc, gu, gup, L/2, t/2), shifted(uc, gu, gup, -L/2, t/2)]
            quad(f"UNDERLINE-{ref}", corners, y + (0.00001 if bottom else -0.00001), line_mat)
        # --- pin-1 dot near the pin-1 corner (dot-mode parts only) ---
        if mode == "dot":
            ox, oz = px/1000 - c[0], py/1000 - c[1]
            du = max(-lu/2000 + 0.00018, min(lu/2000 - 0.00018, ox*gu[0] + oz*gu[1]))
            dup = max(-lup/2000 + 0.00018, min(lup/2000 - 0.00018, ox*gup[0] + oz*gup[1]))
            dc = shifted(c, gu, gup, du, dup)
            s = min(max(0.16*min(lu, lup), 0.18), 0.42)/1000
            mat = textured_mat(f"dot-{ref}", text_png("", dot=True))
            corners = [shifted(dc, gu, gup, -s/2, -s/2), shifted(dc, gu, gup, s/2, -s/2),
                       shifted(dc, gu, gup, s/2, s/2), shifted(dc, gu, gup, -s/2, s/2)]
            quad(f"PIN1DOT-{ref}", corners, y + (0.00002 if bottom else -0.00002), mat, textured=True)
        # --- DZ1 cathode bar: across the body near the cathode (north) end ---
        if ref == "DZ1":
            bc = shifted(c, gu, gup, lu/2000 - 0.00020, 0)
            L2, t2 = lup*0.72/1000, 0.00009
            corners = [shifted(bc, gu, gup, -t2/2, -L2/2), shifted(bc, gu, gup, t2/2, -L2/2),
                       shifted(bc, gu, gup, t2/2, L2/2), shifted(bc, gu, gup, -t2/2, L2/2)]
            quad("BAR-DZ1-K", corners, y + 0.00003, line_mat)
        print(f"{ref}: {'bottom' if bottom else 'top'} text='{text}' read={u} y={y*1000:.2f}mm")

    j["buffers"][0]["byteLength"] = len(buf)
    js = json.dumps(j, separators=(",", ":")).encode()
    while len(js) % 4: js += b" "
    while len(buf) % 4: buf.append(0)
    out = (b"glTF" + struct.pack("<II", 2, 12 + 8 + len(js) + 8 + len(buf))
           + struct.pack("<I", len(js)) + b"JSON" + js
           + struct.pack("<I", len(buf)) + b"BIN\x00" + bytes(buf))
    open(outp, "wb").write(out)
    print(f"wrote {outp} ({len(out)} bytes)")

if __name__ == "__main__":
    main()
