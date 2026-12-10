// Package ble holds the protocol of the Bluetooth Low Energy service the Android app uses, independent of
// the Bluetooth stack: the three characteristics (status, command, wifi) with the same UUIDs and JSON
// payloads as the old box, so the existing app keeps working. The transport (BlueZ GATT server with
// passkey pairing) plugs in through the Transport interface; see docs/ble.md for its status.
package ble

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
)

// UUIDs of the service and its characteristics (unchanged from the old box).
const (
	ServiceUUID = "7a6b0001-1b2c-4d3e-8f40-6c6262626f78"
	StatusUUID  = "7a6b0002-1b2c-4d3e-8f40-6c6262626f78" // read, notify
	CommandUUID = "7a6b0003-1b2c-4d3e-8f40-6c6262626f78" // write
	WifiUUID    = "7a6b0004-1b2c-4d3e-8f40-6c6262626f78" // read
)

// Source is what the service reads from the box.
type Source interface {
	Running() bool
	Lines() []string // short text lines for the app's status card
	Drive() string
	Addresses() []string
	Hotspot() (ssid, psk string, ok bool)
	TempC() float64
	UnderVoltage() bool
	LastMessage() string
}

// Actions is what a phone may do over Bluetooth. Starting a backup is copy-only by construction:
// the engine has no delete path.
type Actions interface {
	StartDefaultBackup() (string, error) // "started", "running", "no_default"
	StopBackup() error
	Reboot() error
	PowerOff() error
}

// Status is the JSON of the status characteristic.
type Status struct {
	S  string   `json:"s"`  // ready | running
	L  []string `json:"l"`  // display lines
	D  string   `json:"d"`  // backup drive
	IP []string `json:"ip"` // addresses
	H  string   `json:"h"`  // hotspot name
	T  float64  `json:"t"`  // CPU temperature
	V  bool     `json:"v"`  // under-voltage
	M  string   `json:"m"`  // last message
}

// BuildStatus makes the status payload. It is cut to fit one notification when needed.
func BuildStatus(src Source) []byte {
	st := Status{S: "ready", L: src.Lines(), D: src.Drive(), IP: src.Addresses(), T: round1(src.TempC()), V: src.UnderVoltage(), M: src.LastMessage()}
	if src.Running() {
		st.S = "running"
	}
	if ssid, _, ok := src.Hotspot(); ok {
		st.H = ssid
	}
	b, _ := json.Marshal(st)
	for len(b) > 512 && len(st.L) > 0 {
		st.L = st.L[:len(st.L)-1]
		b, _ = json.Marshal(st)
	}
	return b
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

// WifiPayload is the JSON of the wifi characteristic: how the phone joins the box.
func WifiPayload(src Source) []byte {
	ssid, psk, ok := src.Hotspot()
	m := map[string]any{"ip": "10.41.0.1", "lan": src.Addresses()}
	if ok {
		m["ssid"], m["pw"] = ssid, psk
	}
	b, _ := json.Marshal(m)
	return b
}

// Command is the JSON a phone writes to the command characteristic.
type Command struct {
	C string `json:"c"` // start | stop | reboot | poweroff
}

// ErrBadCommand is returned for something the box does not know.
var ErrBadCommand = errors.New("unknown command")

// Handle executes a command written by a paired phone and returns a short result word.
func Handle(a Actions, payload []byte) (string, error) {
	var c Command
	if err := json.Unmarshal(payload, &c); err != nil {
		return "", ErrBadCommand
	}
	switch c.C {
	case "start":
		return a.StartDefaultBackup()
	case "stop":
		return "stopped", a.StopBackup()
	case "reboot":
		return "rebooting", a.Reboot()
	case "poweroff":
		return "powering_off", a.PowerOff()
	}
	return "", ErrBadCommand
}

// Passkey makes the 6-digit code shown on the box's screen for pairing.
func Passkey() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// Transport is the Bluetooth stack side (BlueZ over D-Bus). Not implemented in this tree yet.
type Transport interface {
	Serve(src Source, act Actions, showPasskey func(code string)) error
	Notify(status []byte)
	Close() error
}
