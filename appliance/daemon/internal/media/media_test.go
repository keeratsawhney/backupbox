package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture builds a fake /sys, udev db and mountinfo for: nvme0n1p1 (backup), sda1 (card reader),
// sdb1 (USB SSD), mmcblk0 (the system, excluded with all its partitions), a disk with partitions (its whole-disk node must not count)
func fixture(t *testing.T) *Sysfs {
	root := t.TempDir()
	sys := filepath.Join(root, "sys")
	udev := filepath.Join(root, "udev")
	blk := func(disk, part, devnum, removable string, size int, props string) {
		d := filepath.Join(sys, "devices", "pci", disk)
		os.MkdirAll(d, 0o755)
		write(t, filepath.Join(d, "removable"), removable+"\n")
		os.MkdirAll(filepath.Join(sys, "class/block"), 0o755)
		os.Symlink(d, filepath.Join(sys, "class/block", disk))
		if part != "" {
			pd := filepath.Join(d, part)
			os.MkdirAll(pd, 0o755)
			write(t, filepath.Join(pd, "partition"), "1\n")
			write(t, filepath.Join(pd, "dev"), devnum+"\n")
			write(t, filepath.Join(pd, "size"), fmt.Sprint(size)+"\n")
			os.Symlink(pd, filepath.Join(sys, "class/block", part))
			write(t, filepath.Join(udev, "b"+devnum), props)
		}
	}
	blk("nvme0n1", "nvme0n1p1", "259:1", "0", 1000, "E:ID_FS_TYPE=exfat\nE:ID_FS_UUID=NVME-UUID\nE:ID_FS_LABEL=BACKUP\n")
	blk("sda", "sda1", "8:1", "1", 500, "E:ID_FS_TYPE=exfat\nE:ID_FS_UUID=CARD-UUID\nE:ID_MODEL=Multi_Card_Reader\nE:ID_BUS=usb\nE:ID_DRIVE_FLASH_SD=1\n")
	blk("sdb", "sdb1", "8:17", "0", 800, "E:ID_FS_TYPE=ntfs\nE:ID_FS_UUID=SSD-UUID\nE:ID_MODEL=Portable_SSD\nE:ID_BUS=usb\n")
	blk("mmcblk0", "mmcblk0p2", "179:2", "0", 100, "E:ID_FS_TYPE=vfat\nE:ID_FS_LABEL=BOOT-A\nE:ID_FS_UUID=SYS-2\n")
	// the slots as the real image has them: only p5 is mounted at "/", its neighbours belong to the system too
	blk("mmcblk0", "mmcblk0p5", "179:5", "0", 100, "E:ID_FS_TYPE=ext4\nE:ID_FS_LABEL=rootfs\nE:ID_FS_UUID=SYS-5\n")
	blk("mmcblk0", "mmcblk0p6", "179:6", "0", 100, "E:ID_FS_TYPE=ext4\nE:ID_FS_LABEL=rootfs\nE:ID_FS_UUID=SYS-6\n")
	blk("mmcblk0", "mmcblk0p7", "179:7", "0", 100, "E:ID_FS_TYPE=ext4\nE:ID_FS_LABEL=data\nE:ID_FS_UUID=SYS-7\n")
	blk("sdc", "sdc1", "8:33", "0", 5, "E:ID_FS_TYPE=swap\n")
	write(t, filepath.Join(root, "mountinfo"), "20 1 179:5 / / ro,noatime shared:1 - ext4 /dev/root ro\n36 1 8:1 / /run/media/CARD-UUID ro,nosuid shared:1 - exfat /dev/sda1 ro\n")
	return &Sysfs{Sys: sys, Udev: udev, Mountinfo: filepath.Join(root, "mountinfo"), Dev: "/dev"}
}

func TestSysfsDiscovery(t *testing.T) {
	devs, err := fixture(t).List()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Device{}
	for _, d := range devs {
		byID[d.ID] = d
	}
	if len(devs) != 3 {
		t.Fatalf("expected nvme, card, ssd; got %+v", devs)
	}
	if byID["NVME-UUID"].Kind != KindBackup || byID["CARD-UUID"].Kind != KindCard || byID["SSD-UUID"].Kind != KindDrive {
		t.Fatalf("kinds: %+v", byID)
	}
	c := byID["CARD-UUID"]
	if c.Mount != "/run/media/CARD-UUID" || !c.ReadOnly || !c.Removable || c.Model != "Multi Card Reader" || c.Size != 500*512 {
		t.Fatalf("%+v", c)
	}
}

type fakeMounter struct {
	mounted map[string]bool
	ro      map[string]bool
	busy    map[string]int // how many times Unmount fails
}

func (f *fakeMounter) Mount(dev, fs, target string, ro bool) error {
	f.mounted[target] = true
	f.ro[target] = ro
	return nil
}
func (f *fakeMounter) Remount(t string, ro bool) error { f.ro[t] = ro; return nil }
func (f *fakeMounter) Unmount(t string) error {
	if f.busy[t] > 0 {
		f.busy[t]--
		return errors.New("busy")
	}
	delete(f.mounted, t)
	return nil
}
func (f *fakeMounter) Detach(t string) error { delete(f.mounted, t); return nil }

type listProv struct{ devs []Device }

func (l *listProv) List() ([]Device, error) { return l.devs, nil }

func TestManagerMountsCardsReadOnlyAndReportsEvents(t *testing.T) {
	fm := &fakeMounter{map[string]bool{}, map[string]bool{}, map[string]int{}}
	lp := &listProv{[]Device{{ID: "NV", Dev: "/dev/nvme0n1p1", UUID: "NV", FSType: "exfat", Kind: KindBackup}}}
	m := NewManager(lp, fm, "/run/media")
	var ev []Event
	m.Subscribe(func(e Event) { ev = append(ev, e) })
	m.Poll()
	if d, ok := m.BackupDrive(); !ok || d.Mount != "/run/media/NV" || fm.ro["/run/media/NV"] {
		t.Fatalf("backup drive %+v %v", d, fm.ro)
	}
	lp.devs = append(lp.devs, Device{ID: "C1", Dev: "/dev/sda1", UUID: "C1", FSType: "exfat", Kind: KindCard})
	m.Poll()
	if !fm.ro["/run/media/C1"] {
		t.Fatal("cards must be mounted read-only")
	}
	if len(m.Cards()) != 1 {
		t.Fatal("card not listed")
	}
	if ev[len(ev)-1].Type != "added" || ev[len(ev)-1].Device.ID != "C1" {
		t.Fatalf("%+v", ev)
	}
	// pull the card
	lp.devs = lp.devs[:1]
	m.Poll()
	if len(m.Cards()) != 0 || ev[len(ev)-1].Type != "removed" || fm.mounted["/run/media/C1"] {
		t.Fatalf("card removal not handled: %+v", ev)
	}
}

func TestEjectedCardIsNotMountedAgainUntilUnplugged(t *testing.T) {
	fm := &fakeMounter{map[string]bool{}, map[string]bool{}, map[string]int{}}
	lp := &listProv{[]Device{{ID: "C1", Dev: "/dev/sda1", UUID: "C1", FSType: "exfat", Kind: KindCard}}}
	m := NewManager(lp, fm, "/run/media")
	m.Poll()
	if err := m.Eject("C1"); err != nil {
		t.Fatal(err)
	}
	m.Poll()
	if fm.mounted["/run/media/C1"] {
		t.Fatal("remounted after eject")
	}
}

// Cards are pulled without "Eject", swapped and put back, faster than the box looks.
func TestCardsPulledAndSwapped(t *testing.T) {
	fm := &fakeMounter{map[string]bool{}, map[string]bool{}, map[string]int{}}
	a := Device{ID: "C1", Dev: "/dev/sda1", UUID: "C1", Label: "EOS_DIGITAL", FSType: "exfat", Kind: KindCard, Seq: "5"}
	b := a
	b.ID, b.UUID, b.Seq = "C2", "C2", "6"
	lp := &listProv{[]Device{a}}
	m := NewManager(lp, fm, "/run/media")
	var ev []string
	m.Subscribe(func(e Event) { ev = append(ev, e.Type+" "+e.Device.ID) })
	step := func(want string, devs ...Device) {
		t.Helper()
		ev, lp.devs = nil, devs
		m.Poll()
		if got := strings.Join(ev, ", "); got != want {
			t.Fatalf("%q instead of %q", got, want)
		}
		if len(fm.mounted) != len(devs) || len(m.Cards()) != len(devs) {
			t.Fatalf("%d mounts and %d cards for %d devices", len(fm.mounted), len(m.Cards()), len(devs))
		}
		for _, c := range m.Cards() {
			if !fm.mounted[c.Mount] {
				t.Fatalf("%s is not mounted at %s", c.ID, c.Mount)
			}
		}
	}
	step("added C1", a)
	step("removed C1, added C2", b) // another card with the same name in the same reader
	step("", b)
	b.Seq = "7"
	step("removed C2, added C2", b) // the same card, out and in again
	b.Dev = "/dev/sdb1"
	step("removed C2, added C2", b) // in another reader
	if err := m.Eject("C2"); err != nil {
		t.Fatal(err)
	}
	lp.devs = nil
	m.Poll()
	step("added C2", b) // ejected, pulled, put back
	step("removed C2")
}

func TestFolderProvider(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "backup"), 0o755)
	os.MkdirAll(filepath.Join(root, "cards/CARD_A"), 0o755)
	write(t, filepath.Join(root, "cards/CARD_A/.bbx-uuid"), "AAAA-1111\n")
	devs, _ := Folder{root}.List()
	if len(devs) != 2 || devs[0].Kind != KindBackup || devs[1].UUID != "AAAA-1111" || devs[1].Kind != KindCard {
		t.Fatalf("%+v", devs)
	}
}

func maintSetup(fs string) (*Maintenance, *[]string, *fakeMounter) {
	prov := &listProv{[]Device{{ID: "U1", Dev: "/dev/sda1", FSType: fs, Label: "OLD", Kind: KindDrive}}}
	fm := &fakeMounter{map[string]bool{}, map[string]bool{}, map[string]int{}}
	m := NewManager(prov, fm, "/run/media")
	m.Poll()
	var calls []string
	mt := &Maintenance{M: m, Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if len(fm.mounted) != 0 {
			calls = append(calls, "MOUNTED-WHILE-RUNNING")
		}
		calls = append(calls, name+" "+strings.Join(args, " "))
		return []byte("clean"), nil
	}}
	return mt, &calls, fm
}

func TestMaintenanceUnmountsRunsToolAndMountsAgain(t *testing.T) {
	cases := map[string]string{"exfat": "exfatlabel /dev/sda1 Wedding 2026", "vfat": "fatlabel /dev/sda1 WEDDING 202", "ext4": "e2label /dev/sda1 Wedding 2026", "ntfs": "ntfslabel /dev/sda1 Wedding 2026"}
	for fs, want := range cases {
		mt, calls, fm := maintSetup(fs)
		if err := mt.Rename(context.Background(), "U1", "Wedding 2026"); err != nil {
			t.Fatal(err)
		}
		if len(*calls) != 1 || (*calls)[0] != want {
			t.Fatalf("%s: %v want %q", fs, *calls, want)
		}
		if len(fm.mounted) != 1 {
			t.Fatalf("%s: not mounted again", fs)
		}
	}
}

func TestCheckRepairAndFormatCommands(t *testing.T) {
	mt, calls, _ := maintSetup("exfat")
	r, err := mt.Check(context.Background(), "U1", false)
	if err != nil || !r.OK || r.Repaired {
		t.Fatal(r, err)
	}
	r, _ = mt.Check(context.Background(), "U1", true)
	if !r.Repaired {
		t.Fatal("repair not reported")
	}
	if err := mt.Format(context.Background(), "U1", "ext4", "Photos"); err != nil {
		t.Fatal(err)
	}
	want := []string{"fsck.exfat -n /dev/sda1", "fsck.exfat -p /dev/sda1", "mkfs.ext4 -F -q -L Photos /dev/sda1"}
	if strings.Join(*calls, "|") != strings.Join(want, "|") {
		t.Fatalf("%v", *calls)
	}
}

func TestMaintenanceRefusesSystemDiskUnknownAndBadInput(t *testing.T) {
	mt, calls, _ := maintSetup("exfat")
	if err := mt.Format(context.Background(), "nope", "exfat", "x"); err == nil {
		t.Fatal("unknown drive")
	}
	if err := mt.Format(context.Background(), "U1", "zfs", "x"); err == nil {
		t.Fatal("unknown file system")
	}
	if err := mt.Rename(context.Background(), "U1", "///"); err == nil {
		t.Fatal("label without usable characters")
	}
	mt.M.devs["SYS"] = Device{ID: "SYS", Dev: "/dev/mmcblk0p7", FSType: "ext4"}
	if err := mt.Format(context.Background(), "SYS", "exfat", "x"); err != ErrProtected {
		t.Fatal("the system disk must be protected:", err)
	}
	if len(*calls) != 0 {
		t.Fatalf("no tool may run: %v", *calls)
	}
	if CleanLabel("vfat", "My Card: 1.5") != "MY CARD 15" || len(CleanLabel("exfat", "0123456789abcdefghij")) != 15 {
		t.Fatal("label cleaning")
	}
}

func TestCloseEjectsEveryDriveForGood(t *testing.T) {
	fm := &fakeMounter{map[string]bool{}, map[string]bool{}, map[string]int{"/run/media/NV": 2, "/run/media/SSD": 1000}}
	m := NewManager(&listProv{[]Device{{ID: "NV", Dev: "/dev/a", UUID: "NV", FSType: "exfat", Kind: KindBackup}, {ID: "C", Dev: "/dev/b", UUID: "C", FSType: "exfat", Kind: KindCard},
		{ID: "SSD", Dev: "/dev/c", UUID: "SSD", FSType: "ext4", Kind: KindDrive}}}, fm, "/run/media")
	m.Poll()
	n, stuck := m.Close(500 * time.Millisecond)
	if n != 2 || len(stuck) != 1 || stuck[0] != "SSD" || !fm.ro["/run/media/SSD"] || len(fm.mounted) != 1 {
		t.Fatal(n, stuck, fm)
	}
	m.Poll()
	if len(fm.mounted) != 1 {
		t.Fatal("mounted again while powering off")
	}
}
