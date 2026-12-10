package devices

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Fake is a development backend. Under Root:
//
//	sources/<name>/   each directory is an inserted card ("mounted" in place)
//	sources/<name>.uuid  optional file holding the filesystem UUID
//	target/           the backup drive
//
// Create or delete directories while the daemon runs to simulate hotplug.
type Fake struct {
	Root string
	Poll time.Duration
}

func (f *Fake) Run(ctx context.Context, add func(Info), remove func(string)) error {
	if f.Poll <= 0 {
		f.Poll = 500 * time.Millisecond
	}
	os.MkdirAll(filepath.Join(f.Root, "sources"), 0o755)
	os.MkdirAll(filepath.Join(f.Root, "target"), 0o755)
	known := map[string]bool{}
	tick := time.NewTicker(f.Poll)
	defer tick.Stop()
	for {
		now := map[string]Info{}
		now["fake-target"] = Info{Name: "fake-target", Disk: "fake-nvme", Label: "BBX-BACKUP", FSUUID: "fake-target-uuid", FSType: "ext4", Bus: "nvme", Size: 512 << 30}
		ents, _ := os.ReadDir(filepath.Join(f.Root, "sources"))
		for _, e := range ents {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			uuid := e.Name()
			if b, err := os.ReadFile(filepath.Join(f.Root, "sources", e.Name()+".uuid")); err == nil {
				uuid = strings.TrimSpace(string(b))
			}
			now["fake-"+e.Name()] = Info{Name: "fake-" + e.Name(), Disk: "fake-" + e.Name(), Label: e.Name(), FSUUID: uuid,
				FSType: "exfat", Bus: "usb", Removable: true, Size: 64 << 30, Model: "Fake card reader"}
		}
		for n, i := range now {
			if !known[n] {
				known[n] = true
				add(i)
			}
		}
		for n := range known {
			if _, ok := now[n]; !ok {
				delete(known, n)
				remove(n)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

func (f *Fake) Mount(i Info, ro bool) (string, error) {
	if i.Name == "fake-target" {
		return filepath.Join(f.Root, "target"), nil
	}
	p := filepath.Join(f.Root, "sources", strings.TrimPrefix(i.Name, "fake-"))
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("fake source vanished: %w", err)
	}
	return p, nil
}

func (f *Fake) Remount(string, bool) error { return nil }
func (f *Fake) Unmount(string) error       { return nil }
