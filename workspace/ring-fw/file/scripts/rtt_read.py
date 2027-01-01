#!/usr/bin/env python3
"""Read SEGGER RTT logs from a BG27 (ring / DK2602A) over the J-Link.

Standalone counterpart of the RTT Viewer for this firmware: firmware
logs go to RTT channel 0 over SWD (the ring has no UART/VCOM), and this
script drains that buffer to stdout as lines arrive.

Usage (from code/firmware):
  python scripts\\rtt_read.py                      # first J-Link found, until Ctrl+C
  python scripts\\rtt_read.py --serialno 440310138 # pick a specific probe
  python scripts\\rtt_read.py --duration 20        # read 20 s, then exit 0
  python scripts\\rtt_read.py --elf studio\\ring_hw_tests\\cmake_gcc\\build\\base\\ring_hw_tests.out

How it works: connects with pylink (JLink_x64.dll from the SLT install),
locates the _SEGGER_RTT control block (ELF symbol, else SRAM scan for
the "SEGGER RTT" id), then polls the channel-0 up-buffer descriptor,
prints unconsumed bytes, and advances RdOff. Exit codes: 0 on clean
stop, duration reached, or target/J-Link disconnect after connecting
(the disconnect is logged to stderr); 2 when no probe/target/RTT is
found at connect time. Requires: pip install pylink-square
"""
import argparse
import os
import struct
import sys
import time
from pathlib import Path


def log_err(msg):
    print(f"[rtt] {msg}", file=sys.stderr, flush=True)


def elf_symbol(path, name):
    """Value of an ELF32 symbol (e.g. _SEGGER_RTT), or None."""
    try:
        d = Path(path).read_bytes()
    except OSError:
        return None
    if len(d) < 52 or d[:4] != b"\x7fELF" or d[4] != 1:
        return None
    e_shoff = struct.unpack_from("<I", d, 0x20)[0]
    e_shentsize, e_shnum = struct.unpack_from("<HH", d, 0x2E)
    for i in range(e_shnum):
        off = e_shoff + i * e_shentsize
        fields = struct.unpack_from("<IIIIIIIIII", d, off)
        s_type, s_offset, s_size, s_link = fields[1], fields[4], fields[5], fields[6]
        s_entsize = fields[9]
        if s_type != 2 or not s_entsize:  # SHT_SYMTAB
            continue
        str_off = e_shoff + s_link * e_shentsize
        strtab = struct.unpack_from("<IIIIIIIIII", d, str_off)
        str_base, str_size = strtab[4], strtab[5]
        for j in range(s_size // s_entsize):
            sym = struct.unpack_from("<IIIBBH", d, s_offset + j * s_entsize)
            if sym[0] >= str_size:
                continue
            start = str_base + sym[0]
            end = d.find(b"\x00", start)
            if d[start:end].decode("utf-8", "replace") == name:
                return sym[1]
    return None


def find_dll():
    roots = [Path(os.environ.get("USERPROFILE", "~")).expanduser()
             / ".silabs" / "slt" / "installs" / "archive"]
    for root in roots:
        for hit in sorted(root.glob("exx32-*/JLink_x64.dll")):
            return str(hit)
    return None


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--serialno", default=None,
                    help="J-Link serial number (default: first probe found)")
    ap.add_argument("--device", default="CORTEX-M33",
                    help="J-Link device name (default: %(default)s generic; "
                         "the exx32 DLL has no BG27 entry)")
    ap.add_argument("--elf", default=None,
                    help="firmware ELF to take the _SEGGER_RTT address from")
    ap.add_argument("--cb", default=None,
                    help="RTT control block address, hex (overrides --elf/scan)")
    ap.add_argument("--duration", type=float, default=0.0,
                    help="stop after N seconds (default: 0 = until Ctrl+C/disconnect)")
    ap.add_argument("--poll", type=float, default=0.1,
                    help="poll interval seconds (default: %(default)s)")
    args = ap.parse_args()

    try:
        import pylink
    except ImportError:
        log_err("ERROR pylink not installed: pip install pylink-square")
        return 2

    dll = find_dll()
    if dll:
        try:
            os.add_dll_directory(str(Path(dll).parent))
        except Exception:
            pass
        os.environ["PATH"] = str(Path(dll).parent) + ";" + os.environ.get("PATH", "")

    j = pylink.JLink()
    connected = False
    start = time.time()
    try:
        j.open(args.serialno) if args.serialno else j.open()
        j.connect(args.device, verbose=False)
        connected = True
        try:
            j.set_speed(4000)
        except Exception:
            pass
        # Resume the core if connecting left it halted (DHCSR S_HALT bit 17;
        # write DBGKEY | C_DEBUGEN with C_HALT=0 to run again).
        try:
            dhcsr = struct.unpack("<I", bytes(j.memory_read(0xE000EDF0, 4)))[0]
            if dhcsr & (1 << 17):
                j.memory_write(0xE000EDF0, struct.pack("<I", 0xA05A0001))
        except Exception:
            pass

        cb = int(args.cb, 0) if args.cb else None
        if cb is None and args.elf:
            cb = elf_symbol(args.elf, "_SEGGER_RTT")
        if cb is None:  # scan SRAM for the control-block id string
            for base in range(0x20000000, 0x20010000, 0x1000):
                try:
                    chunk = bytes(j.memory_read(base, 0x1000))
                except Exception:
                    chunk = b""
                k = chunk.find(b"SEGGER RTT\x00")
                if k >= 0:
                    cb = base + k
                    break
        if cb is None:
            log_err("ERROR RTT control block not found "
                    "(no SEGGER RTT in firmware, or target not running this image)")
            return 2

        log_err(f"connected: reading RTT @0x{cb:08x} "
                f"device={args.device}" + (f" serialno={args.serialno}" if args.serialno else "")
                + (" (until Ctrl+C)" if args.duration <= 0 else f" for {args.duration:g}s"))

        while True:
            if args.duration > 0 and time.time() - start >= args.duration:
                log_err("duration reached, exiting")
                return 0
            head = bytes(j.memory_read(cb, 48))
            if head[:10] != b"SEGGER RTT":
                time.sleep(args.poll)  # firmware has not initialised RTT yet
                continue
            _name, buf, size, wr, rd, _flags = struct.unpack_from("<IIIIII", head, 24)
            if not buf or size == 0 or size > 65536 or rd >= size or wr >= size:
                time.sleep(args.poll)
                continue
            if wr == rd:
                time.sleep(args.poll)
                continue
            if wr > rd:
                data = bytes(j.memory_read(buf + rd, wr - rd))
            else:
                data = bytes(j.memory_read(buf + rd, size - rd)) + \
                    bytes(j.memory_read(buf, wr))
            if data:
                sys.stdout.write(data.decode("utf-8", "replace"))
                sys.stdout.flush()
                j.memory_write(cb + 40, struct.pack("<I", wr))  # advance RdOff
            else:
                time.sleep(args.poll)
    except KeyboardInterrupt:
        log_err("stopped by user, exiting")
        return 0
    except Exception as e:
        if connected:
            # Disconnect after a successful connect (probe pulled, target
            # reset away, USB dropped): log it and exit clean -- callers
            # such as build-flash treat this as a normal end of stream.
            log_err(f"ERROR disconnected: {type(e).__name__}: {e}")
            return 0
        log_err(f"ERROR no J-Link target: {type(e).__name__}: {e}")
        return 2
    finally:
        try:
            j.close()
        except Exception:
            pass


if __name__ == "__main__":
    sys.exit(main())
