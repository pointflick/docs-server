"""For the offending sections, print each chord with its midpoint clearance ratio."""
import math

import thick3d as T

shp, sol = T.load_solid("inner_shell.step")
shp6, sol6 = T.load_solid("inner_shell.rev6.step")

for tag, s, ths in (("rev7", sol, (13.0, 38.9, 86.0, 106.0, 130.0, 154.0, 180.5, 194.0)),
                    ("rev6", sol6, (0.0, 90.0))):
    for th in ths:
        segs, _uv = T.section_segments(s, th)
        cand, nseg = T.section_candidates(s, th, max_scan=1.05)
        print("\n%s theta %.1f  %d edges  kept %d" % (tag, th, nseg, len(cand)))
        # raw chords without the ratio test, for comparison
        raw = []
        for i in range(len(segs)):
            A = segs[i]
            for j in range(i + 1, len(segs)):
                B = segs[j]
                if any(math.hypot(p[0] - q[0], p[1] - q[1]) < T.SHARE_TOL
                       for p in A for q in B):
                    continue
                d, qa, qb = T.seg_closest(A, B)
                if d <= 1e-7 or d > 1.05:
                    continue
                mid = (0.5 * (qa[0] + qb[0]), 0.5 * (qa[1] + qb[1]))
                clr = T._pt_segs_dist(mid, segs)
                inside = (all(T._pt_segs_dist((qa[0] + (qb[0] - qa[0]) * t,
                                               qa[1] + (qb[1] - qa[1]) * t), segs) > 1e-5
                               and T.seg_inside2d((qa[0] + (qb[0] - qa[0]) * t,
                                                   qa[1] + (qb[1] - qa[1]) * t), segs)
                               for t in (0.25, 0.5, 0.75)))
                raw.append((d, qa, qb, clr, clr / d, inside))
        raw.sort()
        for d, qa, qb, clr, ratio, ins in raw[:6]:
            print("   raw %.3f  r%7.3f z%+6.2f -> r%7.3f z%+6.2f  clear %.3f "
                  "ratio %.2f  inside %s  %s"
                  % (d, qa[0], qa[1], qb[0], qb[1], clr, ratio, ins,
                     "KEPT" if ins and ratio >= T.CLEAR_RATIO else "drop"))
