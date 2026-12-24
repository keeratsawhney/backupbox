package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"bbxd/internal/settings"
	"bbxd/internal/wifi"
)

// Radio switches the Wi-Fi radio and the box's own hotspot. The real one needs hardware.
type Radio interface {
	RadioOff()
	RadioOn()
	StartHotspot(ssid, psk string) error
	StopHotspot() error
	Renew()                // ask for an address on the network that was just joined
	Settle() time.Duration // the chip needs this long after it was switched on
}

// Hotspot reports whether the box runs its own network.
func (a *App) Hotspot() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hotspot
}

// WifiNote is the Wi-Fi in the status: for the control center and the Wi-Fi window.
type WifiNote struct {
	Available bool   `json:"available"`
	SSID      string `json:"ssid,omitempty"`
	Signal    int    `json:"signal,omitempty"` // dBm
	Hotspot   bool   `json:"hotspot,omitempty"`
	Off       bool   `json:"off,omitempty"`   // the radio is off
	Cable     bool   `json:"cable,omitempty"` // because a cable is connected, not by hand
	Joining   string `json:"joining,omitempty"`
}

// WifiNow is what the last look at the Wi-Fi showed.
func (a *App) WifiNow() WifiNote {
	a.mu.Lock()
	defer a.mu.Unlock()
	return WifiNote{Cable: a.radioOff && !a.Settings.Get().WifiOff, Available: a.Wifi != nil, SSID: a.wifiSSID, Signal: a.wifiSignal, Hotspot: a.hotspot, Off: a.radioOff, Joining: a.joining}
}

// SetWifi switches the Wi-Fi by hand. On also works beside a connected cable, until that is pulled out.
func (a *App) SetWifi(on bool) {
	_ = a.Settings.Update(func(s *settings.Settings) { s.WifiOff = !on })
	a.mu.Lock()
	a.wifiForced = on && a.transferNow.Link
	a.mu.Unlock()
	a.WifiTick(a.Now(), a.Radio)
}

// WifiSoon is true while something is about to change: the loop then looks every second.
func (a *App) WifiSoon(now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.radioOff != (a.Settings.Get().WifiOff || a.transferNow.Link && !a.wifiForced) || !a.radioOff && (a.wifiSSID == "" && !a.hotspot && now.Sub(a.radioSince) < 45*time.Second)
}

// JoinWifi connects to a network and returns when the box has an address there, or why not.
func (a *App) JoinWifi(ssid, psk string) error {
	if a.Wifi == nil || a.Radio == nil {
		return errors.New("Wi-Fi is not available")
	}
	a.mu.Lock()
	if a.joining != "" {
		a.mu.Unlock()
		return ErrBusy
	}
	a.joining = ssid
	a.mu.Unlock()
	// the regular look at the Wi-Fi stands still meanwhile
	a.wifiMu.Lock()
	defer a.wifiMu.Unlock()
	a.mu.Lock()
	a.wifiForced = a.transferNow.Link
	a.mu.Unlock()
	_ = a.Settings.Update(func(s *settings.Settings) { s.WifiOff = false })
	a.mu.Lock()
	off, hot := a.radioOff, a.hotspot
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.joining = ""; a.mu.Unlock(); a.Hub.Publish("wifi", nil) }()
	if hot { // the radio cannot do both
		_ = a.Radio.StopHotspot()
	}
	if off {
		a.Radio.RadioOn()
		time.Sleep(a.Radio.Settle())
	}
	a.mu.Lock()
	a.radioOff, a.hotspot, a.wifiSSID = false, false, ""
	a.radioSince, a.lastStation = a.Now(), a.Now()
	a.mu.Unlock()
	began := a.Now()
	err := a.Wifi.Join(ssid, psk, 20*time.Second)
	if err != nil {
		a.Log.Printf("wifi %q: %v", ssid, err)
		return err
	}
	a.Radio.Renew()
	ip := ""
	for end := time.Now().Add(12 * time.Second); ip == "" && time.Now().Before(end); time.Sleep(a.Radio.Settle() / 5) {
		_, ip = a.Wifi.Status()
	}
	a.mu.Lock()
	a.wifiSSID, a.radioSince, a.wifiSignal = ssid, a.Now(), a.Wifi.Signal()
	a.mu.Unlock()
	a.Log.Printf("wifi %q joined in %.1f s, address %q", ssid, a.Now().Sub(began).Seconds(), ip)
	if ip == "" {
		return errors.New("wifi gives no address")
	}
	return nil
}

// WifiTick applies the Wi-Fi policy once; called every few seconds when Wi-Fi exists.
func (a *App) WifiTick(now time.Time, r Radio) wifi.Action {
	if a.Wifi == nil || r == nil || !a.wifiMu.TryLock() {
		return wifi.Nothing
	}
	defer a.wifiMu.Unlock()
	a.wifiOnce.Do(a.Wifi.Repair)
	ssid, _ := a.Wifi.Status()
	signal := 0
	if ssid != "" {
		signal = a.Wifi.Signal()
	}
	saved, _ := a.Wifi.Saved()
	seen := a.Wifi.Seen()
	savedInRange := false
	for _, n := range seen {
		for _, s := range saved {
			if n.SSID == s.SSID {
				savedInRange = true
			}
		}
	}
	a.mu.Lock()
	if !a.transferNow.Link {
		a.wifiForced = false
	}
	if a.radioOff {
		ssid, signal = "", 0 // wpa_supplicant notices a moment later
	}
	fresh := ssid != "" && ssid != a.wifiSSID && !a.hotspot
	changed := ssid != a.wifiSSID
	a.wifiSSID, a.wifiSignal = ssid, signal
	since := a.Cfg.BootTime
	if a.radioSince.After(since) {
		since = a.radioSince
	}
	in := wifi.PolicyInput{UserOff: a.Settings.Get().WifiOff, Now: now, Boot: since, Connected: ssid != "", InHotspot: a.hotspot, SavedInRange: savedInRange, RadioIsOff: a.radioOff,
		CableUp: a.transferNow.Link, WifiForced: a.wifiForced, HotspotEnabled: a.Settings.Get().HotspotFallback, LastStationTry: a.lastStation}
	a.mu.Unlock()
	if fresh { // an address of this network, now and not at the next regular try
		r.Renew()
		a.Log.Printf("wifi: connected to %q", ssid)
	}
	act := wifi.Decide(in)
	id := a.Logins()
	a.mu.Lock()
	redo := a.hotspotRedo && a.hotspot && act == wifi.Nothing
	a.hotspotRedo = false
	a.mu.Unlock()
	if redo { // a new name or password: the network starts again with it
		_ = r.StopHotspot()
		act = wifi.StartHotspot
	}
	switch act {
	case wifi.RadioOff:
		if in.InHotspot {
			_ = r.StopHotspot()
		}
		r.RadioOff()
		a.mu.Lock()
		a.radioOff, a.hotspot, a.wifiSSID, a.wifiSignal = true, false, "", 0
		a.mu.Unlock()
		why := "while the cable is connected"
		if in.UserOff {
			why = "by hand"
		}
		a.Log.Printf("wifi: off %s", why)
	case wifi.RadioOn:
		r.RadioOn()
		a.mu.Lock()
		a.radioOff, a.radioSince = false, now
		a.mu.Unlock()
		a.Log.Printf("wifi: on again")
	case wifi.StartHotspot:
		if err := r.StartHotspot(id.HotspotSSID, id.HotspotPSK); err == nil {
			a.mu.Lock()
			a.hotspot, a.lastStation = true, now
			a.mu.Unlock()
			a.Log.Printf("own network %q is on", id.HotspotSSID)
		}
	case wifi.StopHotspot, wifi.TryStation:
		if err := r.StopHotspot(); err == nil {
			a.mu.Lock()
			a.hotspot, a.lastStation, a.radioSince = false, now, now
			a.mu.Unlock()
			a.Log.Printf("own network is off")
		}
	}
	if changed || act != wifi.Nothing {
		a.Hub.Publish("wifi", nil)
	}
	return act
}

// ExecRadio drives rfkill, hostapd, dnsmasq and ip. Needs the real hardware: untested here.
type ExecRadio struct {
	Iface string
	Dir   string // /run/bbx
	procs []*exec.Cmd
}

func (e *ExecRadio) run(name string, args ...string) error {
	return exec.Command(name, args...).Run()
}

// RadioOff blocks the Wi-Fi radio.
func (e *ExecRadio) RadioOff() { _ = e.run("rfkill", "block", "wifi") }

// RadioOn unblocks it.
func (e *ExecRadio) RadioOn() {
	_ = e.run("rfkill", "unblock", "wifi")
	_ = e.run("ip", "link", "set", e.Iface, "up")
	_ = e.run("wpa_cli", "-i", e.Iface, "reconnect")
}

// Settle is short: wpa_supplicant takes the network as soon as the interface is back.
func (e *ExecRadio) Settle() time.Duration { return time.Second }

// Renew makes udhcpc (started at boot) forget its address and ask at once. After the radio was off the old address may
// still be there, but its routes are gone.
func (e *ExecRadio) Renew() {
	pid, err := strconv.Atoi(read1("/run/udhcpc-" + e.Iface + ".pid"))
	if err != nil || pid <= 1 {
		return
	}
	_ = syscall.Kill(pid, syscall.SIGUSR2)
	time.Sleep(200 * time.Millisecond)
	_ = e.run("ip", "addr", "flush", "dev", e.Iface) // the address of the network before must not be taken for a new one
	_ = syscall.Kill(pid, syscall.SIGUSR1)
}

// StartHotspot stops the station, gives the interface the hotspot address, starts hostapd and dnsmasq.
func (e *ExecRadio) StartHotspot(ssid, psk string) error {
	if err := os.MkdirAll(e.Dir, 0o700); err != nil {
		return err
	}
	hc, dc := filepath.Join(e.Dir, "hostapd.conf"), filepath.Join(e.Dir, "dnsmasq.conf")
	if err := os.WriteFile(hc, []byte(wifi.HostapdConf(e.Iface, ssid, psk)), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(dc, []byte(wifi.DnsmasqConf(e.Iface, wifi.HotspotAddr)), 0o600); err != nil {
		return err
	}
	_ = e.run("wpa_cli", "-i", e.Iface, "disconnect")
	_ = e.run("ip", "addr", "flush", "dev", e.Iface)
	if err := e.run("ip", "addr", "add", wifi.HotspotAddr+"/24", "dev", e.Iface); err != nil {
		return err
	}
	for _, c := range []*exec.Cmd{exec.Command("hostapd", hc), exec.Command("dnsmasq", "-k", "-C", dc)} {
		if err := c.Start(); err != nil {
			e.StopHotspot()
			return fmt.Errorf("%s: %w", c.Path, err)
		}
		e.procs = append(e.procs, c)
	}
	return nil
}

// StopHotspot stops hostapd and dnsmasq and gives the interface back to wpa_supplicant.
func (e *ExecRadio) StopHotspot() error {
	for _, c := range e.procs {
		if c.Process != nil {
			_ = c.Process.Kill()
			_, _ = c.Process.Wait()
		}
	}
	e.procs = nil
	_ = e.run("ip", "addr", "flush", "dev", e.Iface)
	_ = e.run("wpa_cli", "-i", e.Iface, "reconnect")
	return nil
}
