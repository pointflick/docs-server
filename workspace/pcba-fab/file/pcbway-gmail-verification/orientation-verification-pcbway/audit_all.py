import pcbnew
b=pcbnew.LoadBoard(r"C:\Users\t11zw\OneDrive\Documents\projects\pilOt\kicad\tx-ir\ring\ring\ring.kicad_pcb")
rows=[]
for fp in b.GetFootprints():
    ref=str(fp.GetReference()); lib=str(fp.GetFPID().GetLibItemName())
    pads=[]
    for p in fp.Pads():
        sz=p.GetSize(); gp=p.GetPosition(); lp=p.GetFPRelativePosition()
        pads.append((p.GetNumber(), round(pcbnew.ToMM(sz.x),3), round(pcbnew.ToMM(sz.y),3),
                     round(pcbnew.ToMM(lp.x),3), round(pcbnew.ToMM(lp.y),3), p.GetNetname()))
    rows.append((ref,lib,'', str(fp.GetOrientationDegrees()), pads))
for ref,lib,lay,ori,pads in sorted(rows):
    print(f"{ref:6s} {lib:28s} ori={ori:>10s} npads={len(pads)}")
    for pd in pads[:14]:
        print(f"    {pd}")
    if len(pads)>14: print(f"    ... +{len(pads)-14}")
