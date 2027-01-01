"""mould_refit_view.py — give mould.FCStd a camera + visibility (mould variant of refit_view).

`freecadcmd shell\\build_mould.py` saves **without a GuiDocument**; opening shows a
blank view until *Fit all*. Run once after a headless build:

    "C:\\Program Files\\FreeCAD 1.1\\bin\\FreeCAD.exe" shell\\mould_refit_view.py

Shows `Base` + `Cap`, hides `MouldMeta`, frames axonometric, saves, quits.
Base and Cap sit on opposite halves of z, so both are visible as one mould.
"""
import sys

import FreeCAD as App
import FreeCADGui as Gui

P = r"C:\Users\t11zw\OneDrive\Documents\projects\pilOt\shell\mould.FCStd"
SHOW = {"Base", "Cap"}
COLORS = {"Base": (0.85, 0.55, 0.25), "Cap": (0.25, 0.55, 0.85)}

doc = App.openDocument(P)
for o in doc.Objects:
    vp = o.ViewObject
    if vp is None:
        continue
    vp.Visibility = o.Name in SHOW
    if o.Name in COLORS:
        try:
            vp.ShapeColor = COLORS[o.Name]
            vp.LineColor = (0.12, 0.12, 0.12)
        except Exception as exc:
            print("colour failed:", exc)

Gui.ActiveDocument.ActiveView.viewAxonometric()
Gui.ActiveDocument.ActiveView.fitAll()
doc.save()
print("saved with GuiDocument:", doc.Name)
Gui.getMainWindow().close()
sys.exit(0)
