package ble

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type src struct{ running bool }

func (s src) Running() bool { return s.running }
func (s src) Lines() []string {
	return []string{"Backup running", strings.Repeat("x", 200), strings.Repeat("y", 200), strings.Repeat("z", 200)}
}
func (s src) Drive() string                   { return "BACKUP 1 TB" }
func (s src) Addresses() []string             { return []string{"192.168.1.5"} }
func (s src) Hotspot() (string, string, bool) { return "BackupBox-ab12", "pskpsk123", true }
func (s src) TempC() float64                  { return 51.26 }
func (s src) UnderVoltage() bool              { return false }
func (s src) LastMessage() string             { return "done" }

type act struct{ calls []string }

func (a *act) StartDefaultBackup() (string, error) {
	a.calls = append(a.calls, "start")
	return "started", nil
}
func (a *act) StopBackup() error { a.calls = append(a.calls, "stop"); return nil }
func (a *act) Reboot() error     { a.calls = append(a.calls, "reboot"); return nil }
func (a *act) PowerOff() error   { a.calls = append(a.calls, "poweroff"); return errors.New("x") }

func TestUUIDsAreTheOnesTheAppKnows(t *testing.T) {
	// the Android app (BleBox.kt) has these constants: they must never change
	for got, want := range map[string]string{
		ServiceUUID: "7a6b0001-1b2c-4d3e-8f40-6c6262626f78",
		StatusUUID:  "7a6b0002-1b2c-4d3e-8f40-6c6262626f78",
		CommandUUID: "7a6b0003-1b2c-4d3e-8f40-6c6262626f78",
		WifiUUID:    "7a6b0004-1b2c-4d3e-8f40-6c6262626f78",
	} {
		if got != want {
			t.Fatalf("%s != %s", got, want)
		}
	}
}

func TestStatusPayloadKeysAndSize(t *testing.T) {
	b := BuildStatus(src{running: true})
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"s", "l", "d", "ip", "h", "t", "v", "m"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing key %q", k)
		}
	}
	if m["s"] != "running" || m["h"] != "BackupBox-ab12" || m["t"].(float64) != 51.3 {
		t.Fatalf("%v", m)
	}
	if len(b) > 512 {
		t.Fatalf("payload %d bytes does not fit a notification", len(b))
	}
	if json.Unmarshal(BuildStatus(src{}), &m); m["s"] != "ready" {
		t.Fatal("ready")
	}
}

func TestWifiPayload(t *testing.T) {
	var m map[string]any
	json.Unmarshal(WifiPayload(src{}), &m)
	if m["ssid"] != "BackupBox-ab12" || m["pw"] != "pskpsk123" || m["ip"] != "10.41.0.1" {
		t.Fatalf("%v", m)
	}
}

func TestCommands(t *testing.T) {
	a := &act{}
	for payload, want := range map[string]string{`{"c":"start"}`: "started", `{"c":"stop"}`: "stopped", `{"c":"reboot"}`: "rebooting"} {
		if got, err := Handle(a, []byte(payload)); err != nil || got != want {
			t.Errorf("%s: %q %v", payload, got, err)
		}
	}
	if _, err := Handle(a, []byte(`{"c":"poweroff"}`)); err == nil {
		t.Fatal("errors must be passed on")
	}
	for _, bad := range []string{`{"c":"delete"}`, `nope`, `{}`} {
		if _, err := Handle(a, []byte(bad)); !errors.Is(err, ErrBadCommand) {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestPasskeySixDigits(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		p := Passkey()
		if len(p) != 6 {
			t.Fatal(p)
		}
		seen[p] = true
	}
	if len(seen) < 40 {
		t.Fatal("not random")
	}
}
