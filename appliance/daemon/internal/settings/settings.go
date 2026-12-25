// Package settings stores the user's settings as one JSON file, written atomically.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

// Settings are all user-changeable options. Zero values are safe; Defaults fills the useful ones.
type Settings struct {
	FilesView         string `json:"files_view"`          // large, grid, small, list: how Files looks on the box's own screen
	FilesSort         string `json:"files_sort"`          // name, date, size, type; with - in front: the other way round
	Theme             string `json:"theme"`               // dark, light
	BoxName           string `json:"box_name"`            // shown on the screen; the network name stays
	Logo              string `json:"logo"`                // yws, none
	Language          string `json:"language"`            // en, de, es, fr
	BrightnessPct     int    `json:"brightness"`          // 5..100
	ScreenOffMin      int    `json:"screen_off_min"`      // 0 never, 1, 2, 5, 10
	LightSleep        bool   `json:"light_sleep"`         // cores off / powersave when the screen is off
	AfterBackup       string `json:"after_backup"`        // stay, sleep, off
	IdleOffMin        int    `json:"idle_off_min"`        // 0 never, 30, 60, 120
	AfterTransfer     string `json:"after_transfer"`      // stay, sleep, off
	Timezone          string `json:"timezone"`            // IANA
	Clock24h          bool   `json:"clock_24h"`           // UI shows 12 h unless true
	MirrorDrive       string `json:"mirror_drive"`        // device ID of the second-copy drive
	MirrorAuto        bool   `json:"mirror_auto"`         // start the second copy after every backup
	BackupDrive       string `json:"backup_drive"`        // device ID chosen as backup drive ("" = first NVMe)
	HotspotFallback   bool   `json:"hotspot_fallback"`    // open own network when no known Wi-Fi is in range
	DeepVerify        bool   `json:"deep_verify"`         // also re-hash files that were already on the drive
	SSHEnabled        bool   `json:"ssh_enabled"`         // off by default
	UpdateAutoCheck   bool   `json:"update_auto_check"`   // look for a new version twice a day (needs an update server)
	UpdateAutoInstall bool   `json:"update_auto_install"` // also download and install it into the other slot when the box is idle; it never restarts by itself
	UpdateAutoRestart bool   `json:"update_auto_restart"` // restart into an installed update when nothing runs and no card is in
	UpdateChannel     string `json:"update_channel"`      // stable | beta
	WifiOff           bool   `json:"wifi_off"`            // switched off in the control center
	MacMode           bool   `json:"mac_mode"`            // Samba's additions for Macs, off until proven on a real one
	FTPEnabled        bool   `json:"ftp_enabled"`         // FTP server for the drives, off by default
	CameraFTP         bool   `json:"camera_ftp"`          // cameras may send photos over Wi-Fi, off by default
	FTPPort           int    `json:"ftp_port"`            // 21 unless changed
	// what "Copy to" in Files made last; the newer one of this and the last backup carries the NEW tag
	LastCopy struct {
		Medium string   `json:"medium"`
		Paths  []string `json:"paths"`
		Time   int64    `json:"time"`
	} `json:"last_copy"`
	LastProject struct {
		Client string `json:"client"`
		Event  string `json:"event"`
		Crew   string `json:"crew"`
		Card   string `json:"card"`
	} `json:"last_project"`
	Battery struct {
		Cells           int     `json:"cells"`
		ShuntOhm        float64 `json:"shunt_ohm"`
		CapacityMAh     int     `json:"capacity_mah"`
		InternalMOhm    float64 `json:"internal_mohm"`
		ShutdownPercent int     `json:"shutdown_percent"`
		InvertCurrent   bool    `json:"invert_current"`
	} `json:"battery"`
}

// DefaultChannel is the update channel of a box that never chose one (developer images set beta).
var DefaultChannel = "stable"

// DefaultUnattended makes a box that never chose install updates and restart into them by itself.
var DefaultUnattended bool

// Defaults returns the factory settings.
func Defaults() Settings {
	s := Settings{
		FilesView: "grid", FilesSort: "name", BoxName: "Backup Box", Logo: "yws", Language: "en", Theme: "dark", BrightnessPct: 100, ScreenOffMin: 5, LightSleep: true, AfterBackup: "stay",
		AfterTransfer: "stay", Timezone: "UTC", HotspotFallback: true, FTPPort: 21, UpdateAutoCheck: true, UpdateChannel: DefaultChannel,
		UpdateAutoInstall: DefaultUnattended, UpdateAutoRestart: DefaultUnattended,
	}
	s.Battery.InvertCurrent = true
	return s
}

// Store keeps the settings in memory and on disk.
type Store struct {
	mu   sync.RWMutex
	path string
	cur  Settings
	subs []func(Settings)
}

// Open loads path (defaults when missing or damaged).
func Open(path string) *Store {
	st := &Store{path: path, cur: Defaults()}
	if b, err := os.ReadFile(path); err == nil {
		s := Defaults()
		if json.Unmarshal(b, &s) == nil {
			st.cur = s
		}
	} else if errors.Is(err, os.ErrNotExist) {
		// First start: write the defaults down. They come from the image, and a later update must not
		// change what this box follows (a developer box stays on beta, a user's box on stable).
		if b, err := json.MarshalIndent(st.cur, "", " "); err == nil {
			_ = writeAtomic(path, b)
		}
	}
	return st
}

// Get returns a copy of the settings.
func (s *Store) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur
}

// Subscribe registers a function called after every change.
func (s *Store) Subscribe(f func(Settings)) {
	s.mu.Lock()
	s.subs = append(s.subs, f)
	s.mu.Unlock()
}

// Validate rejects values the UI must never send.
func Validate(n Settings) error {
	in := func(v int, ok ...int) bool {
		for _, o := range ok {
			if v == o {
				return true
			}
		}
		return false
	}
	switch {
	case !in(len(n.Language), 2) || (n.Language != "en" && n.Language != "de" && n.Language != "es" && n.Language != "fr"):
		return fmt.Errorf("language must be en, de, es or fr")
	case strings.TrimSpace(n.BoxName) == "" || utf8.RuneCountInString(n.BoxName) > 24 || strings.ContainsAny(n.BoxName, "\r\n\t\x00"):
		return fmt.Errorf("the box name must have 1 to 24 characters")
	case n.Logo != "yws" && n.Logo != "none":
		return fmt.Errorf("logo must be yws or none")
	case n.FilesView != "large" && n.FilesView != "grid" && n.FilesView != "small" && n.FilesView != "list":
		return fmt.Errorf("files view must be large, grid, small or list")
	case !strings.Contains(" name date size type ", " "+strings.TrimPrefix(n.FilesSort, "-")+" "):
		return fmt.Errorf("files must be sorted by name, date, size or type")
	case n.Theme != "dark" && n.Theme != "light":
		return fmt.Errorf("theme must be dark or light")
	case n.BrightnessPct < 5 || n.BrightnessPct > 100:
		return fmt.Errorf("brightness must be 5-100")
	case !in(n.ScreenOffMin, 0, 1, 2, 5, 10):
		return fmt.Errorf("screen off must be never, 1, 2, 5 or 10 minutes")
	case n.AfterBackup != "stay" && n.AfterBackup != "sleep" && n.AfterBackup != "off":
		return fmt.Errorf("after backup must be stay, sleep or off")
	case n.AfterTransfer != "stay" && n.AfterTransfer != "sleep" && n.AfterTransfer != "off":
		return fmt.Errorf("after transfer must be stay, sleep or off")
	case n.UpdateChannel != "stable" && n.UpdateChannel != "beta":
		return fmt.Errorf("update channel must be stable or beta")
	case n.FTPPort < 1 || n.FTPPort > 65535:
		return fmt.Errorf("FTP port must be 1-65535")
	case !in(n.IdleOffMin, 0, 30, 60, 120):
		return fmt.Errorf("idle power-off must be never, 30, 60 or 120 minutes")
	}
	return nil
}

// Update validates and stores new settings.
func (s *Store) Update(fn func(*Settings)) error {
	s.mu.Lock()
	n := s.cur
	fn(&n)
	if err := Validate(n); err != nil {
		s.mu.Unlock()
		return err
	}
	b, _ := json.MarshalIndent(n, "", " ")
	if err := writeAtomic(s.path, b); err != nil {
		s.mu.Unlock()
		return err
	}
	s.cur = n
	subs := append([]func(Settings){}, s.subs...)
	s.mu.Unlock()
	for _, f := range subs {
		f(n)
	}
	return nil
}

func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	f.Close()
	return os.Rename(tmp, path)
}
