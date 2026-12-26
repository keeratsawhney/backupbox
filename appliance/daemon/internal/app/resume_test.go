package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnInstalledUpdateSurvivesSwitchingOff(t *testing.T) {
	a := newEnv(t).a
	st := filepath.Join(a.Cfg.DataDir, "rauc/boot-state")
	os.MkdirAll(st, 0o755)
	os.MkdirAll(a.Cfg.ProcRoot, 0o755)
	put := func(n, v string) { os.WriteFile(filepath.Join(st, n), []byte(v+"\n"), 0o644) }
	start := func(v, part string) bool { // power on
		os.WriteFile(filepath.Join(a.Cfg.ProcRoot, "cmdline"), []byte("root=/dev/mmcblk0p"+part+" ro\n"), 0o644)
		a.Cfg.Version = v
		return a.resumeUpdate()
	}
	install := func() {
		os.Remove(filepath.Join(st, "failed"))
		put("primary", "B")
		a.updNote.Latest = "2026.12.9"
		a.MarkUpdateInstalled()
	}
	if start("2026.12.8", "5") {
		t.Fatal("nothing is installed")
	}
	// installed, then switched off without a restart: the next power-on starts it
	install()
	if !start("2026.12.8", "5") {
		t.Fatal("the update is forgotten")
	}
	// it runs, the power goes before it is marked good: once more
	if start("2026.12.9", "6") {
		t.Fatal("it runs already")
	}
	if !start("2026.12.8", "5") {
		t.Fatal("no second try")
	}
	// but not for ever
	if start("2026.12.8", "5") || start("2026.12.8", "5") {
		t.Fatal("it restarts again and again")
	}
	// a version that failed its trial is not started again
	install()
	put("failed", "x")
	if start("2026.12.8", "5") {
		t.Fatal("a failed version is started again")
	}
	// the old version was marked good again: the bootloader no longer knows the other slot
	install()
	put("primary", "A")
	if start("2026.12.8", "5") {
		t.Fatal("restarts into nothing")
	}
	// kept: the note goes
	install()
	put("good", "B")
	if start("2026.12.9", "6") {
		t.Fatal("restarts although it is kept")
	}
	if _, err := os.Stat(a.readyFile()); err == nil {
		t.Fatal("the note stays")
	}
}

func TestSwitchingOffKeepsAVersionThatWorks(t *testing.T) {
	a := newEnv(t).a
	os.MkdirAll(a.Cfg.ProcRoot, 0o755)
	os.WriteFile(filepath.Join(a.Cfg.ProcRoot, "cmdline"), []byte("root=/dev/mmcblk0p6 ro\n"), 0o644)
	a.screenUp.Store(true)
	if !a.keepNow() {
		t.Fatal("goes back although it was in use")
	}
	os.WriteFile(a.triedFile(), []byte(a.Cfg.Version+"\n"), 0o600)
	if a.keepNow() {
		t.Fatal("started by itself: it has to get online first")
	}
}

// Closing the drives makes the box's own data read-only, so the new version has to be marked good before.
func TestLeavingMarksGoodBeforeTheDataIsClosed(t *testing.T) {
	b, err := os.ReadFile("leave.go")
	if err != nil {
		t.Fatal(err)
	}
	keep, close := strings.Index(string(b), "a.keepOnLeave()"), strings.Index(string(b), "a.closeDrives(")
	if keep < 0 || close < 0 || keep > close {
		t.Fatal("keepOnLeave must come before closeDrives")
	}
}

// A version with other screen drivers stays only after a tap on the box's own screen: a dark screen cannot be noticed otherwise.
func TestADarkScreenBringsTheOldVersionBack(t *testing.T) {
	a := newEnv(t).a
	os.MkdirAll(a.Cfg.ProcRoot, 0o755)
	os.WriteFile(filepath.Join(a.Cfg.ProcRoot, "cmdline"), []byte("root=/dev/mmcblk0p6 ro\n"), 0o644)
	ctx := context.Background()
	if !a.trialPassed(ctx) {
		t.Fatal("a box without a screen gets no updates any more")
	}
	os.WriteFile(filepath.Join(a.Cfg.DataDir, "boot-logo.raw"), []byte("x"), 0o600)
	if a.trialPassed(ctx) || a.keepNow() {
		t.Fatal("the screen is gone and nobody minds")
	}
	a.screenUp.Store(true) // the page is drawn, but the screen may be dark
	if a.trialPassed(ctx) || a.keepNow() || !a.needsEyes() {
		t.Fatal("kept although nobody has seen it")
	}
	a.UpdateSeen(false) // on a phone
	if a.keepNow() {
		t.Fatal("a phone does not count")
	}
	a.UpdateSeen(true)
	if !a.trialPassed(ctx) || !a.keepNow() || a.needsEyes() {
		t.Fatal("tapped, but not kept")
	}
	// the next version starts the screen in the same way: the drawn page is enough again
	a.screenUp.Store(false)
	if a.trialPassed(ctx) {
		t.Fatal("no page, but kept")
	}
	a.screenUp.Store(true)
	if !a.trialPassed(ctx) {
		t.Fatal("refused")
	}
}
