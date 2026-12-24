package app

import (
	"context"
	"os/exec"
	"regexp"
	"time"

	"bbxd/internal/media"
	"bbxd/internal/sysinfo"
)

var diskRe = regexp.MustCompile(`^(/dev/(?:nvme\d+n\d+|sd[a-z]+))p?\d*$`)

// wholeDisk: /dev/nvme0n1p1 -> /dev/nvme0n1, /dev/sda1 -> /dev/sda; "" for anything else.
func wholeDisk(dev string) string {
	if m := diskRe.FindStringSubmatch(dev); m != nil {
		return m[1]
	}
	return ""
}

func smartctl(ctx context.Context, disk string) []byte {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "smartctl", "-j", "-a", "-n", "standby", disk).Output() // its exit code is a set of flags
	return out
}

// watchHealth reads the health of the drives when they are connected and every ten minutes.
func (a *App) watchHealth(ctx context.Context, read func(context.Context, string) []byte) {
	next := map[string]time.Time{}
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		a.readHealth(ctx, next, read)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (a *App) readHealth(ctx context.Context, next map[string]time.Time, read func(context.Context, string) []byte) {
	here := map[string]bool{}
	for _, d := range a.Media.Devices() {
		disk := wholeDisk(d.Dev)
		if disk == "" || d.Kind == media.KindCard {
			continue
		}
		here[d.ID] = true
		if a.Now().Before(next[d.ID]) {
			continue
		}
		next[d.ID] = a.Now().Add(10 * time.Minute)
		h, err := sysinfo.ParseSmart(read(ctx, disk))
		if err != nil || h.Status == "unknown" {
			continue // many USB adapters do not pass it on; what was read before stays
		}
		a.mu.Lock()
		if a.health == nil {
			a.health = map[string]sysinfo.DriveHealth{}
		}
		if h.Status == "check" && a.health[d.ID].Status != "check" {
			a.Log.Printf("check the drive %s: %s", d.Label, h.Reason)
		}
		a.health[d.ID] = h
		a.mu.Unlock()
	}
	for id := range next {
		if !here[id] {
			delete(next, id)
			a.mu.Lock()
			delete(a.health, id)
			a.mu.Unlock()
		}
	}
}
