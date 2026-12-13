//go:build linux

package devices

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Linux is the real backend: kernel uevents over netlink for hotplug, sysfs
// and the udev database for identification, mount(2) for mounting. It needs
// root (CAP_SYS_ADMIN) and a running udevd (systemd-udevd) so that
// ID_FS_* properties are available.
type Linux struct {
	MountBase string // e.g. /run/backupbox/media
	Sys       string // default /sys
	UdevData  string // default /run/udev/data
	Dev       string // default /dev

	mu      sync.Mutex
	present map[string]bool
	mounts  map[string]string // mountpoint -> device
}

func NewLinux(mountBase string) *Linux {
	return &Linux{MountBase: mountBase, Sys: "/sys", UdevData: "/run/udev/data", Dev: "/dev",
		present: map[string]bool{}, mounts: map[string]string{}}
}

// Uevent is a parsed kernel uevent.
type Uevent struct {
	Action, Subsystem, DevType, DevName string
}

// ParseUevent parses "add@/devices/..\0KEY=VAL\0..." messages.
func ParseUevent(msg []byte) (Uevent, bool) {
	parts := bytes.Split(msg, []byte{0})
	if len(parts) < 2 || !bytes.Contains(parts[0], []byte("@")) {
		return Uevent{}, false // e.g. udev-format "libudev" messages
	}
	var u Uevent
	for _, p := range parts[1:] {
		k, v, ok := strings.Cut(string(p), "=")
		if !ok {
			continue
		}
		switch k {
		case "ACTION":
			u.Action = v
		case "SUBSYSTEM":
			u.Subsystem = v
		case "DEVTYPE":
			u.DevType = v
		case "DEVNAME":
			u.DevName = filepath.Base(v)
		}
	}
	return u, u.Action != ""
}

func (l *Linux) Run(ctx context.Context, add func(Info), remove func(string)) error {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, 15 /* NETLINK_KOBJECT_UEVENT */)
	if err != nil {
		return fmt.Errorf("uevent socket: %w", err)
	}
	if err := syscall.Bind(fd, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK, Groups: 1, Pid: uint32(os.Getpid())}); err != nil {
		syscall.Close(fd)
		return fmt.Errorf("uevent bind: %w", err)
	}
	go func() { <-ctx.Done(); syscall.Close(fd) }()

	// Initial scan (devices present at boot or when the daemon restarts).
	// Subscribed first, so nothing is missed between scan and listen.
	go l.scan(ctx, add)

	buf := make([]byte, 16384)
	for {
		n, _, err := syscall.Recvfrom(fd, buf, 0)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return err
		}
		u, ok := ParseUevent(buf[:n])
		if !ok || u.Subsystem != "block" || u.DevName == "" {
			continue
		}
		name := u.DevName
		switch u.Action {
		case "remove":
			l.forget(name, remove)
		case "add", "change":
			go l.settleAndAdd(ctx, name, add, remove)
		}
	}
}

func (l *Linux) forget(name string, remove func(string)) {
	l.mu.Lock()
	was := l.present[name]
	delete(l.present, name)
	l.mu.Unlock()
	if was {
		remove(name)
	}
}

func (l *Linux) scan(ctx context.Context, add func(Info)) {
	ents, _ := os.ReadDir(filepath.Join(l.Sys, "class", "block"))
	for _, e := range ents {
		l.settleAndAdd(ctx, e.Name(), add, func(string) {})
	}
}

// settleAndAdd waits until udev has identified the filesystem, then reports it.
func (l *Linux) settleAndAdd(ctx context.Context, name string, add func(Info), remove func(string)) {
	for try := 0; try < 25; try++ {
		if ctx.Err() != nil {
			return
		}
		i, err := l.Probe(name)
		if err != nil {
			// gone again, or size 0 (reader without media)
			l.forget(name, remove)
			return
		}
		if i.FSType != "" {
			l.mu.Lock()
			dup := l.present[name]
			l.present[name] = true
			l.mu.Unlock()
			if !dup {
				add(i)
			}
			return
		}
		// a whole disk that has partitions is not itself a filesystem
		if l.hasPartitions(name) {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func (l *Linux) hasPartitions(disk string) bool {
	m, _ := filepath.Glob(filepath.Join(l.Sys, "class", "block", disk, disk+"*", "partition"))
	if len(m) > 0 {
		return true
	}
	m, _ = filepath.Glob(filepath.Join(l.Sys, "class", "block", disk, disk+"p*", "partition"))
	return len(m) > 0
}

// Probe identifies one block device from sysfs and the udev database.
func (l *Linux) Probe(name string) (Info, error) {
	base := filepath.Join(l.Sys, "class", "block", name)
	real, err := filepath.EvalSymlinks(base)
	if err != nil {
		return Info{}, err
	}
	sectors := readInt64(filepath.Join(base, "size"))
	if sectors <= 0 {
		return Info{}, errors.New("no media")
	}
	i := Info{Name: name, Disk: name, Size: sectors * 512, Bus: BusFromSysPath(real)}
	if _, err := os.Stat(filepath.Join(base, "partition")); err == nil {
		i.Disk = filepath.Base(filepath.Dir(real))
	}
	i.Removable = readInt64(filepath.Join(l.Sys, "class", "block", i.Disk, "removable")) == 1
	devnum := strings.TrimSpace(readFile(filepath.Join(base, "dev")))
	if devnum != "" {
		props := ParseUdevData(readFile(filepath.Join(l.UdevData, "b"+devnum)))
		i.FSType, i.FSUUID, i.Label, i.Model = props["ID_FS_TYPE"], props["ID_FS_UUID"], props["ID_FS_LABEL"], props["ID_MODEL"]
	}
	return i, nil
}

// BusFromSysPath derives the bus from the device's resolved sysfs path.
func BusFromSysPath(p string) string {
	switch {
	case strings.Contains(p, "/usb"):
		return "usb"
	case strings.Contains(p, "/nvme"):
		return "nvme"
	case strings.Contains(p, "/mmc"):
		return "mmc"
	case strings.Contains(p, "/ata"):
		return "sata"
	}
	return "other"
}

// ParseUdevData extracts E:KEY=VALUE lines from a /run/udev/data file.
func ParseUdevData(s string) map[string]string {
	m := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		if line := sc.Text(); strings.HasPrefix(line, "E:") {
			if k, v, ok := strings.Cut(line[2:], "="); ok {
				m[k] = v
			}
		}
	}
	return m
}

func readFile(p string) string { b, _ := os.ReadFile(p); return string(b) }
func readInt64(p string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(readFile(p)), 10, 64)
	return v
}

// ---- mounting ----

func fsParams(fstype string) (typ, data string) {
	switch fstype {
	case "vfat":
		return "vfat", "iocharset=utf8,shortname=mixed"
	case "exfat":
		return "exfat", "iocharset=utf8"
	case "ntfs":
		return "ntfs3", ""
	}
	return fstype, ""
}

var unsafeName = strings.NewReplacer("/", "_", "\\", "_", " ", "_", "..", "_")

func (l *Linux) Mount(i Info, ro bool) (string, error) {
	node := filepath.Join(l.Dev, i.Name)
	for t := 0; t < 20; t++ { // devtmpfs node may lag the uevent
		if _, err := os.Stat(node); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	mp := filepath.Join(l.MountBase, unsafeName.Replace(i.Name))
	if err := os.MkdirAll(mp, 0o755); err != nil {
		return "", err
	}
	var flags uintptr = syscall.MS_NOSUID | syscall.MS_NODEV | syscall.MS_NOEXEC | syscall.MS_NOATIME
	if ro {
		flags |= syscall.MS_RDONLY
	}
	typ, data := fsParams(i.FSType)
	if err := syscall.Mount(node, mp, typ, flags, data); err != nil {
		os.Remove(mp)
		return "", fmt.Errorf("mount %s (%s): %w", node, typ, err)
	}
	l.mu.Lock()
	l.mounts[mp] = i.Name
	l.mu.Unlock()
	return mp, nil
}

func (l *Linux) Remount(mp string, ro bool) error {
	var flags uintptr = syscall.MS_REMOUNT | syscall.MS_NOSUID | syscall.MS_NODEV | syscall.MS_NOEXEC | syscall.MS_NOATIME
	if ro {
		flags |= syscall.MS_RDONLY
	}
	return syscall.Mount("", mp, "", flags, "")
}

func (l *Linux) Unmount(mp string) error {
	syscall.Sync()
	err := syscall.Unmount(mp, 0)
	if errors.Is(err, syscall.EBUSY) {
		log.Printf("devices: %s busy, detaching lazily", mp)
		err = syscall.Unmount(mp, syscall.MNT_DETACH)
	}
	if err == nil || errors.Is(err, syscall.EINVAL) { // EINVAL: not a mountpoint any more
		os.Remove(mp)
		l.mu.Lock()
		delete(l.mounts, mp)
		l.mu.Unlock()
		return nil
	}
	return err
}

// FindOSDisk returns the disk (e.g. mmcblk0, nvme0n1) that holds the running
// root filesystem, so the daemon never mounts or offers it.
func FindOSDisk(mountinfoPath, sys string) string {
	f, err := os.Open(mountinfoPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) > 4 && fields[4] == "/" {
			real, err := filepath.EvalSymlinks(filepath.Join(sys, "dev", "block", fields[2]))
			if err != nil {
				return ""
			}
			if _, err := os.Stat(filepath.Join(real, "partition")); err == nil {
				return filepath.Base(filepath.Dir(real))
			}
			return filepath.Base(real)
		}
	}
	return ""
}
