// Package settings persists user settings (screen, sleep, power, Wi-Fi mode).
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type Screen struct {
	Brightness    int `json:"brightness"`    // 10..100 %
	DimAfterSec   int `json:"dim_after_s"`   // 0 = never
	SleepAfterSec int `json:"sleep_after_s"` // 0 = never (screen off, touch wakes)
	DimLevel      int `json:"dim_level"`     // 0..100 % while dimmed
}

type Power struct {
	OffAfterBackup   bool `json:"off_after_backup"`
	OffAfterTransfer bool `json:"off_after_transfer"`
}

type Wifi struct {
	// Hotspot: "auto" = start the setup hotspot only when no network is
	// reachable, "off" = never, "on" = always on.
	Hotspot string `json:"hotspot"`
}

type Backup struct {
	LastClient  string `json:"last_client"`
	LastEvent   string `json:"last_event"`
	LastCrew    string `json:"last_crew"`
	WriteCardID bool   `json:"write_card_id"` // put an ID file on cards (needs a writable card)
}

type Settings struct {
	Screen Screen `json:"screen"`
	Power  Power  `json:"power"`
	Wifi   Wifi   `json:"wifi"`
	Backup Backup `json:"backup"`
}

// Defaults are safe for a battery-powered field device.
func Defaults() Settings {
	return Settings{
		Screen: Screen{Brightness: 80, DimAfterSec: 60, SleepAfterSec: 180, DimLevel: 15},
		Wifi:   Wifi{Hotspot: "auto"},
		Backup: Backup{WriteCardID: true},
	}
}

// Validate normalises and checks a settings value.
func (s *Settings) Validate() error {
	clamp := func(v *int, lo, hi int) {
		if *v < lo {
			*v = lo
		}
		if *v > hi {
			*v = hi
		}
	}
	clamp(&s.Screen.Brightness, 10, 100)
	clamp(&s.Screen.DimLevel, 0, 100)
	clamp(&s.Screen.DimAfterSec, 0, 3600)
	clamp(&s.Screen.SleepAfterSec, 0, 7200)
	if s.Screen.SleepAfterSec != 0 && s.Screen.DimAfterSec != 0 && s.Screen.SleepAfterSec < s.Screen.DimAfterSec {
		s.Screen.SleepAfterSec = s.Screen.DimAfterSec
	}
	switch s.Wifi.Hotspot {
	case "auto", "off", "on":
	default:
		return fmt.Errorf("wifi.hotspot must be auto, off or on")
	}
	return nil
}

// Store is a concurrency-safe settings file.
type Store struct {
	mu   sync.Mutex
	path string
	cur  Settings
	subs []func(Settings)
}

// Open loads settings, falling back to defaults for a missing file.
func Open(path string) (*Store, error) {
	st := &Store{path: path, cur: Defaults()}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &st.cur); err != nil {
		// keep running with defaults rather than refusing to boot
		st.cur = Defaults()
	}
	if st.cur.Validate() != nil {
		st.cur = Defaults()
	}
	return st, nil
}

func (s *Store) Get() Settings { s.mu.Lock(); defer s.mu.Unlock(); return s.cur }

// OnChange registers a callback run after every successful Set.
func (s *Store) OnChange(f func(Settings)) { s.mu.Lock(); s.subs = append(s.subs, f); s.mu.Unlock() }

// Set validates, stores atomically and notifies subscribers.
func (s *Store) Set(n Settings) (Settings, error) {
	if err := n.Validate(); err != nil {
		return Settings{}, err
	}
	s.mu.Lock()
	s.cur = n
	err := s.save()
	subs := append([]func(Settings){}, s.subs...)
	s.mu.Unlock()
	if err != nil {
		return n, err
	}
	for _, f := range subs {
		f(n)
	}
	return n, nil
}

// Update applies fn to the current settings.
func (s *Store) Update(fn func(*Settings)) (Settings, error) {
	n := s.Get()
	fn(&n)
	return s.Set(n)
}

func (s *Store) save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s.cur, "", " ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Update2 is Update with an error-only result.
func (s *Store) Update2(fn func(*Settings)) error { _, err := s.Update(fn); return err }
