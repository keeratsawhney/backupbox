package app

import (
	"testing"

	"bbxd/internal/identity"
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
