#!/usr/bin/env python3
"""A finger on the emulated 800x480 touch screen (boot-qemu.py --screen N --hold).
  tests/finger.py QMP_PORT tap X Y [HOLD_MS [WOBBLE_PX]] | swipe X1 Y1 X2 Y2 [MS] | shot FILE.png | wait SECONDS | pull | plug IMG ...   (several in a row)"""
import json, socket, sys, time
f = socket.create_connection(("127.0.0.1", int(sys.argv[1]))).makefile("rw"); f.readline()
def q(c, **a):
    f.write(json.dumps({"execute": c, "arguments": a}) + "\n"); f.flush()
    while True:
        r = json.loads(f.readline())
        if "error" in r: sys.exit("qmp: " + r["error"]["desc"])
        if "return" in r: return
q("qmp_capabilities"); track = int(time.time()) % 30000
def send(kind, x=0, y=0):
    m = lambda t, axis="x", v=0: {"type": "mtt", "data": {"type": t, "slot": 0, "tracking-id": -1 if kind == "end" else track, "axis": axis, "value": v}}
    ev = [m(kind)]
    if kind != "end": ev += [m("data", "x", int(x * 32767 / 800)), m("data", "y", int(y * 32767 / 480))]
    if kind != "update": ev.append({"type": "btn", "data": {"button": "touch", "down": kind == "begin"}})
    q("input-send-event", events=ev)
def swipe(x1, y1, x2, y2, ms):
    global track
    track += 1; send("begin", x1, y1); n = max(2, int(ms / 30))
    for i in range(1, n + 1): time.sleep(ms / n / 1000); send("update", x1 + (x2 - x1) * i / n, y1 + (y2 - y1) * i / n)
    send("end")
a = sys.argv[2:]
def nums(most):
    out = []
    while a and len(out) < most and a[0].lstrip("-").replace(".", "").isdigit(): out.append(float(a.pop(0)))
    return out
while a:
    c = a.pop(0)
    if c == "tap":
        v = nums(4); x, y, ms, w = v + [80, 0][len(v) - 2:]; swipe(x, y, x + w, y + w, ms)
    elif c == "swipe": v = nums(5); swipe(*v[:4], v[4] if len(v) > 4 else 300)
    elif c == "shot": q("screendump", filename=a.pop(0), format="png")
    elif c == "pull": q("device_del", id="stick")  # the drive of --usb, without "Eject"
    elif c == "plug":
        n = "d%d" % time.time(); q("blockdev-add", **{"driver": "raw", "node-name": n, "file": {"driver": "file", "filename": a.pop(0)}}); q("device_add", driver="usb-storage", drive=n, id="stick", removable=True)
    elif c == "wait": time.sleep(nums(1)[0])
    else: sys.exit(__doc__)
