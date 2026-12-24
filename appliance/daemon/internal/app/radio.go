package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"bbxd/internal/wifi"
)

// Radio switches the Wi-Fi radio and the box's own hotspot. The real one needs hardware.
type Radio interface {
	RadioOff()
	RadioOn()
	StartHotspot(ssid, psk string) error
	StopHotspot() error
}

// Hotspot reports whether the box runs its own network.
func (a *App) Hotspot() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hotspot
}

// SetWifiForced switches the radio on for 30 minutes while a cable is connected ("Turn on Wi-Fi").
func (a *App) SetWifiForced() {
	a.mu.Lock()
	a.wifiForced = a.Now().Add(30 * time.Minute)
	a.mu.Unlock()
}

// WifiTick applies the Wi-Fi policy once; called every few seconds when Wi-Fi exists.
func (a *App) WifiTick(now time.Time, r Radio) wifi.Action {
	if a.Wifi == nil || r == nil {
		return wifi.Nothing
	}
	ssid, _ := a.Wifi.Status()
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
	in := wifi.PolicyInput{Now: now, Boot: a.Cfg.BootTime, Connected: ssid != "", InHotspot: a.hotspot, SavedInRange: savedInRange,
		CableUp: a.transferNow.Link, WifiForced: now.Before(a.wifiForced), HotspotEnabled: a.Settings.Get().HotspotFallback, LastStationTry: a.lastStation}
	a.mu.Unlock()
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
		r.RadioOff()
	case wifi.RadioOn:
		r.RadioOn()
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
			a.hotspot, a.lastStation = false, now
			a.mu.Unlock()
			a.Log.Printf("own network is off")
		}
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
func (e *ExecRadio) RadioOn() { _ = e.run("rfkill", "unblock", "wifi") }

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
