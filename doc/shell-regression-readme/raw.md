# regression — known-bad parts for `thick3d.py`

**Nothing in this folder is a deliverable. Do not upload it to PCBWay.**

## `rev6.step`

The rev6 inner shell: the 1.02 mm build that PCBWay rejected because of the rim/sleeve
corner web. It is kept only so `thick3d.py --selftest` can prove the gate still *finds* the
defect after any change to the filters.

| | |
|---|---|
| file | `rev6.step` |
| size | 3,802,753 B |
| SHA-256 | `CA6C5A19043BCB47151F9DE9A5AAFA5E46BC2106B739E45344D7420CD0CC66B8` |
| volume | 1074.6 mm³ |
| faces | 2,444 |
| known defect | rim/sleeve corner web, **0.377 mm** between the sleeve face at \|z\| 4.62 and the rim's inner face at `r_outer − 0.20` |

The web joins two **perpendicular** faces, which is why a normal-ray probe never saw it and
why `thick3d.py` exists (see `../README.md`, *Wall audit*).

## What `--selftest` must read on it

| method | reading | why |
|---|---|---|
| (a) face pairs | **0.348** | the rim's inner face is a 360-gon, so a face-pair chord can cut the 0.377 web **diagonally in θ** (0.5°) and read 0.348. A true chord through material; it is kept and documented, not filtered. |
| (b) exact sections | **0.375** | the reference: 0.375–0.378 at every θ. |

The accepted band is **0.30–0.39**. A reading above 0.39 means the gate went blind to the
web; a reading below 0.30 means a filter started inventing sub-floor walls.

## Running it

```
"C:\Program Files\FreeCAD 1.1\bin\python.exe" thick3d.py --selftest
```

`thick3d.py` looks for `regression/rev6.step` first and falls back to the older
`inner_shell.rev6.step` beside it, so an old checkout still works.
