package media

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Sysfs finds devices from /sys, the udev database and /proc. The roots can be moved for tests.
type Sysfs struct {
	Sys, Udev, Mountinfo, Dev string
	PreferBackup              func(disk string) bool
}

// NewSysfs uses the real locations.
func NewSysfs() *Sysfs {
	return &Sysfs{Sys: "/sys", Udev: "/run/udev/data", Mountinfo: "/proc/self/mountinfo", Dev: "/dev"}
}

// ParseUdev reads the E: properties of a udev database file.
func ParseUdev(path string) map[string]string {
	props := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return props
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := sc.Text()
		if strings.HasPrefix(l, "E:") {
			if k, v, ok := strings.Cut(l[2:], "="); ok {
				props[k] = v
			}
		}
	}
	return props
}

func readTrim(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Mounts returns mount point and read-only flag by device number "maj:min".
func (s *Sysfs) mounts() map[string][2]string {
	out := map[string][2]string{}
	f, err := os.Open(s.Mountinfo)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fl := strings.Fields(sc.Text())
		if len(fl) < 6 {
			continue
		}
		ro := "rw"
		if strings.HasPrefix(fl[5], "ro") || strings.Contains(","+fl[5]+",", ",ro,") {
			ro = "ro"
		}
		if _, ok := out[fl[2]]; !ok {
			out[fl[2]] = [2]string{fl[4], ro}
		}
	}
	return out
}

// systemDisks are the disks the box itself runs from: whatever holds "/", "/data" or "/boot...". None of
// their partitions is ever listed, whatever it is called: mounting, ejecting or formatting one of them
// would take the running system down.
func (s *Sysfs) systemDisks(entries []os.DirEntry, mounts map[string][2]string) map[string]bool {
	out := map[string]bool{}
	for _, e := range entries {
		dir := filepath.Join(s.Sys, "class/block", e.Name())
		m, ok := mounts[readTrim(filepath.Join(dir, "dev"))]
		if !ok || (m[0] != "/" && m[0] != "/data" && !strings.HasPrefix(m[0], "/boot")) {
			continue
		}
		disk := e.Name()
		if readTrim(filepath.Join(dir, "partition")) != "" {
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				disk = filepath.Base(filepath.Dir(real))
			}
		}
		out[disk] = true
	}
	return out
}

// List implements Provider.
func (s *Sysfs) List() ([]Device, error) {
	entries, err := os.ReadDir(filepath.Join(s.Sys, "class/block"))
	if err != nil {
		return nil, err
	}
	mounts := s.mounts()
	system := s.systemDisks(entries, mounts)
	var out []Device
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "zram") || strings.HasPrefix(name, "dm-") || strings.HasPrefix(name, "mtdblock") {
			continue
		}
		dir := filepath.Join(s.Sys, "class/block", name)
		// a partition has a "partition" file; a whole disk without partitions carries a file system itself
		isPart := readTrim(filepath.Join(dir, "partition")) != ""
		disk := name
		if isPart {
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				disk = filepath.Base(filepath.Dir(real))
			}
		} else if hasPartitions(dir, name) {
			continue
		}
		if system[disk] {
			continue
		}
		devnum := readTrim(filepath.Join(dir, "dev"))
		props := ParseUdev(filepath.Join(s.Udev, "b"+devnum))
		fstype := props["ID_FS_TYPE"]
		if fstype == "" || fstype == "swap" || fstype == "squashfs" || fstype == "crypto_LUKS" || fstype == "LVM2_member" {
			continue
		}
		devPath := filepath.Join(s.Dev, name)
		if props["ID_FS_LABEL"] == "bbx-boot" || props["ID_FS_LABEL"] == "bbx-root" || props["ID_FS_LABEL"] == "bbx-data" || props["ID_FS_LABEL"] == "bootfs" {
			continue
		}
		size, _ := strconv.ParseInt(readTrim(filepath.Join(dir, "size")), 10, 64)
		if size == 0 && readTrim(filepath.Join(dir, "size")) == "0" {
			continue // a reader without a card
		}
		removable := readTrim(filepath.Join(s.Sys, "class/block", disk, "removable")) == "1"
		d := Device{
			Dev: devPath, Label: props["ID_FS_LABEL"], FSType: fstype, UUID: props["ID_FS_UUID"],
			Model: strings.ReplaceAll(props["ID_MODEL"], "_", " "), Size: size * 512, Removable: removable,
			Seq: readTrim(filepath.Join(s.Sys, "class/block", disk, "diskseq")),
		}
		d.ID = d.UUID
		if d.ID == "" {
			d.ID = name
		}
		d.Kind = classify(disk, props, removable)
		if s.PreferBackup != nil && s.PreferBackup(disk) {
			d.Kind = KindBackup
		}
		if m, ok := mounts[devnum]; ok {
			d.Mount, d.ReadOnly = m[0], m[1] == "ro"
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dev < out[j].Dev })
	return out, nil
}

func hasPartitions(dir, name string) bool {
	m, _ := filepath.Glob(filepath.Join(dir, name+"*", "partition"))
	if len(m) > 0 {
		return true
	}
	m, _ = filepath.Glob(filepath.Join(dir, name+"p*", "partition"))
	return len(m) > 0
}

// classify decides what a disk is for. An NVMe drive is the backup drive; card readers are
// recognised by udev's flash-card flags, removable media, MMC cards, or a "card reader" model name.
func classify(disk string, props map[string]string, removable bool) Kind {
	model := strings.ToLower(props["ID_MODEL"] + " " + props["ID_MODEL_FROM_DATABASE"])
	switch {
	case strings.HasPrefix(disk, "nvme"):
		return KindBackup
	case strings.HasPrefix(disk, "mmcblk"):
		return KindCard // the box's own SD card never gets here, see systemDisks
	case props["ID_DRIVE_FLASH_SD"] == "1", props["ID_DRIVE_FLASH_CF"] == "1", props["ID_DRIVE_FLASH_MS"] == "1", props["ID_DRIVE_FLASH_SM"] == "1":
		return KindCard
	case strings.Contains(model, "card reader"), strings.Contains(model, "card_reader"), strings.Contains(model, "sd/mmc"), strings.Contains(model, "multi-card"):
		return KindCard
	case removable:
		return KindCard
	case props["ID_BUS"] == "usb" || props["ID_BUS"] == "ata":
		return KindDrive
	}
	return KindOther
}
