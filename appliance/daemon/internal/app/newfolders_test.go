package app

import (
	"os"
	"path/filepath"
	"testing"

	"bbxd/internal/files"
)

func TestNewBadgeUntilOpened(t *testing.T) {
	e := newEnv(t)
	a := e.a
	root := filepath.Join(e.root, "backup")
	badge := func(at string) (out []string) {
		l, err := files.List(root, at, files.ListOpts{NewPaths: a.NewPaths("BK-1")})
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range l.Entries {
			if x.New {
				out = append(out, x.Name)
			}
		}
		return out
	}
	is := func(at string, want ...string) {
		t.Helper()
		got := badge(at)
		if len(got) != len(want) {
			t.Fatalf("%q: %v instead of %v", at, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%q: %v instead of %v", at, got, want)
			}
		}
	}
	os.MkdirAll(filepath.Join(root, "Old Client/E"), 0o755)
	e.shoot(t, "A.NEF", 10, t0)
	for _, c := range []string{"Card 1", "Card 2"} { // two backups in a row: both are new
		e.shoot(t, c+".NEF", 10, t0)
		if _, err := a.StartBackup(StartRequest{CardID: "CA-1", Client: "Smith", Event: "Wedding", Crew: "B", Card: c}); err != nil {
			t.Fatal(err)
		}
		e.wait(t)
	}
	is("", "Smith")
	is("Smith/Wedding/B", "Card 1", "Card 2")
	a.OpenedFolder("BK-1", "Smith") // on the way: the badge stays, the new cards were not seen yet
	a.OpenedFolder("BK-1", "Smith/Wedding/B/Card 1/")
	is("Smith/Wedding/B", "Card 2")
	is("", "Smith")
	// a box that was switched off still knows
	b, _ := New(a.Cfg)
	b.Media.Poll()
	if p := b.NewPaths("BK-1"); len(p) != 1 {
		t.Fatal(p)
	}
	a.OpenedFolder("BK-1", "Smith/Wedding/B/Card 2")
	is("")
	// by hand, and gone again
	if _, err := a.DoFileOp(FileOp{Op: "mkdir", Medium: "BK-1", Path: "Old Client", Name: "New Event"}); err != nil {
		t.Fatal(err)
	}
	is("Old Client", "New Event")
	os.Remove(filepath.Join(root, "Old Client/New Event"))
	is("")
	// photos of a camera
	in := a.cameraInbox("camera2")
	d, err := in.Dir()
	if err != nil {
		t.Fatal(err)
	}
	in.Took(filepath.Join(d, "DSC1.JPG"))
	is("", "Camera")
}
