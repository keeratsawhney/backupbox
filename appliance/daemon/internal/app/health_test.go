package app

import (
	"context"
	"testing"
	"time"
)

func TestWholeDisk(t *testing.T) {
	for in, want := range map[string]string{"/dev/nvme0n1p1": "/dev/nvme0n1", "/dev/nvme0n1": "/dev/nvme0n1", "/dev/sda1": "/dev/sda", "/dev/sdb": "/dev/sdb", "/dev/mmcblk0p1": "", "/x/sda1; rm": ""} {
		if got := wholeDisk(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

func TestDriveHealthIsForgottenWithTheDrive(t *testing.T) {
	e := newEnv(t)
	next := map[string]time.Time{"gone": {}}
	e.a.readHealth(context.Background(), next, func(context.Context, string) []byte { return nil })
	if _, ok := next["gone"]; ok {
		t.Fatal("a drive that was unplugged is still watched")
	}
}
