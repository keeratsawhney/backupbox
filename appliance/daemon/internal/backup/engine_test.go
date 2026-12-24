package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func put(t *testing.T, root, rel string, size int, mt time.Time) []byte {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	b := make([]byte, size)
	rand.Read(b)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, mt, mt)
	return b
}

func read(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func run(t *testing.T, o Options) (*Plan, *Report) {
	t.Helper()
	p, err := MakePlan(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Run(context.Background(), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p, r
}

var t0 = time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

func TestFirstBackupCopiesEverythingAndVerifies(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "Acme/Wedding/Crew/Card 1")
	a := put(t, card, "DCIM/100/IMG_0001.CR3", 300_000, t0)
	put(t, card, "DCIM/100/IMG_0002.CR3", 1000, t0.Add(time.Minute))
	put(t, card, "System Volume Information/junk", 10, t0)
	put(t, card, ".bbx-id", 10, t0)
	put(t, card, "._IMG_0001.CR3", 10, t0)
	p, r := run(t, Options{Src: card, DstRoot: dst})
	if p.TotalBytes != 301_000 || len(p.ToCopy) != 2 {
		t.Fatalf("plan %+v", p.ToCopy)
	}
	if !r.Complete || r.Copied != 2 || r.Verified != 2 || r.Already != 0 || !r.Full {
		t.Fatalf("%+v", r)
	}
	if !bytes.Equal(read(t, filepath.Join(dst, "DCIM/100/IMG_0001.CR3")), a) {
		t.Fatal("content differs")
	}
	st, _ := os.Stat(filepath.Join(dst, "DCIM/100/IMG_0001.CR3"))
	if !st.ModTime().Equal(t0) {
		t.Fatalf("mtime not kept: %v", st.ModTime())
	}
	for _, junk := range []string{"System Volume Information", ".bbx-id", "._IMG_0001.CR3"} {
		if _, err := os.Stat(filepath.Join(dst, junk)); err == nil {
			t.Fatalf("junk copied: %s", junk)
		}
	}
	if r.ReportFile == "" {
		t.Fatal("no report written")
	}
	if b := read(t, r.ReportFile); !bytes.Contains(b, []byte("COMPLETE")) {
		t.Fatalf("report: %s", b)
	}
	// no part files left
	filepath.Walk(dst, func(p string, i os.FileInfo, _ error) error {
		if filepath.Ext(p) == PartSuffix {
			t.Fatalf("part file left: %s", p)
		}
		return nil
	})
}

func TestSameCardReturnsWithMoreFiles_OnlyNewCopied(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	put(t, card, "DCIM/A.JPG", 5000, t0)
	put(t, card, "DCIM/B.JPG", 6000, t0)
	run(t, Options{Src: card, DstRoot: dst})
	// evening: two more photos
	put(t, card, "DCIM/C.JPG", 7000, t0.Add(time.Hour))
	put(t, card, "DCIM/D.JPG", 8000, t0.Add(time.Hour))
	p, r := run(t, Options{Src: card, DstRoot: dst})
	if len(p.ToCopy) != 2 || p.TotalBytes != 15000 {
		t.Fatalf("expected only the 2 new files, plan: %+v", p.ToCopy)
	}
	if r.Copied != 2 || r.Already != 2 || r.Verified != 4 || !r.Complete {
		t.Fatalf("%+v", r)
	}
}

func TestKnownCardNewEventOnlyNewFilesComparedWithEarlierFolders(t *testing.T) {
	card := t.TempDir()
	root := t.TempDir()
	morning := filepath.Join(root, "Acme/Event1/Crew/Card 1")
	put(t, card, "DCIM/A.JPG", 5000, t0)
	put(t, card, "DCIM/B.JPG", 6000, t0)
	run(t, Options{Src: card, DstRoot: morning})
	put(t, card, "DCIM/C.JPG", 7000, t0.Add(time.Hour))
	evening := filepath.Join(root, "Acme/Event2/Crew/Card 1")
	p, r := run(t, Options{Src: card, DstRoot: evening, Earlier: []string{morning}})
	if len(p.ToCopy) != 1 || p.ToCopy[0].Rel != "DCIM/C.JPG" {
		t.Fatalf("plan %+v", p.ToCopy)
	}
	if r.Copied != 1 || r.Already != 2 || !r.Complete || r.Full {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(evening, "DCIM/A.JPG")); err == nil {
		t.Fatal("already backed up file copied again")
	}
}

func TestChangedFileKeepsOldVersionInReplaced(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	old := put(t, card, "DCIM/IMG_0001.JPG", 4000, t0)
	run(t, Options{Src: card, DstRoot: dst})
	// the camera reused the number: different file, same name
	nw := put(t, card, "DCIM/IMG_0001.JPG", 4000, t0.Add(48*time.Hour))
	start := t0.Add(72 * time.Hour)
	p, r := run(t, Options{Src: card, DstRoot: dst, Now: func() time.Time { return start }})
	if len(p.ToCopy) != 1 || !p.ToCopy[0].Replace || p.Replaces != 1 {
		t.Fatalf("%+v", p.ToCopy)
	}
	if r.Replaced != 1 || !r.Complete {
		t.Fatalf("%+v", r)
	}
	if !bytes.Equal(read(t, filepath.Join(dst, "DCIM/IMG_0001.JPG")), nw) {
		t.Fatal("new version not in place")
	}
	kept := filepath.Join(dst, "_replaced", start.Format("2006-01-02_150405"), "DCIM/IMG_0001.JPG")
	if !bytes.Equal(read(t, kept), old) {
		t.Fatal("old version lost")
	}
}

func TestSizeEqualButDateDifferentIsNotTheSameFile(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	put(t, card, "A.RAW", 1234, t0)
	run(t, Options{Src: card, DstRoot: dst})
	put(t, card, "A.RAW", 1234, t0.Add(24*time.Hour))
	p, _ := run(t, Options{Src: card, DstRoot: dst})
	if len(p.ToCopy) != 1 {
		t.Fatal("same name and size with another date must be copied")
	}
}

func TestFATTimeToleranceTwoSecondsAndDST(t *testing.T) {
	for _, d := range []time.Duration{0, 1500 * time.Millisecond, time.Hour, time.Hour + 2*time.Second, -time.Hour} {
		if !SameTime(t0, t0.Add(d)) {
			t.Errorf("%v should be tolerated", d)
		}
	}
	for _, d := range []time.Duration{5 * time.Second, 2 * time.Hour, time.Hour + 10*time.Second} {
		if SameTime(t0, t0.Add(d)) {
			t.Errorf("%v should differ", d)
		}
	}
}

func TestInterruptedCopyResumes(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	big := put(t, card, "VID/BIG.MP4", 400_000, t0)
	put(t, card, "VID/SMALL.MP4", 1000, t0)
	ctx, cancel := context.WithCancel(context.Background())
	o := Options{Src: card, DstRoot: dst, Chunk: 4096, Hook: func(rel string, done int64) {
		if rel == "VID/BIG.MP4" && done > 150_000 {
			cancel()
		}
	}}
	p, _ := MakePlan(ctx, o)
	r, err := Run(ctx, p, nil)
	if !errors.Is(err, context.Canceled) || !r.Interrupted {
		t.Fatalf("expected interruption, got %v", err)
	}
	part := filepath.Join(dst, "VID/BIG.MP4"+PartSuffix)
	st, err := os.Stat(part)
	if err != nil || st.Size() < 100_000 {
		t.Fatalf("no usable part file: %v %v", st, err)
	}
	partSize := st.Size()
	if _, err := os.Stat(filepath.Join(dst, "VID/BIG.MP4")); err == nil {
		t.Fatal("unfinished file must not carry its final name")
	}
	// run again: resumes
	var resumedFrom int64 = -1
	o2 := Options{Src: card, DstRoot: dst, Chunk: 4096, Hook: func(rel string, done int64) {
		if rel == "VID/BIG.MP4" && resumedFrom < 0 {
			resumedFrom = done
		}
	}}
	p2, r2 := run(t, o2)
	if !r2.Complete {
		t.Fatalf("%+v", r2)
	}
	if resumedFrom < partSize { // done counter starts at the verified prefix
		t.Fatalf("did not resume: first chunk at %d, part was %d", resumedFrom, partSize)
	}
	_ = p2
	if !bytes.Equal(read(t, filepath.Join(dst, "VID/BIG.MP4")), big) {
		t.Fatal("resumed file differs from source")
	}
}

func TestResumeRejectsCorruptPartFile(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	data := put(t, card, "A.MOV", 50_000, t0)
	os.MkdirAll(dst, 0o755)
	bad := append([]byte{}, data[:20_000]...)
	bad[10_000] ^= 0xff // a flipped byte inside the "prefix"
	os.WriteFile(filepath.Join(dst, "A.MOV"+PartSuffix), bad, 0o644)
	_, r := run(t, Options{Src: card, DstRoot: dst, Chunk: 4096})
	if !r.Complete || !bytes.Equal(read(t, filepath.Join(dst, "A.MOV")), data) {
		t.Fatalf("corrupt prefix must be discarded: %+v", r)
	}
}

func TestResumeOversizedPartFileStartsOver(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	data := put(t, card, "A.MOV", 1000, t0)
	os.MkdirAll(dst, 0o755)
	os.WriteFile(filepath.Join(dst, "A.MOV"+PartSuffix), make([]byte, 5000), 0o644)
	_, r := run(t, Options{Src: card, DstRoot: dst})
	if !r.Complete || !bytes.Equal(read(t, filepath.Join(dst, "A.MOV")), data) {
		t.Fatal("oversized part file must be discarded")
	}
}

func TestNeverOverwritesEvenWhenFileAppearsAfterPlan(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	put(t, card, "A.JPG", 100, t0)
	p, _ := MakePlan(context.Background(), Options{Src: card, DstRoot: dst})
	os.MkdirAll(dst, 0o755)
	other := []byte("someone else's file")
	os.WriteFile(filepath.Join(dst, "A.JPG"), other, 0o644)
	if _, err := Run(context.Background(), p, nil); err != nil {
		t.Fatal(err)
	}
	found := false
	filepath.Walk(filepath.Join(dst, "_replaced"), func(p string, i os.FileInfo, _ error) error {
		if !i.IsDir() && bytes.Equal(read(t, p), other) {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatal("the older file was overwritten, not kept")
	}
}

func TestDeepVerifyDetectsSilentCorruption(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	put(t, card, "A.JPG", 4096, t0)
	run(t, Options{Src: card, DstRoot: dst})
	p := filepath.Join(dst, "A.JPG")
	b := read(t, p)
	b[100] ^= 1
	os.WriteFile(p, b, 0o644)
	os.Chtimes(p, t0, t0)
	_, r := run(t, Options{Src: card, DstRoot: dst, Deep: true})
	if r.Complete || len(r.Missing) != 1 {
		t.Fatalf("corruption not detected: %+v", r)
	}
	if bb := read(t, r.ReportFile); !bytes.Contains(bb, []byte("INCOMPLETE")) || !bytes.Contains(bb, []byte("MISSING: A.JPG")) {
		t.Fatalf("%s", bb)
	}
}

func TestNoSpace(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	put(t, card, "A.JPG", 10_000, t0)
	p, _ := MakePlan(context.Background(), Options{Src: card, DstRoot: dst, Free: func(string) (int64, error) { return 5000, nil }})
	_, err := Run(context.Background(), p, nil)
	if !errors.Is(err, ErrNoSpace) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("nothing may be created when it does not fit")
	}
}

func TestDryRunTotalIsFixedAndProgressNeverGoesBack(t *testing.T) {
	card, dst := t.TempDir(), filepath.Join(t.TempDir(), "card")
	for i := 0; i < 8; i++ {
		put(t, card, "DCIM/F"+string(rune('A'+i))+".JPG", 60_000, t0)
	}
	// a clock that moves 100 ms per reading so that throttled updates still happen
	now := t0
	clock := func() time.Time { now = now.Add(100 * time.Millisecond); return now }
	p, err := MakePlan(context.Background(), Options{Src: card, DstRoot: dst, Chunk: 8192, Now: clock})
	if err != nil {
		t.Fatal(err)
	}
	var last Progress
	n := 0
	_, err = Run(context.Background(), p, func(pr Progress) {
		n++
		if pr.TotalBytes != p.TotalBytes || pr.TotalBytes != 480_000 {
			t.Fatalf("total changed: %d", pr.TotalBytes)
		}
		if pr.Percent < last.Percent {
			t.Fatalf("percent went back: %v -> %v", last.Percent, pr.Percent)
		}
		if pr.DoneBytes < last.DoneBytes {
			t.Fatal("bytes went back")
		}
		last = pr
	})
	if err != nil || last.Percent != 100 || last.Phase != "done" || n < 5 {
		t.Fatalf("%v %+v n=%d", err, last, n)
	}
}

func TestMirrorCopiesFolderTreeAndKeepsReplaced(t *testing.T) {
	src := t.TempDir()
	put(t, src, "DCIM/A.JPG", 100, t0)
	put(t, src, "_replaced/2026-05-01_100000/DCIM/A.JPG", 100, t0)
	dst := filepath.Join(t.TempDir(), "Acme/E/C/Card 1")
	_, r := run(t, Options{Src: src, DstRoot: dst})
	if !r.Complete || r.Copied != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestMissingSourceIsReported(t *testing.T) {
	_, err := MakePlan(context.Background(), Options{Src: filepath.Join(t.TempDir(), "nothing"), DstRoot: t.TempDir()})
	if err == nil {
		t.Fatal("expected an error")
	}
}

// ---- estimator ----

func TestEstimatorPercentMonotonicAndETABounded(t *testing.T) {
	total := int64(1 << 30)
	now := t0
	e := NewEstimator(total, now)
	var done int64
	lastPct, lastETA := 0.0, -1
	for i := 0; i < 600; i++ {
		now = now.Add(time.Second)
		rate := int64(90 << 20) // 90 MB/s
		if i > 100 && i < 130 {
			rate = 5 << 20 // a stall: slow files
		}
		if i == 50 {
			done -= 0 // a rounded rsync-like backwards value must not matter
		}
		done += rate
		if done > total {
			done = total
		}
		d := done
		if i%17 == 0 {
			d = done - 20<<20 // jittery reading, below the last one
			if d < 0 {
				d = 0
			}
		}
		pct, speed, eta := e.Update(now, d)
		if pct < lastPct {
			t.Fatalf("percent went back at %d: %v < %v", i, pct, lastPct)
		}
		if lastETA >= 0 && eta > lastETA+2 {
			t.Fatalf("ETA jumped up at %d: %d -> %d (speed %.0f)", i, lastETA, eta, speed)
		}
		if lastETA >= 0 && eta < lastETA-3 && eta > 0 && lastETA > 5 {
			t.Fatalf("ETA jumped down at %d: %d -> %d", i, lastETA, eta)
		}
		lastPct, lastETA = pct, eta
		if done >= total {
			break
		}
	}
	if lastPct != 100 || lastETA != 0 {
		t.Fatalf("end: %v %v", lastPct, lastETA)
	}
}

func TestEstimatorETAUnknownAtStart(t *testing.T) {
	e := NewEstimator(100, t0)
	if _, _, eta := e.Update(t0, 0); eta != -1 {
		t.Fatalf("eta %d", eta)
	}
}

// ---- history ----

func TestHistoryAndCardsLeft(t *testing.T) {
	h := OpenHistory(filepath.Join(t.TempDir(), "h.jsonl"))
	if h.CardsLeft(1<<40) != -1 {
		t.Fatal("no history: unknown")
	}
	h.Append(Record{Time: 1, Bytes: 30 << 30, Full: true, Complete: true})
	h.Append(Record{Time: 2, Bytes: 50 << 30, Full: true, Complete: true})
	h.Append(Record{Time: 3, Bytes: 1 << 30, Full: false, Complete: true}) // evening top-up: not a measure of a card
	h.Append(Record{Time: 4, Bytes: 90 << 30, Full: true, Complete: false})
	if n := h.CardsLeft(320 << 30); n != 8 { // average 40 GB -> 8 cards
		t.Fatalf("cards left %d", n)
	}
	if r, ok := h.Last(); !ok || r.Time != 4 {
		t.Fatal("last")
	}
}

// The card is pulled out in the middle: the backup stops at once and says why, and goes on where it was with the card back.
func TestCardPulledWhileCopying(t *testing.T) {
	root := t.TempDir()
	src, away, dst := filepath.Join(root, "card"), filepath.Join(root, "away"), filepath.Join(root, "drive")
	_ = os.MkdirAll(src, 0o755)
	for i := 0; i < 20; i++ {
		_ = os.WriteFile(filepath.Join(src, fmt.Sprintf("IMG_%02d.JPG", i)), bytes.Repeat([]byte{byte(i)}, 50000), 0o644)
	}
	o := Options{Src: src, DstRoot: dst}
	pulled := false
	o.Hook = func(rel string, _ int64) {
		if rel == "IMG_05.JPG" && !pulled {
			pulled = true
			_ = os.Rename(src, away)
		}
	}
	p, err := MakePlan(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	rep, err := Run(context.Background(), p, nil)
	if !errors.Is(err, ErrSourceLost) || rep.Complete || len(rep.Errors) != 1 || time.Since(began) > 3*time.Second {
		t.Fatalf("%v %+v", err, rep)
	}
	_ = os.Rename(away, src)
	o.Hook = nil
	p, _ = MakePlan(context.Background(), o)
	if rep, err = Run(context.Background(), p, nil); err != nil || !rep.Complete || rep.Already < 5 || rep.Verified != 20 {
		t.Fatalf("%v %+v", err, rep)
	}
}
