// Command bbxd is the one daemon of the Backup Box OS: hotplug, backups, file browser, previews,
// file transfer mode, power logic, Wi-Fi, the API and the UI.
//
//	bbxd                       run on the box
//	bbxd -dev DIR              development: DIR/backup, DIR/cards/*, DIR/mirror stand in for drives
//	bbxd thumb-worker F EDGE   internal: sandboxed preview worker
//	bbxd splash -msg TEXT -pct N   paint the boot screen on the framebuffer (used by init)
package main

import (
	"bbxd/internal/ble"
	"bbxd/internal/settings"
	"bbxd/internal/splash"
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"github.com/godbus/dbus/v5"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"bbxd/internal/app"
	"bbxd/internal/cloud"
	"bbxd/internal/identity"
	"bbxd/internal/server"
	"bbxd/internal/thumbs"
	"bbxd/internal/wifi"
)

var version = "2026.12.1"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "thumb-worker" {
		os.Exit(thumbs.WorkerMain(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "splash" {
		os.Exit(splashMain(os.Args[2:]))
	}
	var (
		dev       = flag.String("dev", "", "development: folder with backup/, cards/ and mirror/ standing in for drives")
		data      = flag.String("data", "/data", "data directory")
		media     = flag.String("media", "/run/media", "mount directory for drives")
		httpAddr  = flag.String("http", ":8080", "plain HTTP address (the Android app uses port 8080)")
		tlsAddr   = flag.String("https", ":443", "HTTPS address, empty to disable")
		real      = flag.Bool("real", false, "really power off / reboot / set the clock (on the box)")
		manifest  = flag.String("update-url", "", "update manifest URL")
		unattend  = flag.Bool("unattended-updates", false, "a box that never chose installs updates and restarts into them when idle")
		defChan   = flag.String("default-channel", "", "update channel of a box that never chose one (stable|beta)")
		i2c       = flag.Int("i2c", -1, "I2C bus of the battery monitor, -1 for none")
		showVer   = flag.Bool("version", false, "print the version")
		printHost = flag.Bool("print-hostname", false, "create the identity if needed, print the host name and exit (used at boot)")
	)
	flag.Parse()
	settings.DefaultUnattended = *unattend
	if *defChan == "stable" || *defChan == "beta" {
		settings.DefaultChannel = *defChan
	}
	if *showVer {
		fmt.Println(version)
		return
	}
	if *printHost {
		id, err := identity.Load(filepath.Join(*data, "identity"))
		if err != nil {
			fmt.Fprintln(os.Stderr, "bbxd:", err)
			os.Exit(1)
		}
		fmt.Println(id.Hostname)
		return
	}
	if u := os.Getenv("BBX_CLOUD_TEST"); u != "" && *dev != "" && !*real {
		cloud.TestURL = u
	}
	cfg := app.Config{DataDir: *data, MediaBase: *media, DevRoot: *dev, Version: version, ManifestURL: *manifest, RealPower: *real, I2CBus: *i2c, BootTime: time.Now()}
	a, err := app.New(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bbxd:", err)
		os.Exit(1)
	}
	a.Log.Printf("Backup Box OS %s starting as %s", version, a.Identity.Hostname)
	if *dev == "" {
		if _, err := os.Stat("/sys/class/net/" + a.Cfg.WifiIface); err == nil {
			a.Wifi = &wifi.WPA{Run: wpaCli(a.Cfg.WifiIface), Cache: filepath.Join(*data, "wifi-seen.json")}
		}
	}
	if *dev == "" && *real {
		a.Xfer = &app.ExecXfer{Iface: a.Cfg.EthIface, MediaBase: *media, DataDir: *data, Dir: "/run/bbx", Mac: func() bool { return a.Settings.Get().MacMode }}
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go a.Run(ctx)
	if a.Wifi != nil {
		go wifiLoop(ctx, a)
	}
	if *dev == "" && *real {
		startBluetooth(ctx, a)
	}
	h := server.New(a).Handler()
	srv := &http.Server{Addr: *httpAddr, Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		a.Log.Printf("UI on http %s", *httpAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintln(os.Stderr, "bbxd: http:", err)
			stop()
		}
	}()
	if *tlsAddr != "" {
		cfgTLS, err := identity.TLSConfig(filepath.Join(*data, "identity"))
		if err == nil {
			ln, err := net.Listen("tcp", *tlsAddr)
			if err != nil {
				fmt.Fprintln(os.Stderr, "bbxd: https:", err)
			} else {
				s2 := &http.Server{Handler: h, TLSConfig: cfgTLS, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
				go func() {
					a.Log.Printf("UI on https %s", *tlsAddr)
					_ = s2.Serve(tls.NewListener(ln, cfgTLS))
				}()
			}
		}
	}
	<-ctx.Done()
	sh, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(sh)
}

func wpaCli(iface string) wifi.Runner {
	return func(args ...string) (string, error) {
		out, err := exec.Command("wpa_cli", append([]string{"-i", iface}, args...)...).CombinedOutput()
		return string(out), err
	}
}

func wifiLoop(ctx context.Context, a *app.App) {
	radio := &app.ExecRadio{Iface: a.Cfg.WifiIface, Dir: "/run/bbx"}
	a.Radio = radio
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if n%5 != 0 && !a.WifiSoon(now) {
				continue
			}
			a.WifiTick(now, radio)
			// refresh the list of networks while the radio is free: it is shown in hotspot mode too
			if w := a.WifiNow(); n%5 == 0 && !w.Hotspot && !w.Off && w.Joining == "" && strings.TrimSpace(os.Getenv("BBX_NOSCAN")) == "" && now.Second() < 5 && now.Minute()%5 == 0 {
				_, _ = a.Wifi.Scan()
			}
		}
	}
}

// splashMain paints the boot screen. It never fails the boot: problems are reported and exit 0 is not
// forced here, the init wrapper ignores the status.
func splashMain(args []string) int {
	fs := flag.NewFlagSet("splash", flag.ContinueOnError)
	dev := fs.String("dev", "/dev/fb0", "framebuffer device")
	sys := fs.String("sys", "/sys/class/graphics/fb0", "framebuffer sysfs directory")
	msg := fs.String("msg", "", "progress line")
	pct := fs.Int("pct", -1, "progress 0-100, -1 hides the bar")
	save := fs.String("save", "", "write the picture to this file instead")
	anim := fs.String("animate", "", "keep the picture moving until SIGTERM; this file says the progress")
	if fs.Parse(args) != nil {
		return 2
	}
	look := splash.ReadLook("/data/settings.json", "/run/bbx/look.json")
	if *save != "" {
		if _, err := splash.Save(*save, *sys, look, *msg, *pct); err != nil {
			fmt.Fprintln(os.Stderr, "splash:", err)
			return 1
		}
		return 0
	}
	if *anim != "" {
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM, os.Interrupt)
		runtime.GOMAXPROCS(1)
		if err := splash.Animate(*dev, *sys, *anim, look, *pct, stop, 45*time.Second); err != nil {
			fmt.Fprintln(os.Stderr, "splash:", err)
			return 1
		}
		return 0
	}
	if err := splash.Paint(*dev, *sys, look, *msg, *pct); err != nil {
		fmt.Fprintln(os.Stderr, "splash:", err)
		return 1
	}
	return 0
}

// startBluetooth serves the Android app's Bluetooth LE service through BlueZ (system bus). It keeps
// trying until bluetoothd and an adapter are there, so a late or missing radio never stops the box.
func startBluetooth(ctx context.Context, a *app.App) {
	conn, err := dbus.SystemBus()
	if err != nil {
		a.Log.Printf("Bluetooth: no system bus: %v", err)
		return
	}
	src, act := a.BLE()
	s := &ble.Server{Conn: conn, Src: src, Act: act, ShowPasskey: a.ShowPairing, Log: a.Log}
	a.Bluetooth = s.State
	go s.Run(ctx)
}
