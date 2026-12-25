#!/usr/bin/env python3
"""Starts the real sdcard.img in QEMU's "virt" machine and plays the Pi's bootloader.

The kernel, init scripts, daemon, RAUC and the slot logic are the shipped ones. NOT tested: the Pi's own firmware,
display, Wi-Fi, Bluetooth, NVMe, fan. The bootloader part (autoboot.txt, tryboot, one trial start) is imitated here.

  tests/boot-qemu.py SDCARD.IMG WORKDIR [--bundle B.raucb --version V] [--expect-rollback]
Without --bundle: boots, checks /data and the daemon. With it: installs the bundle over HTTP, restarts into it and
checks which version stays. Needs qemu-system-aarch64, mtools, e2fsprogs, sfdisk.
"""
import argparse, base64, hashlib, http.server, json, os, re, shutil, socket, subprocess, sys, threading, time, urllib.request

ap = argparse.ArgumentParser()
ap.add_argument("img"); ap.add_argument("work")
ap.add_argument("--bundle"); ap.add_argument("--version"); ap.add_argument("--expect-rollback", action="store_true")
ap.add_argument("--screen", type=int, metavar="SECONDS", help="also start the 800x480 screen (software drawing, very slow) and save WORKDIR/screen.png after that time")
ap.add_argument("--hold", action="store_true", help="with --screen: keep running until killed (drive it with tests/finger.py)")
ap.add_argument("--rtc", metavar="DATE", help="start with this clock, e.g. 2001-01-01, like a box without a clock battery")
ap.add_argument("--usb", metavar="IMG", help="a drive image on a USB port, e.g. a memory card")
ap.add_argument("--switch-off", action="store_true", help="with --bundle: power off instead of restarting, cut the power during the first start, power off early in the second one: the new version must stay")
ap.add_argument("--port", type=int, default=18180)
a = ap.parse_args()
os.makedirs(a.work, exist_ok=True)
disk = os.path.join(a.work, "disk.img")
subprocess.run(["cp", "--sparse=always", a.img, disk], check=True)
os.truncate(disk, 8 << 30)
open(os.path.join(a.work, "console.log"), "w").close()
WEB = a.port + 1


def parts():
    out = json.loads(subprocess.check_output(["sfdisk", "-J", disk], stderr=subprocess.DEVNULL))
    return {int(re.search(r"(\d+)$", p["node"]).group(1)): (p["start"] * 512, p["size"] * 512) for p in out["partitiontable"]["partitions"]}


def fat(n, name):
    return subprocess.run(["mtype", "-i", f"{disk}@@{parts()[n][0]}", "::" + name], stdout=subprocess.PIPE, check=True, env={**os.environ, "MTOOLS_SKIP_CHECK": "1"}).stdout


def data_copy():
    """/data as it would look after a restart: a copy with its journal played back."""
    o, n = parts()[7]
    f = os.path.join(a.work, "data.img")
    subprocess.run(["dd", f"if={disk}", f"of={f}", "bs=4M", "iflag=skip_bytes,count_bytes", f"skip={o}", f"count={n}", "conv=sparse", "status=none"], check=True)
    subprocess.run(["e2fsck", "-fy", f], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    return f


def ext(cmd, write=False):
    if not write:
        return subprocess.run(["debugfs", "-R", cmd, data_copy()], stdout=subprocess.PIPE, stderr=subprocess.PIPE).stdout.decode(errors="replace")
    o = parts()[7][0]
    r = subprocess.run(["debugfs"] + (["-w"] if write else []) + ["-R", cmd, f"{disk}?offset={o}"], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    return r.stdout.decode(errors="replace")


def boot(trybt):
    """What the Pi 5 bootloader does: autoboot.txt on partition 1 names the boot partition."""
    sect, part = "all", {}
    for l in fat(1, "autoboot.txt").decode().split():
        if l.startswith("["): sect = l.strip("[]")
        elif l.startswith("boot_partition="): part[sect] = int(l.split("=")[1])
    n = part["tryboot"] if trybt else part["all"]
    k = os.path.join(a.work, "Image")
    subprocess.run(["mcopy", "-o", "-i", f"{disk}@@{parts()[n][0]}", "::Image", k], check=True, env={**os.environ, "MTOOLS_SKIP_CHECK": "1"})
    cmd = fat(n, "cmdline.txt").decode().strip().replace("console=ttyAMA10,115200", "").replace("quiet", "").replace("loglevel=3", "loglevel=7") + " console=ttyAMA0"
    print(f"== bootloader: partition {n} ({'tryboot' if trybt else 'normal'}) {re.search('root=[^ ]*', cmd).group(0)}", flush=True)
    log = open(os.path.join(a.work, "console.log"), "ab")
    return subprocess.Popen(["qemu-system-aarch64", "-M", "virt,gic-version=3", "-cpu", "cortex-a76", "-smp", "2", "-accel", "tcg,thread=multi", "-m", "1536",
        "-kernel", k, "-append", cmd, "-device", "sdhci-pci", "-device", "sd-card,drive=sd", "-drive", f"if=none,id=sd,format=raw,cache=unsafe,file={disk}",
        "-netdev", f"user,id=n,hostfwd=tcp:127.0.0.1:{a.port}-:8080,hostfwd=tcp:127.0.0.1:{a.port + 3}-:445", "-device", "virtio-net-pci,netdev=n", "-display", "none", "-serial", "stdio", "-no-reboot", *(["-rtc", "base=" + a.rtc] if a.rtc else []), *(["-device", "qemu-xhci", "-drive", f"if=none,id=u,format=raw,file={a.usb}", "-device", "usb-storage,drive=u,removable=on,id=stick"] if a.usb else [])] + (["-device", "virtio-gpu-pci,xres=800,yres=480", "-device", "virtio-tablet-pci", "-device", "virtio-multitouch-pci",  # the "mouse" stands for the HDMI port of the Pi, which reports one
        "-qmp", f"tcp:127.0.0.1:{a.port + 2},server,nowait"] if a.screen else []),
        stdin=subprocess.DEVNULL, stdout=log, stderr=log)


def req(path, body=None, auth=None, timeout=60):
    r = urllib.request.Request(f"http://127.0.0.1:{a.port}{path}", data=None if body is None else json.dumps(body).encode(), headers={"Content-Type": "application/json"})
    if auth: r.add_header("Authorization", "Basic " + base64.b64encode(auth.encode()).decode())
    return json.load(urllib.request.urlopen(r, timeout=timeout))


def wait_up(q, limit=240):
    t0 = time.time()
    while time.time() - t0 < limit:
        if q.poll() is not None: return None
        try:
            req("/api/v1/ping", timeout=8); return time.time() - t0
        except Exception: time.sleep(1)
    return None


def qmp(*cmds):
    f = socket.create_connection(("127.0.0.1", a.port + 2)).makefile("rw")
    f.readline()
    for c, args in (("qmp_capabilities", {}),) + cmds:
        f.write(json.dumps({"execute": c, "arguments": args}) + "\n"); f.flush()
        while "return" not in (l := f.readline()) and "error" not in l: pass


def tail(n=40):
    with open(os.path.join(a.work, "console.log"), errors="replace") as f: print("".join(f.readlines()[-n:]))


def die(msg):
    print("FAILED:", msg); tail()
    if q.poll() is None: q.kill()
    sys.exit(1)


conf = os.path.join(a.work, "bbx.conf"); open(conf, "w").write("KIOSK_LOG=/dev/ttyAMA0\n")
if a.bundle:
    data = open(a.bundle, "rb").read()
    man = json.dumps({"version": a.version, "bundle_url": f"http://10.0.2.2:{WEB}/b.raucb", "sha256": hashlib.sha256(data).hexdigest(), "size": len(data)}).encode()

    class H(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            b = data if self.path.startswith("/b.raucb") else man
            self.send_response(200); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
        def log_message(self, *x): print("   web:", self.path, flush=True)
    s = http.server.ThreadingHTTPServer(("127.0.0.1", WEB), H)
    threading.Thread(target=s.serve_forever, daemon=True).start()
    open(conf, "a").write(f'BBX_UPDATE_URL="http://10.0.2.2:{WEB}/stable.json"\n')

ext(f"write {conf} bbx.conf", True)
import atexit
q = boot(False)
atexit.register(lambda: q.poll() is None and q.kill())
up = wait_up(q)
if up is None: die("the daemon never answered")
print(f"daemon answers after {up:.0f} s (emulated CPU, not the Pi's speed)")
time.sleep(5)
json.dump({"pid": q.pid}, open(os.path.join(a.work, "pid"), "w"))
if a.screen:
    time.sleep(a.screen)
    qmp(("screendump", {"filename": os.path.join(a.work, "screen.png"), "format": "png"}))
    print("screen saved", flush=True)
    if a.hold: q.wait(); sys.exit(0)
if not a.bundle:
    time.sleep(35)
    os.kill(q.pid, 15); q.wait()
    size = parts()[7][1]
    if size < 3 << 30: die(f"/data was not grown: {size >> 20} MB")
    print(f"/data partition grown to {size >> 20} MB"); print(ext("ls -l /")); sys.exit(0)

# the password is made at the first start; read it from the disk like the owner reads it from the screen
time.sleep(35)  # /data writes its journal every 30 s
ident = ext("cat identity/identity.json")
m = json.loads(ident[ident.index("{"):])
auth = "box:" + m["password"]
print("installed version:", req("/api/v1/update", auth=auth)["data"])
req("/api/v1/update/install", {}, auth)
t0 = time.time()
def pending():
    try: return req("/api/v1/status", auth=auth, timeout=30)["data"]["update"]["pending"]
    except OSError: return False  # the emulated CPU is busy unpacking


while not pending():
    if time.time() - t0 > 900: die("the update was not installed")
    time.sleep(5)
print(f"installed into the other slot after {time.time() - t0:.0f} s")
def power(action):
    try: req("/api/v1/power", {"action": action}, auth)
    except Exception: pass
    q.wait(timeout=120)


def console(since): return open(os.path.join(a.work, "console.log"), "rb").read()[since:].decode(errors="replace")


if a.switch_off:
    power("off"); print("switched off with the update installed")
    for n in (1, 2):
        mark = os.path.getsize(os.path.join(a.work, "console.log"))
        q = boot(False)
        try: q.wait(timeout=240)
        except subprocess.TimeoutExpired: die("the old version does not start the update")
        if "tryboot" not in console(mark): die("the box did not ask for tryboot")
        q = boot(True)
        if wait_up(q) is None: die("the new version did not start")
        if n == 1:
            time.sleep(8); q.kill(); q.wait(); print("power cut during the first start")
    time.sleep(8); power("off"); print("switched off early")
    q = boot(False)
    if wait_up(q) is None: die("no start at the end")
    v = req("/api/v1/update", auth=auth)["data"]["installed"]; q.terminate(); q.wait()
    print("version that stays:", v); print("OK" if v == a.version else "FAILED: wrong version"); sys.exit(v != a.version)
mark = os.path.getsize(os.path.join(a.work, "console.log"))
try: req("/api/v1/power", {"action": "reboot"}, auth)
except Exception: pass
q.wait(timeout=120)
new = open(os.path.join(a.work, "console.log"), "rb").read()[mark:].decode(errors="replace")
if "tryboot" not in new: die("the box did not ask for tryboot")
q = boot(True)
if a.expect_rollback:
    try: q.wait(timeout=1100)
    except subprocess.TimeoutExpired: die("the broken version stayed")
    print("the broken version restarted by itself")
else:
    up = wait_up(q)
    if up is None: die("the new version did not start")
    print("new version:", req("/api/v1/update", auth=auth)["data"]["installed"])
    time.sleep(110)  # marked good after 90 s
    q.terminate(); q.wait()
q = boot(False)
if wait_up(q) is None: die("no start after the trial")
v = req("/api/v1/update", auth=auth)["data"]["installed"]
q.terminate(); q.wait()
print("version that stays:", v)
if (v == a.version) == a.expect_rollback: print("FAILED: wrong version"); sys.exit(1)
print("OK")
