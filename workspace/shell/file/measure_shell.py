"""Re-measure the released shell for the README's process table."""
import os
import sys
from collections import Counter

import FreeCAD  # noqa: F401
import Part

HERE = os.path.dirname(os.path.abspath(__file__))
STEP = os.path.join(HERE, "inner_shell.step")
STL = os.path.join(HERE, "inner_shell.stl")

shp = Part.Shape()
shp.read(STEP)
sol = shp.Solids[0]
bb = shp.BoundBox
print("STEP %d B" % os.path.getsize(STEP))
print("volume %.1f mm3 | solids %d | valid %s" % (shp.Volume, len(shp.Solids), shp.isValid()))
print("bbox %.2f x %.2f x %.2f" % (bb.XLength, bb.YLength, bb.ZLength))

# tessellate for areas and a facet count comparable to the STL
verts, facets = sol.tessellate(0.05)
down = up = 0.0
down_parts = Counter()
for f in facets:
    a, b, c = (verts[i] for i in f)
    u = b - a
    v = c - a
    n = u.cross(v)
    area = n.Length / 2.0
    if area <= 0:
        continue
    nz = n.z / (2.0 * area)
    if nz <= -0.9:
        down += area
        z = round((a.z + b.z + c.z) / 3.0, 2)
        down_parts[z] += area
    elif nz >= 0.9:
        up += area
print("tessellation: %d triangles" % len(facets))
print("down-facing %.0f mm2 | up-facing %.0f mm2" % (down, up))
for z, a in sorted(down_parts.items()):
    print("  down z %+.2f : %5.1f mm2" % (z, a))

# ASCII STL: facet count and edge sharing
tri = []
with open(STL, "r") as fh:
    cur = []
    for line in fh:
        s = line.strip()
        if s.startswith("vertex"):
            cur.append(tuple(round(float(x), 5) for x in s.split()[1:4]))
            if len(cur) == 3:
                tri.append(tuple(cur))
                cur = []
edges = Counter()
for a, b, c in tri:
    for p, q in ((a, b), (b, c), (c, a)):
        edges[tuple(sorted((p, q)))] += 1
once = sum(1 for n in edges.values() if n == 1)
more = sum(1 for n in edges.values() if n > 2)
print("STL %d B | %d facets | %d edges | used-once %d | >2 %d"
      % (os.path.getsize(STL), len(tri), len(edges), once, more))
