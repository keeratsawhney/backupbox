package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bbxd/internal/cloud"
	"bbxd/internal/cloud/cloudtest"
	"bbxd/internal/settings"
)

func cloudEnv(t *testing.T) (*env, *cloudtest.Fake, func(string, func() bool)) {
	e, f := newEnv(t), cloudtest.New()
	cloud.TestURL = f.URL
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan bool)
	e.a.Cloud.online = func() bool { return true }
	go func() { e.a.Cloud.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; f.Close(); cloud.TestURL = "" })
	return e, f, func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 1000; i++ {
			if ok() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%s: %+v", what, e.a.Cloud.Doc())
	}
}

func signIn(t *testing.T, a *App, f *cloudtest.Fake, n string, wait func(string, func() bool)) {
	t.Helper()
	f.Set(func(f *cloudtest.Fake) { f.Approved = true })
	if err := a.Cloud.Begin(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	if n == "dropbox" {
		if a.Cloud.Finish(context.Background(), n, "nonsense") == nil {
			t.Fatal("a wrong code is taken")
		}
		if err := a.Cloud.Finish(context.Background(), n, "good"); err != nil {
			t.Fatal(err)
		}
	}
	wait("sign in to "+n, func() bool {
		for _, s := range a.Cloud.Doc().Services {
			if s.Name == n {
				return s.In && s.On && s.SignIn == nil
			}
		}
		return false
	})
}

func TestABackupGoesToTheCloud(t *testing.T) {
	e, f, wait := cloudEnv(t)
	a := e.a
	for _, n := range cloud.Names {
		signIn(t, a, f, n, wait)
	}
	e.shoot(t, "A.JPG", 1000, t0)
	e.shoot(t, "A.NEF", 9000, t0)
	run := func() {
		t.Helper()
		if _, err := a.StartBackup(StartRequest{CardID: a.Media.Cards()[0].ID, Client: "Meyer", Event: "Wedding", Crew: "Me", Card: "Card 1"}); err != nil {
			t.Fatal(err)
		}
		if j := e.wait(t); j.State != "done" {
			t.Fatal(j)
		}
	}
	idle := func() bool {
		d := a.Cloud.Doc()
		return len(d.Queue) == 3 && d.Queue[0].State == "done" && d.Queue[1].State == "done" && d.Queue[2].State == "done"
	}
	count := func(end string) (n int) {
		for k := range f.Snapshot() {
			if strings.HasSuffix(k, end) && strings.Contains(k, "Meyer") {
				n++
			}
		}
		return
	}
	run()
	wait("sent", idle)
	if count("A.JPG") != 3 || count("A.NEF") != 0 {
		t.Fatal(f.Snapshot())
	}
	// the same card again with one more photo: only that one is sent
	pieces := f.Pieces
	e.shoot(t, "B.JPG", 1000, t0)
	run()
	wait("sent again", func() bool { return count("B.JPG") == 3 && idle() })
	if f.Pieces != pieces+3 {
		t.Fatalf("%d pieces instead of 3", f.Pieces-pieces)
	}
	// all files
	a.Cloud.Set("", nil, "all")
	off := false
	a.Cloud.Set("gdrive", &off, "")
	run()
	wait("raw files", func() bool { return count("A.NEF") == 2 })
	b, _ := os.ReadFile(a.Cloud.file())
	st, _ := os.Stat(a.Cloud.file())
	if st.Mode().Perm() != 0o600 || !strings.Contains(string(b), "refresh") {
		t.Fatal(st.Mode())
	}
}

func TestUploadsGoOnAfterTrouble(t *testing.T) {
	e, f, wait := cloudEnv(t)
	a := e.a
	signIn(t, a, f, "dropbox", wait)
	dir := filepath.Join(e.root, "backup/Trip")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "1.jpg"), make([]byte, 100), 0o644)
	id := ""
	for _, d := range a.Media.Devices() {
		if d.Label != "" && strings.HasSuffix(d.Mount, "backup") {
			id = d.ID
		}
	}
	state := func(s string) func() bool {
		return func() bool { d := a.Cloud.Doc(); return len(d.Queue) == 1 && d.Queue[0].State == s }
	}
	f.Set(func(f *cloudtest.Fake) { f.Full = true })
	if err := a.Cloud.Add("dropbox", id, "Trip"); err != nil {
		t.Fatal(err)
	}
	wait("full", state("failed"))
	// the access runs out, then there is room again
	f.Set(func(f *cloudtest.Fake) { f.Full, f.Out, f.Damage = false, true, true })
	a.Cloud.Retry(a.Cloud.Doc().Queue[0].ID)
	wait("after the trouble", state("done"))
	// switched off in the middle: a new start goes on with what waits
	os.WriteFile(filepath.Join(dir, "2.jpg"), make([]byte, 100), 0o644)
	a.Cloud.Hold(time.Hour)
	a.Cloud.Add("dropbox", id, "Trip")
	wait("held", func() bool { return a.Cloud.Doc().Now.Why == "pause" })
	c := newCloud(a)
	if q := c.Doc().Queue; len(q) != 1 || q[0].State != "waiting" || !c.Doc().Services[2].In {
		t.Fatal(c.Doc())
	}
	a.Cloud.Hold(0)
	a.Cloud.kick()
	wait("goes on", func() bool { return len(f.Snapshot()) == 2 && state("done")() })
	if a.Cloud.Add("gdrive", id, "Trip") == nil || a.Cloud.Add("dropbox", id, "/") == nil {
		t.Fatal("not signed in, or the whole drive")
	}
	a.Cloud.SignOut("dropbox")
	if d := a.Cloud.Doc(); len(d.Queue) != 0 || d.Services[2].In {
		t.Fatal(d)
	}
}

func TestPhotosFromACameraGoToTheCloud(t *testing.T) {
	e, f, wait := cloudEnv(t)
	a := e.a
	signIn(t, a, f, "onedrive", wait)
	if a.ftpAuth("camera", a.cameraPass()) || a.ftpAuth(a.Logins().SMBUser, a.Logins().SMBPassword) {
		t.Fatal("works although it is off")
	}
	a.Settings.Update(func(s *settings.Settings) { s.CameraFTP, s.FTPPort = true, 42121 })
	defer a.FTP.stop()
	if !a.ftpAuth("camera", a.cameraPass()) || a.ftpAuth("camera", "") || a.ftpAuth(a.Logins().SMBUser, a.Logins().SMBPassword) || !a.FTP.status().Running {
		t.Fatal("camera login")
	}
	if a.cameraInbox(a.Logins().SMBUser) != nil {
		t.Fatal("the computer's login must see the drives")
	}
	in := a.cameraInbox("camera")
	dir, err := in.Dir()
	if err != nil || !strings.HasPrefix(dir, filepath.Join(e.root, "backup/Camera/20")) {
		t.Fatal(dir, err)
	}
	for _, n := range []string{"a.jpg", "b.jpg"} {
		os.WriteFile(filepath.Join(dir, n), []byte(n), 0o644)
		in.Took(filepath.Join(dir, n))
	}
	wait("both", func() bool { return len(f.Snapshot()) == 2 && a.Cloud.Doc().Now.State == "idle" })
	if d := a.Camera(); d.Today != 2 || d.File != "b.jpg" || !d.Drive || len(d.Pass) != 10 || !a.cameraActive(a.Now()) {
		t.Fatal(d)
	}
}
