package jobs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"backupbox.local/appliance/daemon/internal/devices"
	"backupbox.local/appliance/daemon/internal/registry"
	"backupbox.local/appliance/daemon/internal/settings"
)

type rig struct {
	t      *testing.T
	root   string
	dm     *devices.Manager
	jm     *Manager
	cancel context.CancelFunc
}

func newRig(t *testing.T) *rig {
	root := t.TempDir()
	be := &devices.Fake{Root: root, Poll: 10 * time.Millisecond}
	dm := devices.NewManager(be, devices.Policy{}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go dm.Run(ctx)
	st, _ := settings.Open(filepath.Join(t.TempDir(), "s.json"))
	jm := New(Deps{Devices: dm, Settings: st, ReportEvery: time.Millisecond})
	r := &rig{t: t, root: root, dm: dm, jm: jm, cancel: cancel}
	wait(t, func() bool { _, tg := dm.Snapshot(); return tg != nil })
	return r
}

func wait(t *testing.T, c func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if c() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timeout")
}

func (r *rig) insert(card, uuid string, files map[string]string) {
	dir := filepath.Join(r.root, "sources", card)
	if away := filepath.Join(r.root, "sources", "."+card+".away"); exists(away) {
		os.Rename(away, dir) // the same physical card comes back
	}
	for rel, c := range files {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
		os.Chtimes(p, time.Unix(1700000000, 0), time.Unix(1700000000, 0))
	}
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(r.root, "sources", card+".uuid"), []byte(uuid), 0o644)
	wait(r.t, func() bool { _, ok := r.dm.Source("fake-" + card); return ok })
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// eject = unplug the card; its content stays on the card.
func (r *rig) eject(card string) {
	os.Rename(filepath.Join(r.root, "sources", card), filepath.Join(r.root, "sources", "."+card+".away"))
	wait(r.t, func() bool { _, ok := r.dm.Source("fake-" + card); return !ok })
}

func (r *rig) backup(card string, req PrepareRequest) (*Prepared, State) {
	r.t.Helper()
	req.Source = "fake-" + card
	p, err := r.jm.Prepare(context.Background(), req)
	if err != nil {
		r.t.Fatal(err)
	}
	if err := r.jm.Start(p.ID, true); err != nil {
		r.t.Fatal(err)
	}
	r.jm.Wait()
	return p, r.jm.State()
}

func TestNeverStartsWithoutExplicitConfirm(t *testing.T) {
	r := newRig(t)
	r.insert("EOS", "U-1", map[string]string{"DCIM/a.cr3": "aaa"})
	p, err := r.jm.Prepare(context.Background(), PrepareRequest{Source: "fake-EOS", Client: "Smith"})
	if err != nil {
		t.Fatal(err)
	}
	if r.jm.State().Phase != PhaseReady {
		t.Fatal("must wait in 'ready'")
	}
	if err := r.jm.Start(p.ID, false); err != ErrNoConfirm {
		t.Fatalf("got %v", err)
	}
	if err := r.jm.Start("bogus", true); err != ErrStale {
		t.Fatalf("got %v", err)
	}
	if r.jm.Running() {
		t.Fatal("started by accident")
	}
	// nothing written to the target
	if _, err := os.Stat(filepath.Join(r.root, "target", "Smith")); err == nil {
		t.Fatal("target touched before confirm")
	}
}

func TestEndToEndReturningCardCopiesOnlyNewFiles(t *testing.T) {
	r := newRig(t)
	r.insert("EOS", "U-1", map[string]string{"DCIM/a.cr3": "aaa", "DCIM/b.cr3": "bbb"})
	p1, st := r.backup("EOS", PrepareRequest{Client: "Smith", Event: "Wedding", Crew: "Alex", CardName: "A001"})
	if st.Phase != PhaseDone || st.Result.Copied != 2 || p1.Returning || p1.DestRel != "Smith/Wedding/Alex/A001" {
		t.Fatalf("first: %+v %+v", p1, st)
	}
	// the card got an ID file
	if registry.ReadCardID(filepath.Join(r.root, "sources", "EOS")) == "" {
		t.Fatal("ID file not written to card")
	}
	r.jm.Reset()

	// Card comes back (re-inserted) with 2 extra photos. The person types nothing.
	r.eject("EOS")
	r.insert("EOS", "U-1", map[string]string{"DCIM/c.cr3": "ccc", "DCIM/101/d.cr3": "ddd"})
	p2, err := r.jm.Prepare(context.Background(), PrepareRequest{Source: "fake-EOS"})
	if err != nil {
		t.Fatal(err)
	}
	if !p2.Returning || p2.NewFiles != 2 || p2.Known != 2 || p2.CardName != "A001" || p2.DestRel != "Smith/Wedding/Alex/A001" {
		t.Fatalf("returning card not recognised: %+v", p2)
	}
	if err := r.jm.Start(p2.ID, true); err != nil {
		t.Fatal(err)
	}
	r.jm.Wait()
	st = r.jm.State()
	if st.Phase != PhaseDone || st.Result.Copied != 2 {
		t.Fatalf("second: %+v", st)
	}
	for _, f := range []string{"a.cr3", "b.cr3", "c.cr3", "101/d.cr3"} {
		if _, err := os.Stat(filepath.Join(r.root, "target/Smith/Wedding/Alex/A001/DCIM", f)); err != nil {
			t.Fatalf("missing %s: %v", f, err)
		}
	}
	if recent := r.jm.Recent(5); len(recent) != 2 || recent[0].Result.Copied != 2 {
		t.Fatalf("history of jobs: %+v", recent)
	}
}

// Card keeps its ID file even if the filesystem UUID changes (reformat in
// camera keeps neither, but copying the card to a new volume would).
func TestCardRecognisedByIDFileAfterUUIDChange(t *testing.T) {
	r := newRig(t)
	r.insert("CARD", "U-OLD", map[string]string{"a.jpg": "1"})
	p1, _ := r.backup("CARD", PrepareRequest{Client: "X", CardName: "B002"})
	r.jm.Reset()
	r.eject("CARD")
	r.insert("CARD", "U-NEW", map[string]string{"b.jpg": "2"})
	// the card directory is kept in place by the fake; its ID file survived
	p2, err := r.jm.Prepare(context.Background(), PrepareRequest{Source: "fake-CARD"})
	if err != nil {
		t.Fatal(err)
	}
	if !p2.Returning || p2.CardID != p1.CardID || p2.CardName != "B002" || p2.Known != 1 || p2.NewFiles != 1 {
		t.Fatalf("not recognised: %+v", p2)
	}
}

func TestNoTargetAndMissingSource(t *testing.T) {
	r := newRig(t)
	if _, err := r.jm.Prepare(context.Background(), PrepareRequest{Source: "fake-nothing"}); err != ErrNoSource {
		t.Fatalf("got %v", err)
	}
}

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"Smith & Co": "Smith & Co", "../../etc": "-..-etc", "a/b": "a-b", "  ": "FB", "...": "FB", "x\x00y": "x-y", "C:\\temp": "C--temp",
	}
	for in, want := range cases {
		got := CleanName(in, "FB")
		if got != want {
			t.Errorf("%q -> %q want %q", in, got, want)
		}
	}
	long := ""
	for i := 0; i < 100; i++ {
		long += "é"
	}
	if n := len([]rune(CleanName(long, "x"))); n != 64 {
		t.Errorf("len %d", n)
	}
	if got := CleanName("..", "FB"); got != "FB" {
		t.Errorf("%q", got)
	}
}
