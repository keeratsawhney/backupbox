// Package wifi manages Wi-Fi through iwd (iwctl), the setup hotspot (iwd AP
// mode), and the captive-portal DNS. It does not use comitup.
//
// Everything that talks to hardware is behind Manager, so the daemon and UI
// run unchanged in development with Fake. The iwctl command lines and output
// formats were written from iwd documentation and have NOT been exercised on
// real hardware yet (see docs/testing.md).
package wifi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Network is a scan result.
type Network struct {
	SSID      string `json:"ssid"`
	Security  string `json:"security"` // open | psk | 8021x
	Signal    int    `json:"signal"`   // 0..4 bars
	Connected bool   `json:"connected"`
}

// Status of the radio.
type Status struct {
	Available   bool   `json:"available"`
	SSID        string `json:"ssid"` // connected network
	IP          string `json:"ip"`
	Hotspot     bool   `json:"hotspot"` // setup hotspot active
	HotspotSSID string `json:"hotspot_ssid,omitempty"`
}

// Manager is the Wi-Fi control surface.
type Manager interface {
	Status() Status
	Scan(ctx context.Context) ([]Network, error)
	Connect(ctx context.Context, ssid, passphrase string) error
	Forget(ssid string) error
	StartHotspot(ssid, passphrase string) error
	StopHotspot() error
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// ParseNetworks parses `iwctl station X get-networks` output.
func ParseNetworks(out string) []Network {
	var res []Network
	for _, line := range strings.Split(ansi.ReplaceAllString(out, ""), "\n") {
		if strings.TrimSpace(line) == "" || strings.Contains(line, "---") ||
			strings.Contains(line, "Available networks") || strings.Contains(line, "Network name") {
			continue
		}
		connected := false
		t := strings.TrimRight(line, " \r")
		trim := strings.TrimLeft(t, " ")
		if strings.HasPrefix(trim, ">") {
			connected = true
			trim = strings.TrimLeft(trim[1:], " ")
		}
		cols := regexp.MustCompile(`\s{2,}`).Split(trim, -1)
		if len(cols) < 3 || cols[0] == "" {
			continue
		}
		bars := strings.Count(cols[2], "*")
		res = append(res, Network{SSID: cols[0], Security: cols[1], Signal: bars, Connected: connected})
	}
	return res
}

// Iwd controls iwd through iwctl.
type Iwd struct {
	Iface string // default wlan0
	run   func(ctx context.Context, args ...string) (string, error)
}

func NewIwd(iface string) *Iwd {
	if iface == "" {
		iface = "wlan0"
	}
	w := &Iwd{Iface: iface}
	w.run = func(ctx context.Context, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "iwctl", args...).CombinedOutput()
		return string(out), err
	}
	return w
}

func (w *Iwd) Status() Status {
	st := Status{}
	if _, err := os.Stat("/sys/class/net/" + w.Iface); err != nil {
		return st
	}
	st.Available = true
	out, _ := w.run(context.Background(), "station", w.Iface, "show")
	for _, l := range strings.Split(ansi.ReplaceAllString(out, ""), "\n") {
		f := strings.Fields(l)
		if len(f) >= 3 && f[0] == "Connected" && f[1] == "network" {
			st.SSID = strings.Join(f[2:], " ")
		}
	}
	st.IP = ifaceIP(w.Iface)
	return st
}

func (w *Iwd) Scan(ctx context.Context) ([]Network, error) {
	if out, err := w.run(ctx, "station", w.Iface, "scan"); err != nil && !strings.Contains(out, "Operation already in progress") {
		return nil, fmt.Errorf("scan: %v: %s", err, strings.TrimSpace(out))
	}
	time.Sleep(2 * time.Second)
	out, err := w.run(ctx, "station", w.Iface, "get-networks")
	if err != nil {
		return nil, fmt.Errorf("get-networks: %v", err)
	}
	return ParseNetworks(out), nil
}

func (w *Iwd) Connect(ctx context.Context, ssid, pass string) error {
	if ssid == "" || strings.ContainsAny(ssid, "\x00\n") {
		return errors.New("invalid ssid")
	}
	args := []string{}
	if pass != "" {
		// iwctl accepts --passphrase; this keeps it out of an interactive prompt
		args = append(args, "--passphrase", pass)
	}
	args = append(args, "station", w.Iface, "connect", ssid)
	out, err := w.run(ctx, args...)
	if err != nil {
		return fmt.Errorf("could not connect: %s", firstLine(strings.TrimSpace(ansi.ReplaceAllString(out, ""))))
	}
	return nil
}

func (w *Iwd) Forget(ssid string) error {
	_, err := w.run(context.Background(), "known-networks", ssid, "forget")
	return err
}

func (w *Iwd) StartHotspot(ssid, pass string) error {
	ctx := context.Background()
	if _, err := w.run(ctx, "device", w.Iface, "set-property", "Mode", "ap"); err != nil {
		return fmt.Errorf("switch to AP mode: %w", err)
	}
	if out, err := w.run(ctx, "ap", w.Iface, "start", ssid, pass); err != nil {
		return fmt.Errorf("start hotspot: %s", firstLine(out))
	}
	return nil
}

func (w *Iwd) StopHotspot() error {
	ctx := context.Background()
	w.run(ctx, "ap", w.Iface, "stop")
	_, err := w.run(ctx, "device", w.Iface, "set-property", "Mode", "station")
	return err
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

func ifaceIP(name string) string {
	ifc, err := net.InterfaceByName(name)
	if err != nil {
		return ""
	}
	addrs, _ := ifc.Addrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
			return ipn.IP.String()
		}
	}
	return ""
}

// Fake is a development Wi-Fi.
type Fake struct {
	mu    sync.Mutex
	st    Status
	Known map[string]string
}

func NewFake() *Fake           { return &Fake{st: Status{Available: true}, Known: map[string]string{}} }
func (f *Fake) Status() Status { f.mu.Lock(); defer f.mu.Unlock(); return f.st }
func (f *Fake) Scan(context.Context) ([]Network, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := []Network{{SSID: "Studio-5G", Security: "psk", Signal: 4}, {SSID: "Cafe Guest", Security: "open", Signal: 2}, {SSID: "Neighbour", Security: "psk", Signal: 1}}
	for i := range n {
		n[i].Connected = n[i].SSID == f.st.SSID
	}
	return n, nil
}
func (f *Fake) Connect(_ context.Context, ssid, pass string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ssid == "Studio-5G" && pass != "correct-horse" {
		return errors.New("could not connect: wrong passphrase")
	}
	f.st.SSID, f.st.IP, f.st.Hotspot = ssid, "192.168.1.42", false
	f.Known[ssid] = pass
	return nil
}
func (f *Fake) Forget(ssid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.Known, ssid)
	if f.st.SSID == ssid {
		f.st.SSID, f.st.IP = "", ""
	}
	return nil
}
func (f *Fake) StartHotspot(ssid, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.st.Hotspot, f.st.HotspotSSID, f.st.SSID, f.st.IP = true, ssid, "", "192.168.50.1"
	return nil
}
func (f *Fake) StopHotspot() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.st.Hotspot, f.st.HotspotSSID, f.st.IP = false, "", ""
	return nil
}
