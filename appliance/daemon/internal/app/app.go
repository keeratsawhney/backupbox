// Package app ties the parts together: it owns the devices, the registry, the running backup, the
// tasks, the settings and the periodic work (power, transfer meter, battery, Wi-Fi policy), and
// builds the status document the UI shows.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"bbxd/internal/backup"
	"bbxd/internal/battery"
	"bbxd/internal/cards"
	"bbxd/internal/clock"
	"bbxd/internal/files"
	"bbxd/internal/identity"
	"bbxd/internal/media"
	"bbxd/internal/power"
	"bbxd/internal/projects"
	"bbxd/internal/settings"
	"bbxd/internal/splash"
	"bbxd/internal/sysinfo"
	"bbxd/internal/thumbs"
	"bbxd/internal/transfer"
	"bbxd/internal/update"
	"bbxd/internal/wifi"
)

// Config is how the daemon was started.
type Config struct {
	DataDir     string // /data: settings, registry, history, identity
	MediaBase   string // /run/media: where drives are mounted
	DevRoot     string // development: folders stand in for card readers and drives
	Version     string
	ManifestURL string
	EthIface    string
	WifiIface   string
	SysRoot     string // "/sys" (tests: a fixture)
	ProcRoot    string // "/proc"
	RealPower   bool   // really power off / reboot
	Self        string // executable for thumbnail workers ("" = this one)
	BootTime    time.Time
	I2CBus      int // -1 = no battery monitor
}

// App is the whole box.
type App struct {
	Cfg                   Config
	Settings              *settings.Store
	Cards                 *cards.Registry
	History               *backup.History
	Projects              *projects.Store
	Media                 *media.Manager
	FTP                   *ftpState
	Cloud                 *Cloud
	camera                cameraState
	updNote               UpdateNote
	updChecked            time.Time
	MaintRun              media.Runner // overrides the program runner for drive maintenance (tests)
	Power                 *power.Controller
	PowerSys              *power.Sys
	Meter                 *transfer.Meter
	Thumbs                *thumbs.Service
	Sizer                 *files.Sizer
	Sys                   *sysinfo.Reader
	Identity              *identity.Identity // read it with Logins(): the owner can change it
	identMu               sync.RWMutex
	device                identity.Device
	xferMac               bool // Mac mode the share was started with, under mu
	xferRedo, hotspotRedo bool // under mu: the logins changed
	Updater               *update.Updater
	Wifi                  *wifi.WPA
	Radio                 Radio
	Bluetooth             func() (on bool, phones int) // nil without Bluetooth
	Hub                   *Hub
	Log                   *Logger
	Tasks                 *Tasks
	speed                 *speed

	mu                sync.Mutex
	job               *Job
	previews          map[string]*Preview
	lastBackup        *LastBackup
	usbMu             sync.Mutex // the list of USB copies
	unfMu             sync.Mutex // the list of unfinished backups
	newMu             sync.Mutex // the NEW badges
	newItems          []NewItem
	newRead           bool
	battery           *battery.Chip
	smooth            battery.Smoother
	batStatus         *battery.Status
	cdPoweroff        func()
	clockManual       bool
	setSystem         func(time.Time) error // sets the time of the system, only on the box
	rtcNext           time.Time
	clockKept         atomic.Bool // the box's own clock kept the time through the restart
	health            map[string]sysinfo.DriveHealth
	bootLook          splash.Look
	leaving           atomic.Bool
	screenUp          atomic.Bool
	powerLog          powerLog
	pace              pace
	heat              heatLog
	lastPower         power.State
	updStart          sync.Mutex
	pairing           string
	pairingEnd        time.Time
	wifiForced        bool // on beside a cable
	radioOff          bool
	radioSince        time.Time // the radio came back
	wifiSignal        int       // dBm, 0 = not known
	wifiSSID, joining string
	wifiMu            sync.Mutex // one at a time: the policy or joining
	wifiOnce          sync.Once
	hotspot           bool
	lastStation       time.Time
	transferNow       transfer.Info
	Xfer              XferHelper // file transfer mode (nil in development)
	xferUp            bool
	updReadyAt        time.Time // when autoUpdateTick first saw the installed update waiting
	updPending        bool      // an update is installed in the other slot: the next restart tries it
	xferAddr          string
	// test hooks
	Now func() time.Time
}

// ErrBusy is returned when something else is running.
var ErrBusy = errors.New("a backup or task is running already")

// New builds the app. It does not start anything.
func New(cfg Config) (*App, error) {
	if cfg.BootTime.IsZero() {
		cfg.BootTime = time.Now()
	}
	if cfg.SysRoot == "" {
		cfg.SysRoot = "/sys"
	}
	if cfg.ProcRoot == "" {
		cfg.ProcRoot = "/proc"
	}
	if cfg.EthIface == "" {
		cfg.EthIface = "eth0"
	}
	if cfg.WifiIface == "" {
		cfg.WifiIface = "wlan0"
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, err
	}
	id, err := identity.Load(filepath.Join(cfg.DataDir, "identity"))
	if err != nil {
		return nil, fmt.Errorf("identity: %w", err)
	}
	a := &App{Cfg: cfg, Identity: id, previews: map[string]*Preview{}, Now: time.Now}
	dev, derr := identity.OpenDevice(filepath.Join(cfg.DataDir, "identity"), filepath.Join(cfg.ProcRoot, "device-tree"), id.Hostname)
	a.device = dev
	a.Log = NewLogger(filepath.Join(cfg.DataDir, "log", "bbx.log"))
	if derr != nil {
		a.Log.Printf("could not keep the device record: %v", derr)
	}
	a.Hub = NewHub()
	a.Tasks = NewTasks(a.Hub)
	a.pace.sys = cfg.SysRoot
	a.speed = &speed{sys: cfg.SysRoot, proc: cfg.ProcRoot, iface: cfg.EthIface}
	a.Settings = settings.Open(filepath.Join(cfg.DataDir, "settings.json"))
	a.Cards = cards.Open(filepath.Join(cfg.DataDir, "cards.json"))
	a.History = backup.OpenHistory(filepath.Join(cfg.DataDir, "history.jsonl"))
	a.Projects = projects.Open(filepath.Join(cfg.DataDir, "projects.json"))
	a.Sys = &sysinfo.Reader{Sys: cfg.SysRoot, Proc: cfg.ProcRoot}
	a.Sizer = files.NewSizer()
	a.Thumbs = &thumbs.Service{Self: cfg.Self, CacheDir: filepath.Join(cfg.DataDir, "cache", "thumbs")}
	a.Meter = transfer.NewMeter(cfg.EthIface, transfer.ProcNetDev(filepath.Join(cfg.ProcRoot, "net/dev")))
	a.PowerSys = &power.Sys{CPU: filepath.Join(cfg.SysRoot, "devices/system/cpu"), LEDs: filepath.Join(cfg.SysRoot, "class/leds"), Backlight: filepath.Join(cfg.SysRoot, "class/backlight"), State: filepath.Join(os.TempDir(), "bbx-sleep.state")}
	if cfg.RealPower {
		a.PowerSys.State = "/run/bbx-sleep.state"
	}
	act := power.SysActuator{S: a.PowerSys, Saved: func() int { return a.Settings.Get().BrightnessPct }, Poweroff: a.powerOff}
	a.Power = power.New(act, cfg.BootTime)
	a.applyPowerConfig(a.Settings.Get())
	a.Settings.Subscribe(a.applyPowerConfig)
	a.FTP = newFTPState(a)
	a.Settings.Subscribe(a.FTP.apply)
	a.Cloud = newCloud(a)

	var prov media.Provider
	var mnt media.Mounter
	if cfg.DevRoot != "" {
		prov = media.Folder{Root: cfg.DevRoot}
	} else {
		s := media.NewSysfs()
		s.Sys, s.Mountinfo = cfg.SysRoot, filepath.Join(cfg.ProcRoot, "self/mountinfo")
		prov = s
		mnt = media.SysMounter{}
	}
	a.Media = media.NewManager(prov, mnt, cfg.MediaBase)
	a.Media.SetBackup(a.Settings.Get().BackupDrive)
	a.Media.Subscribe(a.onMedia)
	a.Updater = &update.Updater{ManifestURL: cfg.ManifestURL, Installed: cfg.Version, Installer: update.RAUC{}, Channel: a.Settings.Get().UpdateChannel, TmpDir: filepath.Join(cfg.DataDir, "update")}
	a.Settings.Subscribe(a.applyUpdateSettings)
	return a, nil
}

func (a *App) applyPowerConfig(s settings.Settings) {
	a.Power.SetConfig(power.Config{ScreenOffMin: s.ScreenOffMin, LightSleep: s.LightSleep, AfterBackup: s.AfterBackup, AfterTransfer: s.AfterTransfer, IdleOffMin: s.IdleOffMin})
	if a.Media != nil {
		a.Media.SetBackup(s.BackupDrive)
	}
}

func (a *App) powerOff() {
	a.Log.Printf("powering off")
	a.Hub.Publish("power", map[string]any{"state": "off"})
	if a.Cfg.RealPower {
		a.leave(doPowerOff)
		return
	}
	a.Log.Printf("(development: not really powering off)")
}

// PowerAction runs power off / reboot requested in the UI.
func (a *App) PowerAction(action string) error {
	switch action {
	case "cancel":
		a.Power.CancelCountdown()
	case "off":
		if a.BackupRunning() || a.Tasks.Busy() {
			return ErrBusy
		}
		a.Power.Shutdown()
	case "reboot":
		if a.BackupRunning() || a.Tasks.Busy() {
			return ErrBusy
		}
		a.Log.Printf("restarting")
		a.Hub.Publish("power", map[string]any{"state": "reboot"})
		tryboot := a.UpdatePending()
		if v := a.updateNote().Latest; tryboot && v != "" {
			_ = os.WriteFile(filepath.Join(a.Cfg.DataDir, "update-started"), []byte(v), 0o600)
			a.saveReady(v, 1)
		}
		if a.Cfg.RealPower {
			a.leave(func() { doReboot(tryboot) })
		}
	case "sleep":
		a.Power.SleepNow()
		a.tellPower(a.Now())
	default:
		return errors.New("unknown power action")
	}
	return nil
}

// Run starts the periodic work and blocks until ctx ends.
func (a *App) Run(ctx context.Context) {
	if a.Cfg.I2CBus >= 0 {
		a.openBattery()
	}
	stop := make(chan struct{})
	go func() { <-ctx.Done(); close(stop) }()
	go a.Media.Run(time.Second, stop)
	a.FTP.apply(a.Settings.Get())
	go a.Cloud.Run(ctx)
	go func() { <-ctx.Done(); a.FTP.stop() }()
	if a.Cfg.RealPower {
		a.noteStart()
	}
	if !a.resumeUpdate() {
		a.noteVersion()
	}
	if a.Cfg.RealPower {
		a.setSystem = clock.SetSystemTime
	}
	a.trustClock()
	go a.markGoodLater(ctx, 90*time.Second)
	if a.Cfg.RealPower {
		a.speed.spreadNetwork()
		go a.netTime(ctx)
		go a.watchFan(ctx)
		go a.watchHealth(ctx, smartctl)
		go power.WatchTouch(a.Cfg.SysRoot, "/dev/input", func(n string) { a.Log.Printf("touch panel: %s", n) }, func() { a.Touched() })
	}
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var n int
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			n++
			a.tick(now, n)
			if n%60 == 30 {
				a.autoUpdateTick(ctx, now)
				a.rememberClock()
			}
		}
	}
}

// tellPower tells the pages when the screen or the sleep changed, whoever did it: a touch, a finished backup, the time.
func (a *App) tellPower(now time.Time) {
	st := a.Power.State(now)
	a.mu.Lock()
	old := a.lastPower
	a.lastPower = st
	a.mu.Unlock()
	if st == old {
		return
	}
	if (st.Screen != old.Screen || st.Sleeping != old.Sleeping) && old.Screen != "" {
		a.Log.Printf("screen %s, light sleep: %v", st.Screen, st.Sleeping)
	}
	a.Hub.Publish("power", st)
}

// Touched is called for every touch on the box's own screen; true: it only woke the box.
func (a *App) Touched() bool {
	began := a.Now()
	woke := a.Power.Touch(began)
	if woke {
		a.Log.Printf("woken by a touch (%d ms)", a.Now().Sub(began).Milliseconds())
		a.tellPower(a.Now())
	}
	return woke
}

func (a *App) tick(now time.Time, n int) {
	a.Meter.Sample(now)
	var info transfer.Info
	info.Link, info.LinkMbps = transfer.Link(filepath.Join(a.Cfg.SysRoot, "class/net"), a.Cfg.EthIface)
	a.Meter.Fill(&info)
	a.mu.Lock()
	a.transferNow = info
	a.mu.Unlock()
	a.xferTick(info.Link)
	if a.Cfg.RealPower {
		a.speed.Set(a.Meter.Active(), now)
	}
	if a.Meter.TakeFinished() {
		a.Log.Printf("%s", a.speed.Report(a.Meter.Last(), now))
	}
	if n%2 == 0 {
		a.readBattery()
	}
	if n%5 == 3 && a.Cfg.RealPower {
		a.keepBootLogo()
	}
	running := a.job != nil && a.job.running()
	if a.Cfg.RealPower {
		if n%10 == 5 {
			a.heatTick(now)
		}
		temp, _ := a.Sys.CPUTemp()
		b := a.batteryStatus()
		if l := a.pace.Set(running || a.Tasks.Busy() || a.Meter.Active(), b != nil && b.State == "discharging", temp); l != "" {
			a.Log.Printf("%s", l)
		}
	}
	in := power.Inputs{BackupRunning: running, TaskRunning: a.Tasks.Busy(), TransferActive: a.Meter.Active(), Online: a.Cloud.Sending() || a.cameraActive(now)}
	a.Power.Update(now, in)
	a.tellPower(now)
	if b := a.batteryStatus(); n%2 == 0 && b != nil {
		kind := "screen on"
		if running || in.TaskRunning || in.TransferActive {
			kind = "copying"
		} else if a.Power.State(now).Sleeping {
			kind = "asleep"
		}
		if l := a.powerLog.add(now, *b, kind); l != "" {
			a.Log.Printf("%s", l)
		}
	}
	if b := a.batteryStatus(); b != nil && !a.leaving.Load() && battery.ShouldShutdown(*b, a.Settings.Get().Battery.ShutdownPercent) {
		a.Log.Printf("battery at %d %%: safe shutdown", b.Percent)
		a.Power.Shutdown()
	}
}

// ---------- battery ----------

func (a *App) openBattery() {
	bus, err := battery.OpenI2C(a.Cfg.I2CBus)
	if err != nil {
		return
	}
	s := a.Settings.Get().Battery
	chip, err := battery.Detect(bus, s.ShuntOhm, 0)
	if err != nil {
		bus.Close()
		return
	}
	a.battery = chip
	a.Log.Printf("battery monitor %s found at 0x%02x", chip.Family, chip.Addr)
}

func (a *App) readBattery() {
	if a.battery == nil {
		return
	}
	s := a.Settings.Get().Battery
	r, err := a.battery.Read(s.InvertCurrent)
	if err != nil {
		return
	}
	r = a.smooth.Add(r)
	st := battery.Estimate(r, battery.Settings{Cells: s.Cells, CapacityMAh: s.CapacityMAh, InternalMOhm: s.InternalMOhm})
	a.mu.Lock()
	a.batStatus = &st
	a.mu.Unlock()
}

func (a *App) batteryStatus() *battery.Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.batStatus
}

// SetBatteryForTest injects a status (tests).
func (a *App) SetBatteryForTest(s *battery.Status) {
	a.mu.Lock()
	a.batStatus = s
	a.mu.Unlock()
}

// ---------- media events ----------

func (a *App) onMedia(e media.Event) {
	d := e.Device
	a.Log.Printf("%s %s: %s %s", e.Type, d.Kind, d.Label, d.Dev)
	if e.Type == "added" && a.Cfg.RealPower {
		a.speed.readAhead(d.Dev)
	}
	a.Hub.Publish("media", map[string]any{"type": e.Type, "kind": d.Kind, "id": d.ID})
	if d.Kind != media.KindCard {
		return
	}
	a.mu.Lock()
	if e.Type == "removed" {
		delete(a.previews, d.ID)
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	a.Power.Wake(a.Now()) // somebody is at the box
	go a.computePreview(d.ID)
}

// ---------- clock ----------

// ClockStatus returns the clock state.
func (a *App) ClockStatus() clock.Status {
	s := clock.Get(a.Now(), a.Settings.Get().Timezone, clock.KernelSynced(), a.clockSet() || a.clockKept.Load())
	s.Asking = s.Suspect && a.Cfg.RealPower && a.Sys.Uptime() < 90*time.Second
	return s
}

// SetClock sets the time (from the UI or from a phone) and the time zone.
func (a *App) SetClock(t time.Time, tz string) error {
	if tz != "" {
		if err := clock.ValidTimezone(tz); err != nil {
			return err
		}
		if err := a.Settings.Update(func(s *settings.Settings) { s.Timezone = tz }); err != nil {
			return err
		}
	}
	if !t.IsZero() {
		if a.Cfg.RealPower {
			s := &clock.Setter{Settimeofday: clock.SetSystemTime, WriteRTC: clock.HwclockWrite}
			if err := s.SetTime(t); err != nil {
				return err
			}
		}
		a.mu.Lock()
		a.clockManual = true
		a.mu.Unlock()
	}
	return nil
}

// MarkUpdateInstalled remembers that the next restart should try the freshly installed slot.
func (a *App) MarkUpdateInstalled() {
	a.mu.Lock()
	a.updPending = true
	v := a.updNote.Latest
	a.mu.Unlock()
	a.saveReady(v, 0)
}

// UpdatePending tells whether an installed update waits for a restart.
func (a *App) UpdatePending() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.updPending }

// markGoodLater tells RAUC that this slot works, once the daemon has run healthy for a while. Until
// then a slot started by an update is only on trial: a restart without this goes back to the old slot.
func (a *App) markGoodLater(ctx context.Context, after time.Duration) {
	if !a.Cfg.RealPower {
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(after):
	}
	if !a.trialPassed(ctx) {
		a.Log.Printf("this version cannot reach the update server or shows nothing on the screen: leaving it unmarked, the old one comes back")
		return
	}
	if !a.leaving.Load() {
		a.markGood()
	}
}
