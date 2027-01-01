"""refit_view.py — give inner_shell.FCStd a camera and sensible visibility.

`freecadcmd build_inner_shell.py` saves the document **without a GuiDocument**, so the
file has no camera and no per-object visibility; opening it shows a blank view until you
press *Fit all*.  Run this once after a headless build:

    "C:\\Program Files\\FreeCAD 1.1\\bin\\FreeCAD.exe" shell\\refit_view.py

It opens the document, shows only `InnerShell` (the references stay in the tree, hidden),
frames it axonometric, saves, and quits.
"""
import sys

import FreeCAD as App
import FreeCADGui as Gui

P = r"C:\Users\t11zw\OneDrive\Documents\projects\pilOt\shell\inner_shell.FCStd"
SHOW = "InnerShell"

doc = App.openDocument(P)
for o in doc.Objects:
    vp = o.ViewObject
    if vp is None:
        continue
    vp.Visibility = (o.Name == SHOW)
    if o.Name == SHOW:
        try:
            vp.ShapeColor = (0.78, 0.78, 0.80)
            vp.LineColor = (0.15, 0.15, 0.15)
        except Exception as exc:
            print("colour failed:", exc)

Gui.ActiveDocument.ActiveView.viewAxonometric()
Gui.ActiveDocument.ActiveView.fitAll()
doc.save()
print("saved with GuiDocument:", doc.Name)
Gui.getMainWindow().close()
sys.exit(0)
