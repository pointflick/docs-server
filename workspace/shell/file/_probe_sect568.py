"""Print the raw cross-section near the 0.568 chord: is there a 0.57 sliver or a 1.7 rim?"""
import thick3d as T

shp, sol = T.load_solid("inner_shell.step")

for th in (201.0, 202.5, 204.0):
    segs, (ux, uy) = T.section_segments(sol, th)
    print("\n=== theta %.1f  %d segments ===" % (th, len(segs)))
    for a, b in sorted(segs, key=lambda s: (min(s[0][1], s[1][1]), min(s[0][0], s[1][0]))):
        if abs(a[1]) > 6 and abs(b[1]) > 6:
            continue
        print("   r %7.3f -> %7.3f   z %+7.3f -> %+7.3f  (%s)"
              % (a[0], b[0], a[1], b[1],
                 "r" if abs(a[0] - b[0]) > abs(a[1] - b[1]) else "z"))
    cand, n = T.section_candidates(sol, th, max_scan=1.05)
    print("  candidates < 1.05:", len(cand))
    for d, qa, qb, _a1, _a2 in cand[:8]:
        print("    %.3f  r%7.3f z%+6.2f -> r%7.3f z%+6.2f" % (d, qa[0], qa[1], qb[0], qb[1]))
