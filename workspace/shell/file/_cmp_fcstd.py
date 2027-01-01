"""Compare the FCStd before/after the GUI refit: shapes must be unchanged."""
import os

import FreeCAD
import Part

HERE = r"C:\Users\t11zw\OneDrive\Documents\projects\pilOt\shell"
OLD = os.path.join(os.environ["TEMP"], "inner_shell.before-refit.FCStd")
NEW = os.path.join(HERE, "inner_shell.FCStd")


def report(tag, path):
    doc = FreeCAD.openDocument(path)
    out = {}
    for obj in doc.Objects:
        if getattr(obj, "Built", ""):
            print("%s Built: %s" % (tag, obj.Built))
        if getattr(obj, "Shape", None) is not None and obj.Shape.Solids:
            s = obj.Shape
            bb = s.BoundBox
            out[obj.Name] = (s.Volume, len(s.Faces), len(s.Edges), len(s.Solids),
                             s.isValid(), round(bb.XLength, 6), round(bb.YLength, 6),
                             round(bb.ZLength, 6))
    FreeCAD.closeDocument(doc.Name)
    return out


a = report("before", OLD)
b = report("after ", NEW)
print("\nobjects:", sorted(a))
for name in sorted(a):
    print("%-14s %s" % (name, "identical" if a[name] == b[name] else
                        "CHANGED\n  before %s\n  after  %s" % (a[name], b[name])))
print("\nall shapes identical:", a == b)
s = b.get("InnerShell")
if s:
    print("InnerShell: %.3f mm3, %d faces, valid %s, bbox %.2f x %.2f x %.2f" % s)
