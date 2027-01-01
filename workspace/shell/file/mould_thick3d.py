"""mould_thick3d.py — run the SAME `thick3d.py` wall audit on the mould, floor 1.1 mm.

User requirement: ensure ALL walls > 1.1 mm.  thick3d's inner-shell default floor is
MIN_WALL = 1.02 (PCBWay print); here we set MIN_WALL = 1.1 and audit BOTH mould bodies.

    "C:\\Program Files\\FreeCAD 1.1\\bin\\python.exe" shell\\mould_thick3d.py
        shell/mould_Base.step shell/mould_Cap.step

Or one part per call.  Exit 0 if every wall >= 1.1 - 5e-3.  Same three methods
(face-pair, exact radial sections, +fan with --fan) as `shell/thick3d.py`; nothing
re-tuned.  Run after `freecadcmd shell\\build_mould.py`.
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import thick3d  # noqa: E402

MIN_WALL = 1.1

def main(argv):
    thick3d.MIN_WALL = MIN_WALL
    if not argv:
        argv = [os.path.join(HERE, "mould_Base.step"),
                os.path.join(HERE, "mould_Cap.step")]
    rc = 0
    for path in argv:
        print("=" * 72)
        r = thick3d.main([path, "--fan"] if os.environ.get("MOULD_FAN") else [path])
        rc = rc or r
    print("=" * 72)
    print("mould floor %.2f -> %s" % (MIN_WALL, "PASS" if rc == 0 else "FAIL"))
    return rc

if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
