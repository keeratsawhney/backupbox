package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bbxd/internal/backup"
	"bbxd/internal/files"
	"bbxd/internal/identity"
	"bbxd/internal/settings"
)

func TestNewLoginsReachTheFileTransfer(t *testing.T) {
	e := newEnv(t)
	f := &fakeXfer{}
	e.a.Xfer = f
	e.a.xferTick(true)
	if err := e.a.SetLogins(identity.Logins{SMBUser: "studio", SMBPassword: "new password 7"}); err != nil {
		t.Fatal(err)
	}
	e.a.xferTick(true)
	e.a.xferTick(true)
	if f.ups != 2 || f.downs != 1 || f.user != "studio" || f.pw != "new password 7" {
		t.Fatalf("%+v", f)
	}
	e.a.Settings.Update(func(s *settings.Settings) { s.FTPEnabled, s.FTPPort = true, 42122 })
	defer e.a.FTP.stop()
	if !e.a.ftpAuth("studio", "new password 7") || e.a.ftpAuth("bbx", "new password 7") {
		t.Fatal("FTP keeps the old login")
	}
	if e.a.SetLogins(identity.Logins{Password: "x"}) == nil || e.a.Logins().SMBUser != "studio" {
		t.Fatal("a bad value must change nothing")
	}
	if e.a.Device().ID == "" {
		t.Fatal("no device ID")
	}
}

func TestPowerOffStopsWorkBeforeTheDrivesAreClosed(t *testing.T) {
	e := newEnv(t)
	f := &fakeXfer{}
	e.a.Xfer = f
	e.a.xferTick(true)
	stop := make(chan struct{})
	e.a.Tasks.Start("copy", "copy", true, func(*Task, func(int64, int64)) (any, error) { <-stop; return nil, nil })
	if e.a.PowerAction("off") != ErrBusy || e.a.PowerAction("reboot") != ErrBusy {
		t.Fatal("powered off in the middle of a task")
	}
	close(stop)
	done := make(chan struct{})
	e.a.leave(func() { close(done) })
	<-done
	if f.downs != 1 {
		t.Fatal("the file transfer was not stopped")
	}
	if e.a.xferTick(true); f.ups != 1 {
		t.Fatal("the file transfer came back")
	}
}

func TestCopyReportsOneProgressAndCanBeStopped(t *testing.T) {
	e := newEnv(t)
	root := filepath.Join(e.root, "backup")
	for _, n := range []string{"X/a.jpg", "X/b.jpg", "X/c.jpg"} {
		_ = os.MkdirAll(filepath.Join(root, "X"), 0o755)
		_ = os.WriteFile(filepath.Join(root, n), make([]byte, 3<<20), 0o644)
	}
	drv, _ := e.a.Media.BackupDrive()
	wait := func(id string) Task {
		for i := 0; i < 400; i++ {
			if x, _ := e.a.Tasks.Get(id); x.State != TaskRunning {
				return x
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("the copy hangs")
		return Task{}
	}
	tk, err := e.a.DoFileOp(FileOp{Op: "copy", Medium: drv.ID, Paths: []string{"X/a.jpg", "X/b.jpg", "X/c.jpg"}, Dest: drv.ID, DestP: "Y"})
	if err != nil {
		t.Fatal(err)
	}
	if x := wait(tk.ID); x.State != TaskDone || x.Progress == nil || x.Progress.TotalFiles != 3 || x.Progress.DoneFiles != 3 || x.Total != 9<<20 || !x.CanStop {
		t.Fatalf("%+v %+v", x, x.Progress)
	}
	if p := e.a.NewPaths(drv.ID); len(p) != 3 || p[0] != "Y/a.jpg" {
		t.Fatalf("new badge: %v", p)
	}
	l, _ := files.List(root, "", files.ListOpts{NewPaths: e.a.NewPaths(drv.ID)})
	for _, x := range l.Entries {
		if x.New != (x.Name == "Y") {
			t.Fatalf("badge on %q: %v", x.Name, x.New)
		}
	}
	e.a.setLastBackup(&LastBackup{Folder: "Z/1", Time: e.a.Now().Unix() + 5})
	if p := e.a.NewPaths(drv.ID); len(p) != 1 || p[0] != "Z/1" {
		t.Fatalf("a newer backup takes the badge: %v", p)
	}
	started := make(chan struct{})
	x := e.a.Tasks.StartCopy("copy", "x", func(ctx context.Context, _ func(backup.Progress)) (any, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	<-started
	if !e.a.Tasks.Stop(x.ID) || wait(x.ID).Error != "stopped" || e.a.Tasks.Stop(x.ID) {
		t.Fatal("not stopped")
	}
}
