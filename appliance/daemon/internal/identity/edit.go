package identity

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Logins are the names and passwords the owner can change. An empty value keeps what is there.
type Logins struct {
	Password    string `json:"password"`
	SMBUser     string `json:"smb_user"`
	SMBPassword string `json:"smb_password"`
	HotspotSSID string `json:"hotspot_ssid"`
	HotspotPSK  string `json:"hotspot_psk"`
}

var userName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]{1,30}$`)

// printable: the values end up in configuration files line by line and in an HTTP header.
func printable(s string, min, max int) bool {
	if len(s) < min || len(s) > max || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if r < 32 || r > 126 {
			return false
		}
	}
	return true
}

// With returns a copy with the changed logins, or an error code for the page: bad_password, bad_user, bad_wifi_name.
func (i Identity) With(l Logins) (Identity, error) {
	for _, x := range []struct {
		v   string
		dst *string
		ok  bool
		err string
	}{
		{l.Password, &i.Password, printable(l.Password, 8, 63), "bad_password"},
		{l.SMBUser, &i.SMBUser, userName.MatchString(l.SMBUser) && !strings.EqualFold(l.SMBUser, "root"), "bad_user"},
		{l.SMBPassword, &i.SMBPassword, printable(l.SMBPassword, 8, 63), "bad_password"},
		{l.HotspotSSID, &i.HotspotSSID, printable(l.HotspotSSID, 1, 32), "bad_wifi_name"},
		{l.HotspotPSK, &i.HotspotPSK, printable(l.HotspotPSK, 8, 63), "bad_password"},
	} {
		if x.v == "" {
			continue
		}
		if !x.ok {
			return i, errors.New(x.err)
		}
		*x.dst = x.v
	}
	return i, nil
}

// Save writes the identity to its directory.
func (i Identity) Save(dir string) error {
	b, err := json.MarshalIndent(i, "", " ")
	if err != nil {
		return err
	}
	return writeSynced(filepath.Join(dir, idFile), b, 0o600)
}

// Device is the record of this box for service: who it is, and what the seller fills in.
type Device struct {
	ID           string `json:"id"`    // from the Pi's own serial number: the same after a new installation
	Board        string `json:"board"` // the Pi's serial number
	Model        string `json:"model"` // the Pi's model
	FirstStart   int64  `json:"first_start"`
	Serial       string `json:"serial"` // the seller's serial number
	Warranty     string `json:"warranty_until"`
	Subscription string `json:"subscription"`
}

const deviceFile = "device.json"

// OpenDevice loads the record, or makes it. fallback names the box when the board has no serial number.
func OpenDevice(dir, dtDir, fallback string) (Device, error) {
	read := func(n string) string {
		b, _ := os.ReadFile(filepath.Join(dtDir, n))
		return strings.Trim(string(b), "\x00 \n")
	}
	var d Device
	if b, err := os.ReadFile(filepath.Join(dir, deviceFile)); err == nil {
		_ = json.Unmarshal(b, &d)
	}
	board, model := read("serial-number"), read("model")
	if d.ID != "" && (board == "" || board == d.Board) {
		return d, nil
	}
	if board == "" {
		board = fallback
	}
	// a card moved to another Pi is another box; what the seller filled in belonged to the old one
	d = Device{ID: deviceID(board), Board: board, Model: model, FirstStart: time.Now().Unix()}
	return d, d.Save(dir)
}

// Save writes the record.
func (d Device) Save(dir string) error {
	b, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		return err
	}
	return writeSynced(filepath.Join(dir, deviceFile), b, 0o600)
}

// deviceID is BBX-XXXX-XXXX-XXXX, 60 bits of a hash without look-alike letters.
func deviceID(board string) string {
	const abc = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	h := sha256.Sum256([]byte("backupbox device " + board))
	out := "BBX"
	for i := 0; i < 12; i++ {
		if i%4 == 0 {
			out += "-"
		}
		out += string(abc[h[i]&31])
	}
	return out
}

// With returns a copy with the seller's fields; the warranty is a date (2028-12-24) or empty.
func (d Device) With(serial, warranty, subscription string) (Device, error) {
	serial, warranty, subscription = strings.TrimSpace(serial), strings.TrimSpace(warranty), strings.TrimSpace(subscription)
	if warranty != "" {
		if _, err := time.Parse("2006-01-02", warranty); err != nil {
			return d, errors.New("bad_date")
		}
	}
	if len(serial) > 60 || len(subscription) > 60 {
		return d, errors.New("too_long")
	}
	d.Serial, d.Warranty, d.Subscription = serial, warranty, subscription
	return d, nil
}
