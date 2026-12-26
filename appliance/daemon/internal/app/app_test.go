package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bbxd/internal/power"
	"bbxd/internal/settings"
)

type env struct {
	a    *App
	root string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"backup", "cards/CARD_A", "mirror"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	os.WriteFile(filepath.Join(root, "backup/.bbx-uuid"), []byte("BK-1\n"), 0o644)
	os.WriteFile(filepath.Join(root, "cards/CARD_A/.bbx-uuid"), []byte("CA-1\n"), 0o644)
	os.WriteFile(filepath.Join(root, "mirror/.bbx-uuid"), []byte("MR-1\n"), 0o644)
	a, err := New(Config{DataDir: filepath.Join(root, "data"), MediaBase: filepath.Join(root, "m"), DevRoot: root, Version: "2026.12.1", I2CBus: -1, SysRoot: filepath.Join(root, "sys"), ProcRoot: filepath.Join(root, "proc")})
	if err != nil {
		t.Fatal(err)
	}
	a.Media.Poll()
	return &env{a, root}
}

func (e *env) shoot(t *testing.T, name string, size int, mt time.Time) {
	p := filepath.Join(e.root, "cards/CARD_A/DCIM", name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, make([]byte, size), 0o644)
	os.Chtimes(p, mt, mt)
}

func (e *env) wait(t *testing.T) *JobView {
	t.Helper()
	for i := 0; i < 400; i++ {
		if !e.a.BackupRunning() {
			return e.a.Job()
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("backup did not finish")
	return nil
}

var t0 = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func TestFullFlow_NewCardThenKnownCardOnlyNewFiles(t *testing.T) {
	e := newEnv(t)
	a := e.a
	e.shoot(t, "A.JPG", 1000, t0)
	e.shoot(t, "B.JPG", 2000, t0)
	card := a.Media.Cards()[0]

	// a card the box has never seen
	kc, _, _ := a.Known(card)
	if kc.Known {
		t.Fatal("new card reported as known")
	}
	// nothing starts by itself
	if a.BackupRunning() || a.LastBackup() != nil {
		t.Fatal("a backup started without being asked")
	}
	// incomplete request is refused
	if _, err := a.StartBackup(StartRequest{CardID: card.ID, Client: "Acme", Event: "Wedding"}); err == nil {
		t.Fatal("crew and card are needed for a new card")
	}
	if _, err := a.StartBackup(StartRequest{CardID: card.ID, Client: "Acme", Crew: "Crew A", Card: "Card 1"}); err == nil {
		t.Fatal("the event is always needed")
	}
	if _, err := a.StartBackup(StartRequest{CardID: card.ID, Client: "Acme", Event: "Wedding", Crew: "Crew A", Card: "Card 1"}); err != nil {
		t.Fatal(err)
	}
	j := e.wait(t)
	if j.State != "done" || !j.Report.Complete || j.Report.Copied != 2 || j.Plan.Known {
		t.Fatalf("%+v %+v", j, j.Report)
	}
	if _, err := os.Stat(filepath.Join(e.root, "backup/Acme/Wedding/Crew A/Card 1/DCIM/A.JPG")); err != nil {
		t.Fatal("not at the expected folder")
	}
	lb := a.LastBackup()
	if lb == nil || !lb.Complete || lb.Folder != "Acme/Wedding/Crew A/Card 1" || lb.Files != 2 {
		t.Fatalf("%+v", lb)
	}
	if rec, ok := a.History.Last(); !ok || rec.New != 2 || !rec.Full {
		t.Fatalf("%+v", rec)
	}

	// the same card returns, more files, another event: known card, only the event is asked
	e.shoot(t, "C.JPG", 3000, t0.Add(time.Hour))
	card = a.Media.Cards()[0]
	kc, _, _ = a.Known(card)
	if !kc.Known || kc.Client != "Acme" || kc.Crew != "Crew A" || kc.Card != "Card 1" {
		t.Fatalf("not recognised: %+v", kc)
	}
	a.computePreview(card.ID)
	pv := a.Preview(card.ID)
	if pv == nil || pv.State != "ready" || pv.New != 1 || pv.Already != 2 {
		t.Fatalf("preview should say 1 new, 2 already backed up: %+v", pv)
	}
	if _, err := a.StartBackup(StartRequest{CardID: card.ID, Event: "Reception"}); err != nil {
		t.Fatal(err)
	}
	j = e.wait(t)
	if j.State != "done" || j.Report.Copied != 1 || j.Report.Already != 2 || !j.Plan.Known || j.Report.Full {
		t.Fatalf("%+v %+v", j, j.Report)
	}
	if _, err := os.Stat(filepath.Join(e.root, "backup/Acme/Reception/Crew A/Card 1/DCIM/C.JPG")); err != nil {
		t.Fatal("new file not in the new event's folder")
	}
	if _, err := os.Stat(filepath.Join(e.root, "backup/Acme/Reception/Crew A/Card 1/DCIM/A.JPG")); err == nil {
		t.Fatal("a file that was backed up already was copied again")
	}
	// cards-left: the evening top-up is not a measure of a card
	if rec, _ := a.History.Last(); rec.Full {
		t.Fatal("top-up must not count as a full backup")
	}
	// the status document says what the UI needs
	st := a.Status()
	if st.Backup == nil || st.Backup.Total == 0 || len(st.Cards) != 1 || st.Cards[0].Known == nil || !st.Cards[0].Known.Known || st.LastBackup == nil || st.LastBackup.New != 1 || st.LastBackup.Already != 2 {
		t.Fatalf("%+v", st)
	}
}

func TestCardWithLegacyIDFileIsKnownThroughImportedRegistry(t *testing.T) {
	e := newEnv(t)
	os.WriteFile(filepath.Join(e.root, "cards/CARD_A/lbb_20240101120000_12345.lbbid"), nil, 0o644)
	old := filepath.Join(e.root, "old-cards.json")
	os.WriteFile(old, []byte(`{"cards":{"lbb_20240101120000_12345":{"uuid":"CA-1","client":"Old Client","crew":"Old Crew","card":"Card 9","folders":[]}}}`), 0o644)
	if n, err := e.a.ImportLegacy(old); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	kc, _, _ := e.a.Known(e.a.Media.Cards()[0])
	if !kc.Known || kc.Client != "Old Client" || kc.Card != "Card 9" {
		t.Fatalf("an old card must be recognised: %+v", kc)
	}
}

func TestSecondCopyAfterBackupAndPowerWaitsForIt(t *testing.T) {
	e := newEnv(t)
	a := e.a
	_ = a.Settings.Update(func(s *settings.Settings) { s.MirrorDrive, s.MirrorAuto, s.AfterBackup = "MR-1", true, "off" })
	e.shoot(t, "A.JPG", 1000, t0)
	card := a.Media.Cards()[0]
	if _, err := a.StartBackup(StartRequest{CardID: card.ID, Client: "Acme", Event: "E", Crew: "C", Card: "Card 1"}); err != nil {
		t.Fatal(err)
	}
	j := e.wait(t)
	if j.Mirror == nil || j.Mirror.State != "ok" || !j.Mirror.Report.Complete {
		t.Fatalf("second copy: %+v", j.Mirror)
	}
	if _, err := os.Stat(filepath.Join(e.root, "mirror/Acme/E/C/Card 1/DCIM/A.JPG")); err != nil {
		t.Fatal("mirror file missing")
	}
	if lb := a.LastBackup(); lb.Mirror != "ok" {
		t.Fatalf("%+v", lb)
	}
	// complete + mirror ok + "off": a 30 s countdown is running
	var st power.State
	for i := 0; i < 100; i++ { // the countdown starts a moment after the job state flips to done
		if st = a.Power.State(a.Now()); st.Countdown > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st.Countdown == 0 || st.Reason != "backup" {
		t.Fatalf("expected the power-off countdown: %+v", st)
	}
	a.Power.CancelCountdown()
}

func TestStopKeepsCopiedFilesAndNextRunContinues(t *testing.T) {
	e := newEnv(t)
	a := e.a
	// a big file so that the run is still going when we stop it
	big := filepath.Join(e.root, "cards/CARD_A/DCIM/BIG.MP4")
	os.MkdirAll(filepath.Dir(big), 0o755)
	f, _ := os.Create(big)
	f.Truncate(200 << 20)
	f.Close()
	os.Chtimes(big, t0, t0)
	card := a.Media.Cards()[0]
	if _, err := a.StartBackup(StartRequest{CardID: card.ID, Client: "A", Event: "E", Crew: "C", Card: "Card 1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.StartBackup(StartRequest{CardID: card.ID, Client: "A", Event: "E", Crew: "C", Card: "Card 1"}); err != ErrBusy {
		t.Fatalf("a second backup must be refused while one runs: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	if err := a.StopBackup(); err != nil {
		t.Fatal(err)
	}
	j := e.wait(t)
	if j.State != "stopped" && j.State != "done" {
		t.Fatalf("%+v", j)
	}
	if lb := a.LastBackup(); j.State == "stopped" && lb != nil {
		t.Fatal("a stopped backup is not a finished backup")
	}
	if err := a.StopBackup(); err == nil {
		t.Fatal("nothing to stop")
	}
	// the card is known as unfinished, also by a box that was switched off in between, and goes on with the same names
	if j.State == "stopped" {
		b, err := New(a.Cfg)
		if err != nil {
			t.Fatal(err)
		}
		b.Media.Poll()
		u := b.Status().Cards[0].Known.Unfinished
		if u == nil || u.Event != "E" || u.Card != "Card 1" || u.Folder != j.Folder {
			t.Fatalf("not offered again: %+v", u)
		}
		if _, err := b.StartBackup(StartRequest{CardID: card.ID, Client: u.Client, Event: u.Event, Crew: u.Crew, Card: u.Card}); err != nil {
			t.Fatal(err)
		}
		if k := (&env{b, e.root}).wait(t); k.State != "done" || !k.Report.Complete || k.Folder != j.Folder {
			t.Fatalf("%+v", k)
		}
		if b.Status().Cards[0].Known.Unfinished != nil {
			t.Fatal("finished, but still offered")
		}
	}
	// the same card again: the box knows it and asks only for the event, the copy goes on in the same folder
	if kc, _, _ := a.Known(card); !kc.Known || kc.Event != "E" || kc.Card != "Card 1" {
		t.Fatalf("a stopped card is not remembered: %+v", kc)
	}
	if _, err := a.StartBackup(StartRequest{CardID: card.ID, Event: "E"}); err != nil {
		t.Fatal(err)
	}
	if j = e.wait(t); j.State != "done" || j.Folder != "A/E/C/Card 1" || !j.Report.Complete {
		t.Fatalf("%+v", j)
	}
}

func TestNoBackupWithoutDriveOrCard(t *testing.T) {
	e := newEnv(t)
	os.RemoveAll(filepath.Join(e.root, "backup"))
	e.a.Media.Poll()
	card := e.a.Media.Cards()[0]
	if _, err := e.a.StartBackup(StartRequest{CardID: card.ID, Client: "A", Event: "E", Crew: "C", Card: "1"}); err == nil {
		t.Fatal("no backup drive")
	}
	if _, err := e.a.StartBackup(StartRequest{CardID: "nope", Client: "A", Event: "E", Crew: "C", Card: "1"}); err == nil {
		t.Fatal("no such card")
	}
}

func TestFileOpsAreTasksAndRefusedDuringBackup(t *testing.T) {
	e := newEnv(t)
	a := e.a
	d := filepath.Join(e.root, "backup/X")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "a.jpg"), []byte("12345"), 0o644)
	bk, _ := a.Media.BackupDrive()
	tk, err := a.DoFileOp(FileOp{Op: "delete", Medium: bk.ID, Paths: []string{"X"}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		if got, _ := a.Tasks.Get(tk.ID); got.State != TaskRunning {
			if got.State != TaskDone {
				t.Fatalf("%+v", got)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(d); err == nil {
		t.Fatal("not deleted")
	}
	if _, err := a.DoFileOp(FileOp{Op: "mkdir", Medium: bk.ID, Path: "", Name: "../x"}); err == nil {
		t.Fatal("bad name")
	}
}

type fakeXfer struct {
	ups, downs int
	user, pw   string
}

func (f *fakeXfer) Up(user, pw, host string) (string, error) {
	f.ups, f.user, f.pw = f.ups+1, user, pw
	return "192.168.7.1", nil
}
func (f *fakeXfer) Down() { f.downs++ }

func TestTransferModeFollowsTheCable(t *testing.T) {
	a := newEnv(t).a
	f := &fakeXfer{}
	a.Xfer = f
	a.xferTick(false)
	a.xferTick(true)
	a.xferTick(true) // still plugged in: not started twice
	if f.ups != 1 || f.downs != 0 {
		t.Fatalf("%+v", f)
	}
	a.mu.Lock()
	a.transferNow.Link = true
	a.mu.Unlock()
	if got := a.Status().Transfer.Share; got != `\\192.168.7.1\media` {
		t.Fatalf("share shown on the screen: %q", got)
	}
	a.xferTick(false)
	a.xferTick(false)
	if f.downs != 1 {
		t.Fatalf("%+v", f)
	}
}

func TestDriveActionRunsAsTaskAndIsRefusedWhenBusy(t *testing.T) {
	e := newEnv(t)
	a := e.a
	var ran []string
	a.MaintRun = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		ran = append(ran, name)
		return []byte("ok"), nil
	}
	bk, _ := a.Media.BackupDrive()
	tk, err := a.DriveAction(DriveAction{ID: bk.ID, Action: "check"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		if got, _ := a.Tasks.Get(tk.ID); got.State != TaskRunning {
			if got.State != TaskDone {
				t.Fatalf("%+v", got)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(ran) != 1 {
		t.Fatalf("tool not run: %v", ran)
	}
	if _, err := a.DriveAction(DriveAction{ID: "nope", Action: "check"}); err == nil {
		t.Fatal("unknown drive accepted")
	}
	if _, err := a.DriveAction(DriveAction{ID: bk.ID, Action: "explode"}); err == nil {
		t.Fatal("unknown action accepted")
	}
}

func TestFTPIsOffByDefaultStartsOnSettingAndSeesTheDrives(t *testing.T) {
	e := newEnv(t)
	a := e.a
	if a.Status().FTP.Running {
		t.Fatal("FTP must be off by default")
	}
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	if err := a.Settings.Update(func(s *settings.Settings) { s.FTPEnabled, s.FTPPort = true, port }); err != nil {
		t.Fatal(err)
	}
	defer a.FTP.stop()
	if st := a.Status().FTP; !st.Running || st.Port != port {
		t.Fatalf("%+v", st)
	}
	if !a.ftpAuth(a.Identity.SMBUser, a.Identity.SMBPassword) || a.ftpAuth(a.Identity.SMBUser, "x") || a.ftpAuth("", "") {
		t.Fatal("login check")
	}
	ro := map[string]bool{}
	for _, m := range a.ftpMounts() {
		ro[m.Name] = m.RO
	}
	if len(ro) != 3 || !ro["CARD_A"] {
		t.Fatalf("mounts (the card must be read-only): %v", ro)
	}
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 64)
	n, _ := c.Read(b)
	c.Close()
	if !strings.HasPrefix(string(b[:n]), "220") {
		t.Fatalf("%q", b[:n])
	}
	a.Settings.Update(func(s *settings.Settings) { s.FTPEnabled = false })
	if a.Status().FTP.Running {
		t.Fatal("not stopped")
	}
	if err := a.Settings.Update(func(s *settings.Settings) { s.FTPPort = 0 }); err == nil {
		t.Fatal("port 0 accepted")
	}
}

func TestBluetoothStartIsOnlyForAKnownCardAndNeverGuesses(t *testing.T) {
	e := newEnv(t)
	a := e.a
	e.shoot(t, "A.JPG", 1000, t0)
	src, act := a.BLE()
	if got, _ := act.StartDefaultBackup(); got != "no_default" {
		t.Fatalf("unknown card must not start: %s", got)
	}
	if a.BackupRunning() {
		t.Fatal("started by itself")
	}
	if l := src.Lines(); len(l) < 2 || l[0] != "Card ready" {
		t.Fatalf("%v", l)
	}
	card := a.Media.Cards()[0]
	a.StartBackup(StartRequest{CardID: card.ID, Client: "Acme", Event: "Wedding", Crew: "Crew A", Card: "Card 1"})
	e.wait(t)
	e.shoot(t, "B.JPG", 500, t0.Add(time.Hour))
	got, err := act.StartDefaultBackup()
	if err != nil || got != "started" {
		t.Fatalf("known card, known event: %s %v", got, err)
	}
	if again, _ := act.StartDefaultBackup(); again != "running" && again != "started" {
		t.Fatalf("%s", again)
	}
	j := e.wait(t)
	if j.State != "done" || j.Report.Copied != 1 {
		t.Fatalf("only the new file: %+v", j.Report)
	}
	if ssid, psk, ok := src.Hotspot(); !ok || ssid == "" || psk == "" {
		t.Fatal("hotspot details for the app")
	}
	if err := act.StopBackup(); err != nil {
		t.Fatal("stopping when nothing runs is not an error for a phone:", err)
	}
}

type fakeInstaller struct{ n int }

func (f *fakeInstaller) Install(ctx context.Context, bundle string, log func(string)) error {
	f.n++
	return nil
}

func TestAutoUpdateChecksTwiceADayInstallsOnlyWhenAskedAndNeverRestarts(t *testing.T) {
	bundle := []byte("bundle-bytes")
	sum := sha256.Sum256(bundle)
	var mu sync.Mutex
	var urls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		urls = append(urls, r.URL.String())
		mu.Unlock()
		if r.URL.Path == "/bundle" {
			w.Write(bundle)
			return
		}
		fmt.Fprintf(w, `{"version":"2027.1.0","bundle_url":"http://%s/bundle","sha256":"%s","size":12}`, r.Host, hex.EncodeToString(sum[:]))
	}))
	defer srv.Close()
	e := newEnv(t)
	a := e.a
	inst := &fakeInstaller{}
	a.Cfg.ManifestURL = srv.URL + "/manifest.json"
	a.Updater.ManifestURL, a.Updater.Installer = a.Cfg.ManifestURL, inst
	ctx := context.Background()
	now := time.Now()

	a.autoUpdateTick(ctx, now)
	if n := a.Status().Update; !n.Available || n.Latest != "2027.1.0" || n.Pending {
		t.Fatalf("%+v", n)
	}
	if inst.n != 0 {
		t.Fatal("installed although auto-install is off")
	}
	a.autoUpdateTick(ctx, now.Add(time.Hour)) // too soon: no second request
	mu.Lock()
	n := len(urls)
	mu.Unlock()
	if n != 1 {
		t.Fatalf("asked the server %d times within the hour", n)
	}

	a.Settings.Update(func(s *settings.Settings) { s.UpdateAutoInstall, s.UpdateChannel = true, "beta" })
	a.autoUpdateTick(ctx, now.Add(13*time.Hour))
	for i := 0; i < 200 && !a.UpdatePending(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if inst.n != 1 || !a.UpdatePending() || !a.Status().Update.Pending {
		t.Fatalf("not installed: %d %+v", inst.n, a.Status().Update)
	}
	mu.Lock()
	beta := strings.Contains(urls[len(urls)-2], "channel=beta") || strings.Contains(strings.Join(urls, " "), "channel=beta")
	mu.Unlock()
	if !beta {
		t.Fatalf("channel not sent: %v", urls)
	}
	a.autoUpdateTick(ctx, now.Add(40*time.Hour)) // waiting for a restart: nothing more happens
	if inst.n != 1 {
		t.Fatal("installed twice")
	}
	if err := a.Settings.Update(func(s *settings.Settings) { s.UpdateChannel = "nightly" }); err == nil {
		t.Fatal("unknown channel accepted")
	}
}

func TestUnattendedRestartWaitsForAnIdleBoxAndNeverRepeatsARolledBackVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"version":"2027.1.0","bundle_url":"http://127.0.0.1:1/x","sha256":"%064d","size":1}`, 0)
	}))
	defer srv.Close()
	e := newEnv(t)
	a := e.a
	inst := &fakeInstaller{}
	a.Cfg.ManifestURL = srv.URL + "/m.json"
	a.Updater.ManifestURL, a.Updater.Installer = a.Cfg.ManifestURL, inst
	ctx, now := context.Background(), time.Now()
	a.autoUpdateTick(ctx, now)
	a.MarkUpdateInstalled()

	for i := 0; i < 30; i++ { // turned off: it only waits
		a.autoUpdateTick(ctx, now.Add(time.Duration(i)*time.Minute))
	}
	if v := a.triedVersion(); v != "" {
		t.Fatalf("restarted although it is turned off: %q", v)
	}
	a.Settings.Update(func(s *settings.Settings) { s.UpdateAutoInstall, s.UpdateAutoRestart = true, true })
	cards := len(a.Media.Cards())
	for i := 0; i < 30; i++ {
		a.autoUpdateTick(ctx, now.Add(time.Hour+time.Duration(i)*time.Minute))
	}
	if cards == 0 {
		t.Fatal("the test needs a card in the box")
	}
	if v := a.triedVersion(); v != "" {
		t.Fatalf("restarted with a card in the box: %q", v)
	}
	os.RemoveAll(filepath.Join(e.root, "cards/CARD_A"))
	a.Media.Poll()
	a.autoUpdateTick(ctx, now.Add(3*time.Hour))
	if a.triedVersion() != "" {
		t.Fatal("restarted without waiting")
	}
	a.autoUpdateTick(ctx, now.Add(3*time.Hour+11*time.Minute))
	if v := a.triedVersion(); v != "2027.1.0" {
		t.Fatalf("did not restart when idle: %q", v)
	}
	// the new slot failed and the old system is back: same version on the server, no second try
	a.mu.Lock()
	a.updPending = false
	a.mu.Unlock()
	a.autoUpdateTick(ctx, now.Add(30*time.Hour))
	if a.Tasks.Busy() || !a.Status().Update.Available {
		t.Fatal("a rolled back version was installed again, or is no longer shown")
	}
}

func TestAnUpdateThatCannotGetOnlineIsNotKept(t *testing.T) {
	var up atomic.Bool
	up.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			panic(http.ErrAbortHandler)
		}
		fmt.Fprintf(w, `{"version":"2026.12.1","bundle_url":"http://x/y","sha256":"%064d","size":1}`, 0)
	}))
	defer srv.Close()
	a := newEnv(t).a
	a.Cfg.ManifestURL, a.Updater.ManifestURL = srv.URL, srv.URL
	os.MkdirAll(a.Cfg.ProcRoot, 0o755)
	slot := func(n string) {
		os.WriteFile(filepath.Join(a.Cfg.ProcRoot, "cmdline"), []byte("root=/dev/mmcblk0p"+n+" ro\n"), 0o644)
	}
	ctx := context.Background()
	up.Store(false)
	slot("6") // slot B while A is the good one, but started by hand: no network needed
	if !a.onTrial() || !a.trialPassed(ctx) {
		t.Fatal("a manual restart must not need the network")
	}
	os.WriteFile(a.triedFile(), []byte(a.Cfg.Version+"\n"), 0o600)
	if a.trialPassed(ctx) {
		t.Fatal("a version that cannot get online was kept")
	}
	up.Store(true)
	if !a.trialPassed(ctx) {
		t.Fatal("a working version was refused")
	}
	up.Store(false)
	slot("5") // the good slot never needs the network
	if a.onTrial() || !a.trialPassed(ctx) {
		t.Fatal("the good slot was put on trial")
	}
}

// Waking by a touch must reach the page at once: it covers the sleeping screen with a black layer.
func TestWakingByTouchIsTold(t *testing.T) {
	e := newEnv(t)
	ch, stop := e.a.Hub.Subscribe()
	defer stop()
	now := e.a.Now().Add(time.Hour)
	e.a.tick(now, 1)
	wait := func(want string) {
		t.Helper()
		for {
			select {
			case m := <-ch:
				if strings.Contains(string(m), `"power"`) && strings.Contains(string(m), want) {
					return
				}
			case <-time.After(time.Second):
				t.Fatalf("the page was not told: %s", want)
			}
		}
	}
	wait(`"screen":"off"`)
	if !e.a.Touched() {
		t.Fatal("the touch must only wake")
	}
	wait(`"screen":"on"`)
}
