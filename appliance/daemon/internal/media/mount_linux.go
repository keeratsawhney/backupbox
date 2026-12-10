//go:build linux

package media

import (
	"fmt"
	"os"
	"syscall"
)

// SysMounter mounts with mount(2).
type SysMounter struct{}

var fsMap = map[string]string{"exfat": "exfat", "vfat": "vfat", "ntfs": "ntfs3", "ext4": "ext4", "ext3": "ext3", "ext2": "ext2", "hfsplus": "hfsplus", "msdos": "vfat"}

func (SysMounter) Mount(dev, fstype, target string, ro bool) error {
	t, ok := fsMap[fstype]
	if !ok {
		return fmt.Errorf("file system %q is not supported", fstype)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	flags := uintptr(syscall.MS_NOSUID | syscall.MS_NODEV | syscall.MS_NOEXEC | syscall.MS_NOATIME)
	if ro {
		flags |= syscall.MS_RDONLY
	}
	data := ""
	switch t {
	case "vfat":
		data = "utf8,flush,shortname=mixed"
	case "exfat", "ntfs3":
		data = ""
	}
	if err := syscall.Mount(dev, target, t, flags, data); err != nil {
		os.Remove(target)
		return err
	}
	return nil
}

func (SysMounter) Remount(target string, ro bool) error {
	flags := uintptr(syscall.MS_REMOUNT | syscall.MS_NOSUID | syscall.MS_NODEV | syscall.MS_NOEXEC | syscall.MS_NOATIME)
	if ro {
		flags |= syscall.MS_RDONLY
	}
	return syscall.Mount("", target, "", flags, "")
}

func (SysMounter) Unmount(target string) error {
	syscall.Sync()
	err := syscall.Unmount(target, 0)
	if err == nil {
		os.Remove(target)
	}
	return err
}
