// Command bbxd is the one daemon of the Backup Box OS: hotplug, backups, file browser, previews,
// file transfer mode, power logic, Wi-Fi, the API and the UI.
//
//	bbxd                       run on the box
//	bbxd -dev DIR              development: DIR/backup, DIR/cards/*, DIR/mirror stand in for drives
//	bbxd thumb-worker F EDGE   internal: sandboxed preview worker
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"bbxd/internal/app"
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
	var (
		dev       = flag.String("dev", "", "development: folder with backup/, cards/ and mirror/ standing in for drives")
		data      = flag.String("data", "/data", "data directory")
		media     = flag.String("media", "/run/media", "mount directory for drives")
		httpAddr  = flag.String("http", ":8080", "plain HTTP address (the Android app uses port 8080)")
		tlsAddr   = flag.String("https", ":443", "HTTPS address, empty to disable")
		real      = flag.Bool("real", false, "really power off / reboot / set the clock (on the box)")
		manifest  = flag.String("update-url", "", "update manifest URL")
		i2c       = flag.Int("i2c", -1, "I2C bus of the battery monitor, -1 for none")
		showVer   = flag.Bool("version", false, "print the version")
		printHost = flag.Bool("print-hostname", false, "create the identity if needed, print the host name and exit (used at boot)")
	)
	flag.Parse()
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
		a.Xfer = &app.ExecXfer{Iface: a.Cfg.EthIface, MediaBase: *media, DataDir: *data, Dir: "/run/bbx"}
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go a.Run(ctx)
	if a.Wifi != nil {
		go wifiLoop(ctx, a)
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
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			a.WifiTick(now, radio)
			// refresh the list of networks while the radio is free: it is shown in hotspot mode too
			if !a.Hotspot() && strings.TrimSpace(os.Getenv("BBX_NOSCAN")) == "" && now.Second() < 5 && now.Minute()%5 == 0 {
				_, _ = a.Wifi.Scan()
			}
		}
	}
}
