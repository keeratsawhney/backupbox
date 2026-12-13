//go:build linux

package devices

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseUevent(t *testing.T) {
	msg := []byte("add@/devices/platform/xhci/usb1/1-1/host0/target0:0:0/0:0:0:0/block/sda/sda1\x00ACTION=add\x00DEVPATH=/devices/x\x00SUBSYSTEM=block\x00DEVNAME=sda1\x00DEVTYPE=partition\x00SEQNUM=1234\x00")
	u, ok := ParseUevent(msg)
	if !ok || u.Action != "add" || u.Subsystem != "block" || u.DevName != "sda1" || u.DevType != "partition" {
		t.Fatalf("%+v ok=%v", u, ok)
	}
	if _, ok := ParseUevent([]byte("libudev\x00\xfe\xed\xca\xfe")); ok {
		t.Fatal("udev-format message must be ignored")
	}
	u, _ = ParseUevent([]byte("remove@/x\x00ACTION=remove\x00SUBSYSTEM=block\x00DEVNAME=/dev/sdb\x00"))
	if u.DevName != "sdb" {
		t.Fatalf("DEVNAME path must be reduced to base: %q", u.DevName)
	}
}

func TestParseUdevData(t *testing.T) {
	d := "S:disk/by-uuid/1234-ABCD\nI:123\nE:ID_FS_TYPE=exfat\nE:ID_FS_UUID=1234-ABCD\nE:ID_FS_LABEL=EOS_DIGITAL\nE:ID_MODEL=SD_Reader\nG:systemd\n"
	m := ParseUdevData(d)
	if m["ID_FS_TYPE"] != "exfat" || m["ID_FS_UUID"] != "1234-ABCD" || m["ID_FS_LABEL"] != "EOS_DIGITAL" {
		t.Fatalf("%v", m)
	}
}

func TestBusFromSysPath(t *testing.T) {
	cases := map[string]string{
		"/sys/devices/platform/axi/1000120000.pcie/pci0001:01/0001:01:00.0/nvme/nvme0/nvme0n1/nvme0n1p1": "nvme",
		"/sys/devices/platform/axi/1000120000.pcie/usb1/1-1/1-1:1.0/host0/target0:0:0/0:0:0:0/block/sda": "usb",
		"/sys/devices/platform/axi/1000fff000.mmc/mmc_host/mmc1/mmc1:aaaa/block/mmcblk1/mmcblk1p1":       "mmc",
	}
	for p, want := range cases {
		if got := BusFromSysPath(p); got != want {
			t.Errorf("%s: %s want %s", p, got, want)
		}
	}
}

// Build a fake sysfs + udev db tree and probe through it.
func TestProbeFakeSysfs(t *testing.T) {
	root := t.TempDir()
	sys := filepath.Join(root, "sys")
	udev := filepath.Join(root, "udev")
	os.MkdirAll(udev, 0o755)
	disk := filepath.Join(sys, "devices", "platform", "usb1", "block", "sda")
	part := filepath.Join(disk, "sda1")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(disk, "removable"), []byte("1\n"), 0o644)
	os.WriteFile(filepath.Join(part, "size"), []byte("62500000\n"), 0o644)
	os.WriteFile(filepath.Join(part, "partition"), []byte("1\n"), 0o644)
	os.WriteFile(filepath.Join(part, "dev"), []byte("8:1\n"), 0o644)
	os.MkdirAll(filepath.Join(sys, "class", "block"), 0o755)
	os.Symlink(part, filepath.Join(sys, "class", "block", "sda1"))
	os.Symlink(disk, filepath.Join(sys, "class", "block", "sda"))
	os.WriteFile(filepath.Join(udev, "b8:1"), []byte("E:ID_FS_TYPE=vfat\nE:ID_FS_UUID=ABCD-1234\nE:ID_FS_LABEL=NIKON\n"), 0o644)

	l := NewLinux(filepath.Join(root, "media"))
	l.Sys, l.UdevData = sys, udev
	i, err := l.Probe("sda1")
	if err != nil {
		t.Fatal(err)
	}
	if i.Disk != "sda" || i.Bus != "usb" || !i.Removable || i.FSType != "vfat" || i.FSUUID != "ABCD-1234" || i.Label != "NIKON" || i.Size != 62500000*512 {
		t.Fatalf("%+v", i)
	}
	if l.hasPartitions("sda") != true {
		t.Fatal("sda has partitions")
	}
	// empty card reader: size 0 => not a device
	os.WriteFile(filepath.Join(part, "size"), []byte("0\n"), 0o644)
	if _, err := l.Probe("sda1"); err == nil {
		t.Fatal("zero size must be 'no media'")
	}
}

func TestFindOSDisk(t *testing.T) {
	root := t.TempDir()
	sys := filepath.Join(root, "sys")
	disk := filepath.Join(sys, "devices", "pci", "mmc_host", "mmc0", "block", "mmcblk0")
	part := filepath.Join(disk, "mmcblk0p4")
	os.MkdirAll(part, 0o755)
	os.WriteFile(filepath.Join(part, "partition"), []byte("4\n"), 0o644)
	os.MkdirAll(filepath.Join(sys, "dev", "block"), 0o755)
	os.Symlink(part, filepath.Join(sys, "dev", "block", "179:4"))
	mi := filepath.Join(root, "mountinfo")
	os.WriteFile(mi, []byte("22 1 179:4 / / ro,relatime - ext4 /dev/root ro\n30 22 0:6 / /dev rw - devtmpfs devtmpfs rw\n"), 0o644)
	if got := FindOSDisk(mi, sys); got != "mmcblk0" {
		t.Fatalf("got %q", got)
	}
}
