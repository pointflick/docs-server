#!/usr/bin/env python3
"""Flash a BG27 image over Bluetooth from this computer (ring BLE OTA).

Talks to the ring OTA receiver on FFE1 (tests 4/5/8, see app/ring_ble.h):
  text:  OTA HELLO | OTA BEGIN <size> <crc32> | OTA END | OTA STATUS
  bin :  'D' <offset u32le> <len u8> <payload>   (page-aligned chunks)
The device writes the image into its staging slot, verifies CRC, marks it
pending and resets; the stager (0x08000000) installs it into the app slot.
The target must already run an OTA-capable image (test 4, 5 or 8 flashed
once over SWD — build-flash.ps1 installs stager+app together).

Usage (from code/firmware):
  python scripts\\ble_ota.py                                   # default app.bin / first of T8/T4/T5
  python scripts\\ble_ota.py --file <image.bin|.hex>
  python scripts\\ble_ota.py --name pilOt-RING-T4 --file <...>
Needs: pip install bleak
"""
import argparse
import asyncio
import binascii
import pathlib
import struct
import sys

FFE1 = "0000ffe1-0000-1000-8000-00805f9b34fb"
PAGE = 8192


def load_image(path: pathlib.Path) -> bytes:
    data = path.read_bytes()
    if data[:1] != b":":
        return data
    mem = {}
    upper = 0
    for line in data.decode("ascii", "replace").splitlines():
        line = line.strip()
        if not line.startswith(":"):
            continue
        rec = bytes.fromhex(line[1:])
        ln, addr, typ = rec[0], struct.unpack(">H", rec[1:3])[0], rec[3]
        body = rec[4:4 + ln]
        if typ == 0x00:
            for i, b in enumerate(body):
                mem[upper + addr + i] = b
        elif typ == 0x04:
            upper = struct.unpack(">H", body[:2])[0] << 16
        elif typ == 0x02:
            upper = struct.unpack(">H", body[:2])[0] << 4
        elif typ == 0x01:
            break
    lo, hi = min(mem), max(mem)
    img = bytearray(b"\xff" * (hi - lo + 1))
    for a, b in mem.items():
        img[a - lo] = b
    print(f"[ota] hex image {path.name}: {len(img)} bytes @0x{lo:08x}")
    return bytes(img)


async def main():
    ap = argparse.ArgumentParser(description="BLE OTA uploader for the ring BG27 (FFE1 OTA protocol)")
    ap.add_argument("--file", default=None, help="image .bin/.hex (default: studio app.bin, else app.hex)")
    ap.add_argument("--name", default=None, help="device name (default: first of pilOt-RING-T8/T4/T5 found)")
    ap.add_argument("--address", default=None, help="BLE address (overrides --name)")
    ap.add_argument("--timeout", type=float, default=30.0, help="per-reply timeout s (default 30)")
    ap.add_argument("--wait-free", type=float, default=0.0, metavar="SECONDS",
                    help="wait up to SECONDS for the target to be advertising before connecting "
                         "(the current firmware advertises only while unconnected; a phone-held "
                         "link therefore blocks a PC upload until it disconnects)")
    args = ap.parse_args()

    from bleak import BleakClient, BleakScanner

    async def find_target(names, timeout):
        found = await BleakScanner.discover(timeout=timeout)
        by_name = {d.name: d for d in found if d.name}
        for n in names:
            if n in by_name:
                return by_name[n], n
        return None, None

    proj = pathlib.Path(__file__).resolve().parent.parent / "studio" / "ring_hw_tests"
    fpath = pathlib.Path(args.file) if args.file else None
    if fpath is None:
        for cand in (proj / "cmake_gcc/build/base/ring_hw_tests_app.bin",
                     proj / "cmake_gcc/build/base/ring_hw_tests.hex"):
            if cand.exists():
                fpath = cand
                break
    if fpath is None or not fpath.exists():
        print(f"[ota] ERROR image not found: {fpath or '(no default)'} — build first (build-flash.ps1 -Test 4/5/8)")
        return 2
    img = load_image(fpath)
    crc = binascii.crc32(img) & 0xFFFFFFFF
    print(f"[ota] image {fpath.name}: {len(img)} bytes crc32=0x{crc:08x}")

    dev = None
    if args.address:
        dev = await BleakScanner.find_device_by_stream(lambda d, a: str(d.address) == args.address, timeout=15)
    else:
        names = [args.name] if args.name else ["pilOt-RING-T8", "pilOt-RING-T4", "pilOt-RING-T5"]
        dev, matched = await find_target(names, 15)
        if dev is None and args.wait_free > 0:
            print(f"[ota] {names} not advertising (phone connected?); waiting up to {args.wait_free:g}s "
                  "for it to disconnect and re-advertise...", flush=True)
            deadline = asyncio.get_running_loop().time() + args.wait_free
            while dev is None and asyncio.get_running_loop().time() < deadline:
                await asyncio.sleep(3)
                dev, matched = await find_target(names, 10)
        if dev is None:
            print(f"[ota] ERROR none of {names} seen in scan")
            if args.wait_free <= 0:
                print("[ota] hint: while a phone is connected the BG27 is not advertising; disconnect the phone "
                      "or rerun with --wait-free 180 (scripts\\ble-flash-wait-free.ps1)")
            return 2
        print(f"[ota] found {matched} ({dev.address})")
    if dev is None:
        print("[ota] ERROR device not found")
        return 2

    queue: asyncio.Queue = asyncio.Queue()

    def on_notify(_sender, data):
        queue.put_nowait(bytes(data))

    def is_noise(s):
        return s.startswith("t5 up=") or s.startswith("pong")

    def drain_err():
        """Pop queued notifications without waiting; return an ERR text if any."""
        while True:
            try:
                raw = queue.get_nowait()
            except asyncio.QueueEmpty:
                return None
            s = raw.decode("utf-8", "replace")
            if s.startswith("ERR"):
                return s

    async def wait_reply(want, timeout):
        """Next notify starting with `want`; returns text (or an ERR text) or None on timeout."""
        t0 = asyncio.get_running_loop().time()
        while True:
            remain = timeout - (asyncio.get_running_loop().time() - t0)
            if remain <= 0:
                return None
            try:
                raw = await asyncio.wait_for(queue.get(), remain)
            except asyncio.TimeoutError:
                return None
            s = raw.decode("utf-8", "replace")
            if is_noise(s):
                continue                      # test5 beacon/pong noise
            if s.startswith("ERR") or s.startswith(want):
                return s

    async def wait_ack(offset, timeout):
        """Wait until the device acknowledges `offset`; skip older OK acks."""
        want = f"OK {offset}"
        t0 = asyncio.get_running_loop().time()
        while True:
            remain = timeout - (asyncio.get_running_loop().time() - t0)
            if remain <= 0:
                return None
            try:
                raw = await asyncio.wait_for(queue.get(), remain)
            except asyncio.TimeoutError:
                return None
            s = raw.decode("utf-8", "replace")
            if is_noise(s):
                continue
            if s.startswith("ERR") or s == want:
                return s
            # older "OK <offset>" acks are expected while streaming; ignore

    async with BleakClient(dev) as client:
        print(f"[ota] connected, mtu={client.mtu_size}", flush=True)
        await client.start_notify(FFE1, on_notify)
        # NOTE: do NOT read FFE1 to "force" MTU exchange — on this stack a
        # read of the type="user" characteristic drops the link. Windows
        # negotiates MTU ~1 s after connect; poll until it settles.
        for _ in range(25):
            if client.mtu_size > 23:
                break
            await asyncio.sleep(0.2)
        print(f"[ota] mtu after exchange = {client.mtu_size}", flush=True)
        # Frame = 6-byte header + payload. Measured on Windows/DK: a Write
        # Request whose ATT value is <= 121 B (115 B payload + 6 B header)
        # completes in one 30 ms connection interval; 122 B+ costs 4 intervals
        # (120 ms). 115 B is therefore ~4x faster than 238 B despite more frames.
        max_payload = min(client.mtu_size - 3 - 6, 115)
        if max_payload < 8:
            print(f"[ota] ERROR mtu {client.mtu_size} too small for OTA frames")
            return 2
        await client.write_gatt_char(FFE1, b"OTA HELLO", response=True)
        r = await wait_reply("OK OTA HELLO", args.timeout)
        print(f"[ota] HELLO -> {r}")
        if not r:
            print("[ota] ERROR no OTA HELLO reply (is an OTA-capable test 4/5/8 running?)")
            return 2

        # clear any half-finished session from a previous interrupted upload
        await client.write_gatt_char(FFE1, b"OTA ABORT", response=True)
        await wait_reply("OK ABORT", 10)
        await client.write_gatt_char(FFE1, f"OTA BEGIN {len(img)} {crc:08x}".encode(), response=True)
        r = await wait_reply("OK BEGIN", args.timeout + 60)
        print(f"[ota] BEGIN -> {r}")
        if not r:
            return 2

        # Streaming: a Write Request already waits for the ATT response, and
        # notifications arrive in order, so we do NOT wait for every per-chunk
        # "OK <offset>" ack (that cost ~150 ms/chunk = 163 s per 200 KB image).
        # We only sync at page boundaries and on the first chunk of a page:
        # that chunk is held in the device's pend buffer while the previous
        # 8 KB page is programmed, so its ack proves the flush has finished.
        pos = 0
        stalls = 0
        t_start = asyncio.get_running_loop().time()
        sync_waits = []
        while pos < len(img):
            err = drain_err()
            if err:
                print(f"[ota] ERROR device said {err!r} at {pos}/{len(img)} — aborting")
                await client.write_gatt_char(FFE1, b"OTA ABORT", response=True)
                return 2
            room = PAGE - (pos % PAGE)
            plen = min(max_payload, room, len(img) - pos)
            frame = b"D" + struct.pack("<I", pos) + bytes([plen]) + img[pos:pos + plen]
            await client.write_gatt_char(FFE1, frame, response=True)
            expect = pos + plen
            pos = expect
            sync = (pos % PAGE == 0) or (pos == len(img)) or (room == PAGE)
            if sync:
                t_sync = asyncio.get_running_loop().time()
                ack = await wait_ack(expect, 15)
                sync_waits.append(asyncio.get_running_loop().time() - t_sync)
                if ack != f"OK {expect}":
                    if ack and ack.startswith("ERR"):
                        print(f"[ota] ERROR device rejected data at {pos}/{len(img)}: {ack!r}")
                        await client.write_gatt_char(FFE1, b"OTA ABORT", response=True)
                        return 2
                    stalls += 1
                    if stalls > 6:
                        print(f"[ota] ERROR upload stalled at {pos}/{len(img)} after {stalls} resyncs (ack={ack!r}) — aborting")
                        await client.write_gatt_char(FFE1, b"OTA ABORT", response=True)
                        return 2
                    # resync from the device's own offset
                    await client.write_gatt_char(FFE1, b"OTA STATUS", response=True)
                    st = await wait_reply("OTA state=", 10)
                    print(f"[ota] resync at {pos} (ack={ack!r} status={st!r})", flush=True)
                    done = False
                    if st and "offset=" in st:
                        try:
                            newpos = int(st.split("offset=")[1].split()[0])
                            if newpos == expect:
                                done = True; stalls = 0
                            elif 0 <= newpos < len(img):
                                pos = newpos; done = True
                        except ValueError:
                            pass
                    if not done:
                        print(f"[ota] ERROR upload stalled at {pos}/{len(img)}")
                        await client.write_gatt_char(FFE1, b"OTA ABORT", response=True)
                        return 2
                    continue
            if pos % (PAGE * 8) < plen or pos == len(img):
                dt = max(asyncio.get_running_loop().time() - t_start, 0.001)
                print(f"[ota] {pos}/{len(img)} bytes ({100 * pos // len(img)}%, {pos / dt / 1024:.1f} KB/s)", flush=True)

        t_xfer = asyncio.get_running_loop().time() - t_start
        if sync_waits:
            print(f"[ota] data phase {t_xfer:.1f}s, page-sync waits total {sum(sync_waits):.1f}s "
                  f"(max {max(sync_waits):.2f}s over {len(sync_waits)} syncs)", flush=True)
        await client.write_gatt_char(FFE1, b"OTA END", response=True)
        r = await wait_reply("OK END", args.timeout)
        print(f"[ota] END -> {r}")
        r2 = await wait_reply("OK END crc=", 10)   # second notify: "... REBOOTING into stager"
        print(f"[ota] {r2 or '(no reboot notice; device may have reset)'}" + (f" rebooting={('REBOOTING' in r2)}" if r2 else ""))
        await asyncio.sleep(2)
    print("[ota] PASS — image installed by the stager on reset; reconnect/scan to see the new firmware")
    return 0


if __name__ == "__main__":
    sys.exit(asyncio.run(main()))
