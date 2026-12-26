package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestAnyUSB(t *testing.T) {
	e := newEnv(t)
	a := e.a
	stick := func(dir, id string) string {
		d := filepath.Join(e.root, "usb", dir)
		os.MkdirAll(filepath.Join(d, "a/b"), 0o755)
		os.WriteFile(filepath.Join(d, ".bbx-uuid"), []byte(id), 0o644)
		return d
	}
	put := func(d, n, s string) { os.WriteFile(filepath.Join(d, n), []byte(s), 0o644) }
	s1 := stick("STICK", "S-1")
	put(s1, "a/b/doc.txt", "one")
	put(s1, "film.mov", "two")
	a.Media.Poll()
	run := func(req USBRequest) *JobView {
		t.Helper()
		if _, err := a.StartUSB(req); err != nil {
			t.Fatal(err)
		}
		return e.wait(t)
	}
	day := "USB/" + a.localNow().Format("2006-01-02")
	pv, err := a.PreviewUSB(context.Background(), USBRequest{Source: "S-1"})
	if err != nil || pv.New != 2 || pv.Folder != day+"/STICK" || !pv.Fits {
		t.Fatalf("%+v %v", pv, err)
	}
	if _, err := os.Stat(filepath.Join(e.root, "backup/USB")); err == nil {
		t.Fatal("the preview made a folder")
	}
	j := run(USBRequest{Source: "S-1"})
	if j.State != "done" || !j.Report.Complete || j.Report.Copied != 2 || j.Method != "usb" || j.Target != "BK-1" {
		t.Fatalf("%+v", j)
	}
	if b, _ := os.ReadFile(filepath.Join(e.root, "backup", day, "STICK/a/b/doc.txt")); string(b) != "one" {
		t.Fatal("not copied")
	}
	if l, _ := os.ReadDir(s1); len(l) != 3 {
		t.Fatal("something was written to the source")
	}
	// again: only what is new, in the same folder
	put(s1, "new.jpg", "three")
	if j = run(USBRequest{Source: "S-1"}); j.Report.Copied != 1 || j.Report.Already != 2 || j.Folder != day+"/STICK" {
		t.Fatalf("%+v %+v", j, j.Report)
	}
	// another stick with the same name must not get into this folder
	os.Rename(s1, filepath.Join(e.root, "gone"))
	put(stick("STICK", "S-2"), "film.mov", "other")
	a.Media.Poll()
	if j = run(USBRequest{Source: "S-2"}); j.Folder != day+"/STICK 2" || j.Report.Copied != 1 {
		t.Fatalf("%+v", j)
	}
	// to another drive, and a card as a source; the last backup of the backup drive stays
	last := a.LastBackup().Folder
	if j = run(USBRequest{Source: "S-2", Target: "MR-1"}); j.State != "done" || j.Report.Copied != 1 || a.LastBackup().Folder != last {
		t.Fatalf("%+v", j)
	}
	if n := a.NewPaths("MR-1"); len(n) != 1 || n[0] != j.Folder {
		t.Fatal(n)
	}
	e.shoot(t, "X.NEF", 10, t0)
	if j = run(USBRequest{Source: "CA-1"}); j.Report.Copied != 1 || j.Folder != day+"/CARD_A" {
		t.Fatalf("%+v", j)
	}
	for _, bad := range []USBRequest{{Source: "S-2", Target: "S-2"}, {Source: "S-2", Target: "CA-1"}, {Source: "BK-1", Target: "MR-1"}, {Source: "S-1"}, {}} {
		if _, err := a.StartUSB(bad); err == nil && bad.Target != "CA-1" {
			t.Fatalf("started: %+v", bad)
		}
	}
	if _, err := a.StartUSB(USBRequest{Source: "S-2", Target: "CA-1"}); err == nil {
		t.Fatal("writes to a card")
	}
}

// A copy that was cut short goes on in its folder, also on another day.
func TestAnyUSBGoesOn(t *testing.T) {
	e := newEnv(t)
	a := e.a
	d := filepath.Join(e.root, "usb/DISK")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, ".bbx-uuid"), []byte("D-1"), 0o644)
	os.WriteFile(filepath.Join(d, "x"), []byte("x"), 0o644)
	a.Media.Poll()
	src, _ := a.Media.Get("D-1")
	old := "USB/2026-01-01/DISK"
	os.MkdirAll(filepath.Join(e.root, "backup", old), 0o755)
	a.noteUSB(USBCopy{Source: usbKey(src), Target: "BK-1", Folder: old})
	p, err := a.planUSB(USBRequest{Source: "D-1"})
	if err != nil || p.folder != old {
		t.Fatal(p.folder, err)
	}
	a.noteUSB(USBCopy{Source: usbKey(src), Target: "BK-1", Folder: old, Done: true})
	if p, _ = a.planUSB(USBRequest{Source: "D-1"}); p.folder == old || len(p.earlier) != 1 {
		t.Fatal(p.folder, p.earlier)
	}
}
