#!/usr/bin/env python3
# Send a request frame and capture all incoming frames for 5 seconds.
# Usage: python3 capture_temp_frames.py

import serial
import time
import sys

port = '/dev/ttyUSB0'   # adjust for your system
baud = 9600
capture_seconds = 5.0

# The frame you used previously
frame = bytes.fromhex('AA03010011197790')  # header + payload + crc

def crc16(data: bytes) -> int:
    crc = 0xFFFF
    for b in data:
        crc ^= b
        for _ in range(8):
            if (crc & 1) != 0:
                crc >>= 1
                crc ^= 0xA001
            else:
                crc >>= 1
    return crc & 0xFFFF

def fmt_crc(crc_val: int):
    hi = (crc_val >> 8) & 0xFF
    lo = crc_val & 0xFF
    return hi, lo

try:
    s = serial.Serial(port, baud, timeout=0.1)
except Exception as e:
    print("Failed to open serial port:", e)
    sys.exit(1)

print("Sending frame:", frame.hex())
s.write(frame)
s.flush()

start = time.time()
buf = bytearray()

print("Capturing for %.1f seconds..." % capture_seconds)
while time.time() - start < capture_seconds:
    chunk = s.read(256)
    if chunk:
        ts = time.time() - start
        print("[{:.3f}s] recv chunk: {}".format(ts, chunk.hex()))
        buf.extend(chunk)

        # Try to extract AA frames from buffer
        while True:
            idx = buf.find(b'\xAA')
            if idx == -1:
                # no preamble found; drop leading bytes if buffer grows too large
                if len(buf) > 1024:
                    buf.clear()
                break
            if len(buf) < idx + 5:
                # need more header bytes
                break
            payload_len = buf[idx + 2]
            total = 5 + payload_len + 2
            if len(buf) < idx + total:
                # incomplete frame, wait for more bytes
                break
            frame_bytes = bytes(buf[idx:idx+total])
            msg_type = frame_bytes[4]
            payload = frame_bytes[5:5+payload_len]
            crc_idx = idx + total - 2
            # compute CRC on header+payload (exclude last 2 crc bytes)
            computed = crc16(frame_bytes[:total-2])
            hi, lo = fmt_crc(computed)
            # actual CRC bytes as seen in frame
            actual_hi = frame_bytes[-2]
            actual_lo = frame_bytes[-1]
            crc_ok = (actual_hi == hi and actual_lo == lo) or (actual_hi == lo and actual_lo == hi)
            print("  [frame] type=0x{:02x} payload_len={} payload={} crc_ok={}".format(
                msg_type, payload_len, payload.hex(), crc_ok))
            if not crc_ok:
                print("    computed crc: {:02x}{:02x} actual: {:02x}{:02x}".format(hi, lo, actual_hi, actual_lo))
            # Print human-friendly bytes if payload_len == 1 (temperature)
            if payload_len == 1:
                val = payload[0]
                # signed conversion like Go toSigned8
                signed = val - 256 if val > 127 else val
                print("    single-byte value: {} (raw=0x{:02x})".format(signed, val))
            # consume parsed frame
            del buf[:idx+total]
    else:
        # no data this iteration
        time.sleep(0.02)

# final dump of remaining buffer
if len(buf) > 0:
    print("Remaining buffer ({} bytes): {}".format(len(buf), buf.hex()))
else:
    print("No remaining bytes in buffer.")

s.close()
print("Done.")