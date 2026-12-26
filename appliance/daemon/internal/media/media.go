// Package media finds the drives and cards that are plugged in, mounts them, and tells the rest
// of the system when a card appears or disappears.
//
// Discovery reads /sys/class/block, the udev database (/run/udev/data) and /proc/self/mountinfo;
// a Folder provider stands in for real hardware on a development machine.
package media

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// Kind says what a device is used for.
type Kind string

const (
	KindCard   Kind = "card"   // SD / CF / USB card reader: a backup source
	KindBackup Kind = "backup" // the backup drive (NVMe)
	KindDrive  Kind = "drive"  // another drive: mirror target, copy target
	KindOther  Kind = "other"
)

// Device is one file system that can be mounted.
type Device struct {
	ID        string `json:"id"`    // stable: file system UUID, else the device name
	Dev       string `json:"dev"`   // /dev/sda1
	Label     string `json:"label"` // file system label
	FSType    string `json:"fstype"`
	UUID      string `json:"uuid"`
	Model     string `json:"model"`
	Kind      Kind   `json:"kind"`
	Size      int64  `json:"size"`
	Removable bool   `json:"removable"`
	Mount     string `json:"mount"` // empty when not mounted
	ReadOnly  bool   `json:"read_only"`
	Seq       string `json:"-"` // the kernel's number of this medium: another one after every change of the card
}

// Provider lists the devices that are present now.
type Provider interface {
	List() ([]Device, error)
}

// Mounter mounts and unmounts file systems.
type Mounter interface {
	Mount(dev, fstype, target string, readOnly bool) error
	Remount(target string, readOnly bool) error
	Unmount(target string) error
	Detach(target string) error // for a device that was pulled out: always succeeds, also while files are open
}

// Event is a change of the set of devices.
type Event struct {
	Type   string `json:"type"` // "added" or "removed"
	Device Device `json:"device"`
}

// Manager polls a Provider and keeps the devices mounted.
type Manager struct {
	prov    Provider
	mounter Mounter
	base    string // directory below which devices are mounted (/run/media)
	mu      sync.Mutex
	devs    map[string]Device
	subs    []func(Event)
	failed  map[string]time.Time
	closed  bool   // powering off
	Backup  string // ID of the chosen backup drive ("" = first backup kind)
}

// NewManager creates a manager. mounter may be nil when the provider already reports mounts.
func NewManager(p Provider, m Mounter, base string) *Manager {
	return &Manager{prov: p, mounter: m, base: base, devs: map[string]Device{}, failed: map[string]time.Time{}}
}

// Subscribe registers a callback for added/removed devices.
func (m *Manager) Subscribe(f func(Event)) {
	m.mu.Lock()
	m.subs = append(m.subs, f)
	m.mu.Unlock()
}

// Poll looks once, mounts new devices and reports changes.
func (m *Manager) Poll() error {
	list, err := m.prov.List()
	if err != nil {
		return err
	}
	now := map[string]Device{}
	for _, d := range list {
		now[d.ID] = d
	}
	var events []Event
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	// First what is gone, then what is new: two cards often have the same name and so the same folder. A card that was
	// pulled and put back between two looks has another device or number: its old mount is dead.
	for id, old := range m.devs {
		if d, ok := now[id]; ok && d.Dev == old.Dev && d.Seq == old.Seq {
			continue
		}
		if old.Mount != "" && m.mounter != nil {
			_ = m.mounter.Detach(old.Mount)
			if d, ok := now[id]; ok && d.Mount == old.Mount {
				d.Mount = ""
				now[id] = d
			}
		}
		delete(m.devs, id)
		delete(m.failed, id) // an ejected card may come back
		events = append(events, Event{"removed", old})
	}
	for id, d := range now {
		if old, ok := m.devs[id]; ok {
			if d.Mount == "" {
				d.Mount = old.Mount
			}
			now[id] = d
			continue
		}
		if d.Mount == "" && m.mounter != nil && d.FSType != "" {
			target := fmt.Sprintf("%s/%s", m.base, safeName(d))
			// cards are mounted read-only: a backup can never change a card
			ro := d.Kind == KindCard
			if last, bad := m.failed[id]; bad && time.Since(last) < 30*time.Second {
				delete(now, id)
				continue
			}
			if err := m.mounter.Mount(d.Dev, d.FSType, target, ro); err == nil {
				d.Mount, d.ReadOnly = target, ro
				delete(m.failed, id)
			} else {
				m.failed[id] = time.Now()
			}
			now[id] = d
		}
		events = append(events, Event{"added", now[id]})
	}
	m.devs = now
	subs := append([]func(Event){}, m.subs...)
	m.mu.Unlock()
	for _, e := range events {
		for _, s := range subs {
			s(e)
		}
	}
	return nil
}

// Run polls until stop is closed.
func (m *Manager) Run(every time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(every)
	defer t.Stop()
	_ = m.Poll()
	for {
		select {
		case <-t.C:
			_ = m.Poll()
		case <-stop:
			return
		}
	}
}

// Devices returns the devices, backup drive first, then cards, then others.
func (m *Manager) Devices() []Device {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Device, 0, len(m.devs))
	for _, d := range m.devs {
		out = append(out, d)
	}
	rank := map[Kind]int{KindBackup: 0, KindCard: 1, KindDrive: 2, KindOther: 3}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].Kind] != rank[out[j].Kind] {
			return rank[out[i].Kind] < rank[out[j].Kind]
		}
		return out[i].Dev < out[j].Dev
	})
	return out
}

// Get returns a device by ID.
func (m *Manager) Get(id string) (Device, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devs[id]
	return d, ok
}

// SetBackup chooses the backup drive by ID ("" = the first one of kind backup).
func (m *Manager) SetBackup(id string) {
	m.mu.Lock()
	m.Backup = id
	m.mu.Unlock()
}

// BackupDrive returns the chosen backup drive (or the first one of kind backup).
func (m *Manager) BackupDrive() (Device, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Backup != "" {
		d, ok := m.devs[m.Backup]
		return d, ok && d.Mount != ""
	}
	var best *Device
	for _, d := range m.devs {
		d := d
		if d.Kind == KindBackup && d.Mount != "" && (best == nil || d.Dev < best.Dev) {
			best = &d
		}
	}
	if best == nil {
		return Device{}, false
	}
	return *best, true
}

// Cards returns the mounted cards.
func (m *Manager) Cards() []Device {
	var out []Device
	for _, d := range m.Devices() {
		if d.Kind == KindCard && d.Mount != "" {
			out = append(out, d)
		}
	}
	return out
}

// Eject unmounts a device (it stays listed until it is unplugged).
func (m *Manager) Eject(id string) error {
	m.mu.Lock()
	d, ok := m.devs[id]
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("no such device")
	}
	if d.Mount == "" || m.mounter == nil {
		return nil
	}
	if err := m.mounter.Unmount(d.Mount); err != nil {
		return err
	}
	m.mu.Lock()
	d.Mount = ""
	m.devs[id] = d
	m.failed[id] = time.Now().Add(time.Hour) // do not mount it again until it is unplugged
	m.mu.Unlock()
	return nil
}

// Release forgets a drive that was ejected or worked on and looks again: the next poll sees it as new
// (it may have a new label or file system) and mounts it.
func (m *Manager) Release(id string) {
	m.mu.Lock()
	delete(m.failed, id)
	delete(m.devs, id)
	m.mu.Unlock()
	_ = m.Poll()
}

func safeName(d Device) string {
	n := d.UUID
	if n == "" {
		n = d.ID
	}
	b := []rune{}
	for _, c := range n {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			b = append(b, c)
		}
	}
	return string(b)
}

// Close unmounts every device for good: nothing is mounted again. A device that stays in use for longer than wait is
// made read-only, which completes it as well. It returns how many were unmounted, and the names of the others.
func (m *Manager) Close(wait time.Duration) (int, []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	if m.mounter == nil {
		return 0, nil
	}
	// All drives in turn until the time is over: one that is busy must not use up the time of the others.
	n, end := 0, time.Now().Add(wait)
	for {
		busy := 0
		for id, d := range m.devs {
			if d.Mount == "" {
				continue
			}
			if m.mounter.Unmount(d.Mount) != nil {
				busy++
				continue
			}
			d.Mount = ""
			m.devs[id] = d
			n++
		}
		if busy == 0 || !time.Now().Before(end) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	var stuck []string
	for id, d := range m.devs {
		if d.Mount != "" {
			_ = m.mounter.Remount(d.Mount, true)
			stuck = append(stuck, id)
		}
	}
	return n, stuck
}
