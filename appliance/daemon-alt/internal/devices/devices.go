// Package devices detects storage hotplug, classifies devices as backup
// source or backup target, and mounts them.
//
// Backends: Linux (kernel uevent netlink + sysfs/udev db + mount(2)) and Fake
// (directories, for development and tests). The Manager holds the policy.
package devices

import (
	"context"
	"log"
	"sort"
	"strings"
	"sync"
)

// Info describes a block device or partition that carries a filesystem.
type Info struct {
	Name      string `json:"name"`    // kernel name, e.g. sda1, mmcblk1p1, nvme0n1p1
	Disk      string `json:"disk"`    // parent disk, e.g. sda
	Label     string `json:"label"`   // filesystem label
	FSUUID    string `json:"fs_uuid"` // filesystem UUID
	FSType    string `json:"fs_type"` // vfat, exfat, ext4, ntfs ...
	Bus       string `json:"bus"`     // usb | mmc | nvme | sata | other
	Removable bool   `json:"removable"`
	Size      int64  `json:"size"` // bytes
	Model     string `json:"model,omitempty"`
}

// Kind is the role the policy assigned.
type Kind string

const (
	KindSource Kind = "source"
	KindTarget Kind = "target"
	KindIgnore Kind = "ignore"
)

// Backend is the OS-specific part.
type Backend interface {
	// Run emits an add for every device present at start, then live changes,
	// until ctx is cancelled. remove carries only Info.Name.
	Run(ctx context.Context, add func(Info), remove func(name string)) error
	// Mount mounts the device and returns the mount point.
	Mount(i Info, readOnly bool) (string, error)
	Remount(mountPoint string, readOnly bool) error
	Unmount(mountPoint string) error
}

// Policy decides roles.
type Policy struct {
	OSDisk      string // disk we booted from (never touched), e.g. mmcblk0
	TargetLabel string // any device with this label is the backup target
	TargetBus   string // devices on this bus (not the OS disk) are targets; default nvme
}

var okFS = map[string]bool{"vfat": true, "exfat": true, "ext4": true, "ext3": true, "ext2": true, "ntfs": true, "ntfs3": true, "xfs": true, "btrfs": true, "hfsplus": true, "f2fs": true}

// Classify applies the policy. Pure function, unit-tested.
func (p Policy) Classify(i Info) Kind {
	n := i.Name
	for _, pre := range []string{"loop", "ram", "zram", "dm-", "mtdblock", "md", "sr", "fd"} {
		if strings.HasPrefix(n, pre) {
			return KindIgnore
		}
	}
	if p.OSDisk != "" && i.Disk == p.OSDisk {
		return KindIgnore
	}
	if !okFS[i.FSType] {
		return KindIgnore
	}
	if p.TargetLabel != "" && i.Label == p.TargetLabel {
		return KindTarget
	}
	bus := p.TargetBus
	if bus == "" {
		bus = "nvme"
	}
	if i.Bus == bus {
		return KindTarget
	}
	return KindSource
}

// Mounted is a classified, mounted device.
type Mounted struct {
	Info
	Kind  Kind   `json:"kind"`
	Mount string `json:"mount"`
	RO    bool   `json:"ro"`
	Error string `json:"error,omitempty"`
}

// Manager keeps the live device table.
type Manager struct {
	be     Backend
	policy Policy
	mu     sync.Mutex
	devs   map[string]*Mounted
	notify func()
}

func NewManager(be Backend, p Policy, onChange func()) *Manager {
	if onChange == nil {
		onChange = func() {}
	}
	return &Manager{be: be, policy: p, devs: map[string]*Mounted{}, notify: onChange}
}

// Run blocks, feeding the backend into the table.
func (m *Manager) Run(ctx context.Context) error {
	return m.be.Run(ctx, m.add, m.remove)
}

func (m *Manager) add(i Info) {
	kind := m.policy.Classify(i)
	if kind == KindIgnore {
		return
	}
	m.mu.Lock()
	if cur, ok := m.devs[i.Name]; ok && cur.Mount != "" {
		m.mu.Unlock()
		return
	}
	// Only one target at a time: the first one wins.
	if kind == KindTarget {
		for _, d := range m.devs {
			if d.Kind == KindTarget && d.Mount != "" {
				m.mu.Unlock()
				log.Printf("devices: second backup target %s ignored (using %s)", i.Name, d.Name)
				return
			}
		}
	}
	m.mu.Unlock()

	ro := kind == KindSource // cards are mounted read-only: nothing can modify them
	mp, err := m.be.Mount(i, ro)
	d := &Mounted{Info: i, Kind: kind, Mount: mp, RO: ro}
	if err != nil {
		d.Error = err.Error()
		log.Printf("devices: mount %s failed: %v", i.Name, err)
	} else {
		log.Printf("devices: %s %s (%s, %s) mounted at %s", kind, i.Name, i.FSType, i.Label, mp)
	}
	m.mu.Lock()
	m.devs[i.Name] = d
	m.mu.Unlock()
	m.notify()
}

func (m *Manager) remove(name string) {
	m.mu.Lock()
	d, ok := m.devs[name]
	if ok {
		delete(m.devs, name)
	}
	m.mu.Unlock()
	if !ok {
		return
	}
	if d.Mount != "" {
		if err := m.be.Unmount(d.Mount); err != nil {
			log.Printf("devices: unmount %s: %v", d.Mount, err)
		}
	}
	log.Printf("devices: %s removed", name)
	m.notify()
}

// Eject unmounts a device so it can be pulled safely.
func (m *Manager) Eject(name string) error {
	m.mu.Lock()
	d, ok := m.devs[name]
	m.mu.Unlock()
	if !ok {
		return nil
	}
	if d.Mount != "" {
		if err := m.be.Unmount(d.Mount); err != nil {
			return err
		}
	}
	m.mu.Lock()
	d.Mount = ""
	d.Error = "ejected"
	m.mu.Unlock()
	m.notify()
	return nil
}

// Remount switches a mount between ro and rw (used to write the card ID file).
func (m *Manager) Remount(name string, readOnly bool) error {
	m.mu.Lock()
	d, ok := m.devs[name]
	m.mu.Unlock()
	if !ok || d.Mount == "" {
		return errNotMounted
	}
	if err := m.be.Remount(d.Mount, readOnly); err != nil {
		return err
	}
	m.mu.Lock()
	d.RO = readOnly
	m.mu.Unlock()
	return nil
}

// Snapshot returns sources (sorted by name) and the target, if any.
func (m *Manager) Snapshot() (sources []Mounted, target *Mounted) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.devs {
		c := *d
		if d.Kind == KindTarget {
			if d.Mount != "" {
				cc := c
				target = &cc
			}
			continue
		}
		sources = append(sources, c)
	}
	sort.Slice(sources, func(a, b int) bool { return sources[a].Name < sources[b].Name })
	return
}

// Source returns a mounted source by name.
func (m *Manager) Source(name string) (Mounted, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devs[name]
	if !ok || d.Kind != KindSource || d.Mount == "" {
		return Mounted{}, false
	}
	return *d, true
}
