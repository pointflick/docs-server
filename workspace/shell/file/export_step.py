"""Re-export inner_shell.step / .stl from inner_shell.FCStd.

    "C:\\Program Files\\FreeCAD 1.1\\bin\\freecadcmd.exe" export_step.py [outdir]

Pass `outdir` to write somewhere else (a temp copy to compare against, a variant)
instead of over the released files.

Why this exists: `build_inner_shell.py` exports the STEP in the same session that
builds the shape.  If the document is later edited by hand (or the STEP is lost),
this re-exports from the saved shape using the same call the build uses
(`Shape.exportStep`), so the vendor file still matches the FCStd.

A re-export is *not* byte-identical to the build's export: the shape goes through
a BRep save/restore, so a thousand lines come back with last-bit noise (`-0.` ->
`0.`).  Geometry is unchanged - the script prints volume, area, face count, bbox
and both SHA-256s so the difference can be checked, not assumed.  The old files
are copied to %TEMP% first.

Exit code is non-zero if the document does not look like the rev7 1.02 build or if
the STEP comes back with a different volume.
"""
import hashlib
import os
import shutil
import sys
import time

import FreeCAD
import Part

HERE = os.path.dirname(os.path.abspath(__file__))
FCSTD = os.path.join(HERE, "inner_shell.FCStd")
EXPECT_VOLUME = 1205.2          # rev7, closed ends; rev6 was 1074.6
TOL = 0.5                       # mm3; the FCStd/stamp pair is rounded to 0.1


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest().upper()


def read_shape(path):
    shape = Part.Shape()
    shape.read(path)
    return shape


def describe(tag, shape, path):
    bb = shape.BoundBox
    print("%-5s %9d B  sha %s" % (tag, os.path.getsize(path), sha256(path)))
    print("      volume %.3f  area %.3f  solids %d  faces %d  edges %d  valid %s"
          % (shape.Volume, shape.Area, len(shape.Solids), len(shape.Faces),
             len(shape.Edges), shape.isValid()))
    print("      bbox %.3f x %.3f x %.3f"
          % (bb.XLength, bb.YLength, bb.ZLength))


def main():
    if not os.path.exists(FCSTD):
        raise SystemExit("missing %s" % FCSTD)

    # freecadcmd leaves the script path in argv; python does not.
    extra = sys.argv[1:]
    if extra and os.path.abspath(extra[0]) == os.path.abspath(__file__):
        extra = extra[1:]
    outdir = os.path.abspath(extra[0]) if extra else HERE
    step = os.path.join(outdir, "inner_shell.step")
    stl = os.path.join(outdir, "inner_shell.stl")
    os.makedirs(outdir, exist_ok=True)
    print("out ->", outdir, flush=True)

    doc = FreeCAD.openDocument(FCSTD)
    body = None
    for obj in doc.Objects:
        if getattr(obj, "Built", ""):
            print("Built:", obj.Built)
        if getattr(obj, "Shape", None) is not None and obj.Shape.Solids:
            body = body or obj
    if body is None:
        raise SystemExit("no solid object in %s" % FCSTD)

    shape = body.Shape
    print("shape: %s  %.3f mm3" % (body.Name, shape.Volume))
    if abs(shape.Volume - EXPECT_VOLUME) > TOL:
        raise SystemExit("volume %.1f is not the rev7 build (%.1f) - refusing to export"
                         % (shape.Volume, EXPECT_VOLUME))
    if not shape.isValid():
        raise SystemExit("%s is not a valid solid - refusing to export" % body.Name)

    backup = os.path.join(os.environ.get("TEMP", HERE),
                          "pilOt-export-%s" % time.strftime("%Y%m%d-%H%M%S"))
    os.makedirs(backup, exist_ok=True)
    for src in (step, stl):
        if os.path.exists(src):
            shutil.copy2(src, os.path.join(backup, os.path.basename(src)))
    print("backup ->", backup, flush=True)

    print("\n--- before ---")
    if os.path.exists(step):
        describe("STEP", read_shape(step), step)

    shape.exportStep(step)
    shape.exportStl(stl)

    print("\n--- after ---")
    new = read_shape(step)
    describe("STEP", new, step)
    print("STL  %9d B  sha %s" % (os.path.getsize(stl), sha256(stl)))

    print("\nvolume %.3f -> %.3f (d %.6f)"
          % (shape.Volume, new.Volume, new.Volume - shape.Volume))
    ok = (abs(new.Volume - shape.Volume) < 0.1
          and len(new.Faces) == len(shape.Faces)
          and new.isValid())
    print("faces %d -> %d   %s"
          % (len(shape.Faces), len(new.Faces),
             "geometry preserved" if ok else "CHANGED - do not ship"))
    return 0 if ok else 1


# freecadcmd executes this file as a module (`__name__` is the file stem, not
# "__main__"), so there is no __main__ guard: running the file is the interface.
# Flush before exiting - freecadcmd does not flush buffered stdout on SystemExit.
_CODE = main()
sys.stdout.flush()
sys.stderr.flush()
sys.exit(_CODE)
