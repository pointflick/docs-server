#!/usr/bin/env python3
"""Quick SWD sanity check for the ring bring-up (SEGGER J-Link, DBG1015A).

Separates the three failure layers that Commander reports only as
"InitTarget() returned with error code -1 / Could not connect to target":

  1. probe USB/driver   -> can pylink open the J-Link at all
  2. VTARGET / power    -> the probe's VTARGET sense voltage in mV
  3. SWD target         -> does a generic CORTEX-M33 connect answer?
                           (no EFR32 device script involved)

Usage (from code/firmware):
  python scripts\\jlink_check.py                  # first probe found
  python scripts\\jlink_check.py --serialno 440376045
  python scripts\\jlink_check.py --speed 1000
Exit: 0 = SWD target answered, 2 = probe not opened, 3 = probe ok but no
SWD target. Needs: pip install pylink-square (same as rtt_read.py).
"""
import argparse
import os
import sys
from pathlib import Path


def _find_dll():
    root = Path(os.environ.get("USERPROFILE", "~")).expanduser() / ".silabs" / "slt" / "installs" / "archive"
    for hit in sorted(root.glob("exx32-*/JLink_x64.dll")):
        return str(hit)
    return None


def main():
    ap = argparse.ArgumentParser(description="J-Link / SWD sanity check")
    ap.add_argument("--serialno", default=None)
    ap.add_argument("--speed", type=int, default=1000, help="SWD clock kHz (default 1000)")
    args = ap.parse_args()
    try:
        import pylink
    except ImportError:
        print("[jlink] ERROR: pylink not installed (pip install pylink-square)")
        return 2
    dll = _find_dll()
    if dll:
        try:
            os.add_dll_directory(str(Path(dll).parent))
        except Exception:
            pass
        os.environ["PATH"] = str(Path(dll).parent) + ";" + os.environ.get("PATH", "")
    j = pylink.JLink()
    rc = 2
    try:
        j.open(args.serialno) if args.serialno else j.open()
        try:
            fw = j.firmware_version
        except Exception:
            fw = "?"
        print(f"[jlink] probe opened ({fw})" + (f" serial {args.serialno}" if args.serialno else ""))
        vt = None
        try:
            hs = j.hardware_status
            vt = getattr(hs, "VTarget", None)
        except Exception:
            pass
        if vt is not None:
            print(f"[jlink] VTARGET sense = {vt} mV (ring 3V rail: expect ~3000 mV)")
            if vt < 1700:
                print("[jlink]   -> too low: ring not powered, or VTARGET wire not on J2.1 (3V)")
            elif vt > 3150:
                print("[jlink]   -> above 3.0 V: DBG1015A sourcing 3.3 V is ON (press button >1 s to turn OFF when J1 5 V/cell powers the ring)")
            elif vt > 2700:
                print("[jlink]   -> power looks right (3.0 V rail)")
        try:
            j.set_speed(args.speed)
        except Exception:
            pass
        try:
            j.halt()
        except Exception:
            pass
        ok = False
        try:
            j.connect("CORTEX-M33", verbose=False)
            ok = True
        except Exception as e:
            err = str(e) or type(e).__name__
        if ok:
            print("[jlink] SWD target answered (CORTEX-M33 connect OK)")
            try:
                pc = j.register_read(15)
                print(f"[jlink] core PC = 0x{pc:08x}")
            except Exception:
                pass
            rc = 0
        else:
            print(f"[jlink] probe ok, but the SWD target did NOT answer: {err}")
            print("[jlink]   check: J2 order left to right = TP2(RESET) | 1 3V | 2 SWCLK | 3 SWDIO | 4 GND;")
            print("[jlink]          4 leads actually touching the pads, GND continuity, SWCLK/SWDIO not swapped,")
            print("[jlink]          and 3V ~ 3.0 V between J2.1 and J2.4")
            rc = 3
    except Exception as e:
        print(f"[jlink] ERROR: cannot open J-Link probe: {type(e).__name__}: {e}")
        rc = 2
    finally:
        try:
            j.close()
        except Exception:
            pass
    return rc


if __name__ == "__main__":
    sys.exit(main())
