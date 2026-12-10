package devices

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	p := Policy{OSDisk: "mmcblk0", TargetLabel: "BBX-BACKUP"}
	cases := []struct {
		name string
		i    Info
		want Kind
	}{
		{"usb card reader exfat", Info{Name: "sda1", Disk: "sda", FSType: "exfat", Bus: "usb"}, KindSource},
		{"sd card in pi slot", Info{Name: "mmcblk1p1", Disk: "mmcblk1", FSType: "vfat", Bus: "mmc"}, KindSource},
		{"nvme is target", Info{Name: "nvme0n1p1", Disk: "nvme0n1", FSType: "ext4", Bus: "nvme"}, KindTarget},
		{"labelled usb ssd is target", Info{Name: "sdb1", Disk: "sdb", FSType: "ext4", Bus: "usb", Label: "BBX-BACKUP"}, KindTarget},
		{"OS disk never touched", Info{Name: "mmcblk0p3", Disk: "mmcblk0", FSType: "ext4", Bus: "mmc"}, KindIgnore},
		{"no filesystem", Info{Name: "sdc1", Disk: "sdc", FSType: "", Bus: "usb"}, KindIgnore},
		{"swap", Info{Name: "sdc2", Disk: "sdc", FSType: "swap", Bus: "usb"}, KindIgnore},
		{"loop", Info{Name: "loop0", Disk: "loop0", FSType: "ext4"}, KindIgnore},
		{"zram", Info{Name: "zram0", FSType: "ext4"}, KindIgnore},
	}
	for _, c := range cases {
		if got := p.Classify(c.i); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
	// when the OS runs from NVMe, that disk is never offered as a target
	p2 := Policy{OSDisk: "nvme0n1"}
	if p2.Classify(Info{Name: "nvme0n1p6", Disk: "nvme0n1", FSType: "ext4", Bus: "nvme"}) != KindIgnore {
		t.Error("OS nvme must be ignored")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timeout")
}

func TestManagerWithFakeHotplug(t *testing.T) {
	root := t.TempDir()
	be := &Fake{Root: root, Poll: 10 * time.Millisecond}
	changes := make(chan struct{}, 100)
	m := NewManager(be, Policy{TargetLabel: "BBX-BACKUP"}, func() { changes <- struct{}{} })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)

	waitFor(t, func() bool { _, tg := m.Snapshot(); return tg != nil })
	if src, _ := m.Snapshot(); len(src) != 0 {
		t.Fatal("no sources yet")
	}

	os.MkdirAll(filepath.Join(root, "sources", "EOS_DIGITAL"), 0o755)
	os.WriteFile(filepath.Join(root, "sources", "EOS_DIGITAL.uuid"), []byte("AAAA-1111\n"), 0o644)
	waitFor(t, func() bool { s, _ := m.Snapshot(); return len(s) == 1 })
	s, _ := m.Snapshot()
	if s[0].FSUUID != "AAAA-1111" || s[0].Mount == "" || !s[0].RO || s[0].Kind != KindSource {
		t.Fatalf("%+v", s[0])
	}
	if _, ok := m.Source(s[0].Name); !ok {
		t.Fatal("Source lookup")
	}

	os.RemoveAll(filepath.Join(root, "sources", "EOS_DIGITAL"))
	waitFor(t, func() bool { s, _ := m.Snapshot(); return len(s) == 0 })
}

func TestOnlyOneTarget(t *testing.T) {
	be := &stubBackend{}
	m := NewManager(be, Policy{}, nil)
	m.add(Info{Name: "nvme0n1p1", Disk: "nvme0n1", FSType: "ext4", Bus: "nvme"})
	m.add(Info{Name: "nvme1n1p1", Disk: "nvme1n1", FSType: "ext4", Bus: "nvme"})
	if be.mounts != 1 {
		t.Fatalf("second target must not be mounted, mounts=%d", be.mounts)
	}
	m.remove("nvme0n1p1")
	if be.unmounts != 1 {
		t.Fatal("remove must unmount")
	}
}

type stubBackend struct{ mounts, unmounts int }

func (s *stubBackend) Run(context.Context, func(Info), func(string)) error { return nil }
func (s *stubBackend) Mount(i Info, ro bool) (string, error) {
	s.mounts++
	return "/mnt/" + i.Name, nil
}
func (s *stubBackend) Remount(string, bool) error { return nil }
func (s *stubBackend) Unmount(string) error       { s.unmounts++; return nil }
