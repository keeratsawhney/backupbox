// backupboxd is the whole backend of the appliance: hotplug, mounting, card
// registry, copy engine, sensors, Wi-Fi/hotspot, file-transfer mode and the
// HTTP/WebSocket API with the embedded touch UI.
//
//	backupboxd serve    [flags]   run the daemon
//	backupboxd identity [flags]   create/load per-device identity and apply the hostname (early boot)
//	backupboxd version
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"backupbox.local/appliance/daemon/internal/api"
	"backupbox.local/appliance/daemon/internal/devices"
	"backupbox.local/appliance/daemon/internal/jobs"
	"backupbox.local/appliance/daemon/internal/power"
	"backupbox.local/appliance/daemon/internal/security"
	"backupbox.local/appliance/daemon/internal/sensors"
	"backupbox.local/appliance/daemon/internal/settings"
	"backupbox.local/appliance/daemon/internal/system"
	"backupbox.local/appliance/daemon/internal/transfer"
	"backupbox.local/appliance/daemon/internal/wifi"
	"backupbox.local/appliance/daemon/web"
)

var version = "dev"

func main() {
	log.SetFlags(log.Lmsgprefix | log.LstdFlags)
	log.SetPrefix("backupboxd: ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: backupboxd serve|identity|version [flags]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		fmt.Println(version)
	case "identity":
		cmdIdentity(os.Args[2:])
	case "serve":
		cmdServe(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, "unknown command", os.Args[1])
		os.Exit(2)
	}
}

func cmdIdentity(args []string) {
	fs := flag.NewFlagSet("identity", flag.ExitOnError)
	data := fs.String("data", "/data", "writable data directory")
	apply := fs.Bool("apply-hostname", true, "set the kernel hostname")
	fs.Parse(args)
	_, id, created, err := security.Ensure(*data)
	if err != nil {
		log.Fatalf("identity: %v", err)
	}
	if *apply {
		if err := system.ApplyHostname(id.Hostname); err != nil {
			log.Printf("could not set hostname: %v", err)
		}
	}
	// Never print passwords or keys. The hostname is not a secret.
	log.Printf("identity ready: %s (new=%v)", id.Hostname, created)
}

func cmdServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	data := fs.String("data", "/data", "writable data directory (settings, secrets)")
	fake := fs.String("fake-root", "", "DEV: use directories under this path as fake cards/target and stub hardware")
	localAddr := fs.String("local-addr", "127.0.0.1:8080", "kiosk listener (no login) — keep on loopback")
	lanAddr := fs.String("lan-addr", ":443", "LAN HTTPS listener (login required); empty disables")
	media := fs.String("media", "/run/backupbox/media", "mount base for cards and the target")
	wlan := fs.String("wifi-iface", "wlan0", "Wi-Fi interface")
	eth := fs.String("eth-iface", "eth0", "wired interface")
	targetLabel := fs.String("target-label", "BBX-BACKUP", "filesystem label that marks the backup drive (besides any NVMe)")
	throttle := fs.Float64("dev-throttle-mbps", 0, "DEV ONLY (with -fake-root): limit copy speed so progress is visible")
	fs.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	devMode := *fake != ""
	auth, id, _, err := security.Ensure(*data)
	if err != nil {
		log.Fatalf("identity: %v", err)
	}
	st, err := settings.Open(filepath.Join(*data, "config", "settings.json"))
	if err != nil {
		log.Fatalf("settings: %v", err)
	}

	var (
		be   devices.Backend
		pol  = devices.Policy{TargetLabel: *targetLabel}
		sens sensors.Provider
		wm   wifi.Manager
		pw   power.Actions
		ssh  system.SSH
		bl   power.Backlight
	)
	if devMode {
		log.Printf("DEV MODE: fake devices under %s (no real hardware is touched)", *fake)
		be = &devices.Fake{Root: *fake}
		sens, wm, pw, ssh = sensors.NewStub(), wifi.NewFake(), &power.Fake{}, &system.FakeSSH{}
	} else {
		be = devices.NewLinux(*media)
		pol.OSDisk = devices.FindOSDisk("/proc/self/mountinfo", "/sys")
		log.Printf("OS disk: %q (never mounted or offered)", pol.OSDisk)
		sens, wm, pw, ssh = sensors.NewHwmon(), wifi.NewIwd(*wlan), power.System{}, system.SystemdSSH{DataDir: *data}
		if b := power.FindBacklight("/sys/class/backlight"); b != nil {
			bl = b
		} else {
			log.Printf("no backlight device found: screen dimming disabled")
		}
	}

	srv := &api.Server{Version: version, Identity: id, Auth: auth, Settings: st, Sensors: sens, Power: pw, Wifi: wm,
		Transfer: transfer.New(), SSH: ssh, Static: web.FS(), EthIface: *eth}
	srv.Screen = power.NewScreen(bl, func() settings.Screen { return st.Get().Screen }, func(power.ScreenState) { srv.Notify() })
	srv.Devices = devices.NewManager(be, pol, srv.Notify)
	srv.Jobs = jobs.New(jobs.Deps{Devices: srv.Devices, Settings: st, Notify: srv.Notify, MaxBps: devThrottle(devMode, *throttle),
		OnFinish: func(s jobs.Summary) {
			if st.Get().Power.OffAfterBackup && s.Phase == jobs.PhaseDone && s.Result.Failed == 0 {
				srv.ScheduleAutoOff("backup finished", 20*time.Second)
			}
		}})

	hs := newHotspot(srv, wm, id, st, *wlan, *eth, devMode)
	srv.Hotspot = hs.active

	go func() {
		if err := srv.Devices.Run(ctx); err != nil {
			log.Fatalf("device watcher: %v", err)
		}
	}()
	go srv.RunPush(ctx)
	go hs.run(ctx)
	go watchTransferIdle(ctx, srv, st)

	var servers []*http.Server
	serve := func(name, addr string, h http.Handler, tlsDir string) {
		s := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
		if tlsDir != "" {
			cfg, err := security.TLSConfig(tlsDir, id.Hostname)
			if err != nil {
				log.Fatalf("tls: %v", err) // error text never contains key material
			}
			s.TLSConfig = cfg
		}
		servers = append(servers, s)
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			log.Printf("%s listener %s: %v", name, addr, err)
			return
		}
		log.Printf("%s listening on %s", name, ln.Addr())
		go func() {
			var err error
			if tlsDir != "" {
				err = s.ServeTLS(ln, "", "")
			} else {
				err = s.Serve(ln)
			}
			if err != nil && err != http.ErrServerClosed {
				log.Printf("%s: %v", name, err)
			}
		}()
	}
	serve("kiosk", *localAddr, srv.Handler(true), "")
	if *lanAddr != "" {
		serve("lan", *lanAddr, srv.Handler(false), *data)
	}
	hs.serveHTTP = func(ip string) (func(), error) {
		s := &http.Server{Handler: api.Captive(srv.Handler(false), ip, id.Hostname), ReadHeaderTimeout: 10 * time.Second}
		ln, err := net.Listen("tcp", net.JoinHostPort(ip, "80"))
		if err != nil {
			return nil, err
		}
		go s.Serve(ln)
		return func() { s.Close() }, nil
	}

	notifyReady()
	<-ctx.Done()
	log.Printf("shutting down")
	sctx, c := context.WithTimeout(context.Background(), 5*time.Second)
	defer c()
	for _, s := range servers {
		s.Shutdown(sctx)
	}
}

func watchTransferIdle(ctx context.Context, srv *api.Server, st *settings.Store) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if st.Get().Power.OffAfterTransfer && srv.Transfer.FinishedIdle(60*time.Second) {
				srv.ScheduleAutoOff("file transfer finished", 20*time.Second)
			}
		}
	}
}

func devThrottle(dev bool, mbps float64) int64 {
	if !dev {
		return 0 // the throttle exists only for development
	}
	return int64(mbps * 1e6)
}
