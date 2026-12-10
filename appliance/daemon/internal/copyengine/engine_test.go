package copyengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"backupbox.local/appliance/daemon/internal/registry"
)

type env struct {
	t       *testing.T
	src     string
	dst     string
	reg     *registry.Registry
	hist    *MemHistory
	cardID  string
	destRel string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, src: t.TempDir(), dst: t.TempDir(), hist: &MemHistory{}, destRel: "Smith/Wedding/Alex/A001"}
	r, err := registry.Open(filepath.Join(e.dst, ".backupbox", "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	e.reg = r
	c, _, _ := r.Resolve(registry.Identity{FSUUID: "1234-ABCD"}, time.Now())
	e.cardID = c.ID
	return e
}

func (e *env) write(root, rel, content string, mtime int64) {
	e.t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
	os.Chtimes(p, time.Unix(mtime, 0), time.Unix(mtime, 0))
}

func (e *env) job() *Job {
	return &Job{ID: "job1", CardID: e.cardID, CardName: "A001", SourceRoot: e.src, TargetRoot: e.dst,
		DestRel: e.destRel, Registry: e.reg, History: e.hist, BufSize: 4}
}

func (e *env) run(j *Job) (*Plan, Result) {
	e.t.Helper()
	ctx := context.Background()
	p, err := BuildPlan(ctx, j)
	if err != nil {
		e.t.Fatal(err)
	}
	res, err := Run(ctx, j, p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return p, res
}

func (e *env) tree() []string {
	var out []string
	base := filepath.Join(e.dst, filepath.FromSlash(e.destRel))
	filepath.Walk(base, func(p string, i os.FileInfo, err error) error {
		if err == nil && i.Mode().IsRegular() {
			r, _ := filepath.Rel(base, p)
			out = append(out, filepath.ToSlash(r))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func TestFirstBackupCopiesAndVerifies(t *testing.T) {
	e := newEnv(t)
	e.write(e.src, "DCIM/100CANON/IMG_0001.CR3", "raw-one", 1000)
	e.write(e.src, "DCIM/100CANON/IMG_0002.CR3", "raw-two-longer", 1001)
	e.write(e.src, "PRIVATE/M4ROOT/C0001.MP4", "video", 1002)
	e.write(e.src, "System Volume Information/junk", "x", 1)
	e.write(e.src, registry.IDFileName, `{"id":"x"}`, 1)

	p, res := e.run(e.job())
	if p.NewFiles != 3 || res.Copied != 3 || res.Failed != 0 {
		t.Fatalf("plan=%+v res=%+v", p, res)
	}
	want := []string{"DCIM/100CANON/IMG_0001.CR3", "DCIM/100CANON/IMG_0002.CR3", "PRIVATE/M4ROOT/C0001.MP4"}
	if got := e.tree(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("tree %v", got)
	}
	b, _ := os.ReadFile(filepath.Join(e.dst, e.destRel, "DCIM/100CANON/IMG_0002.CR3"))
	if string(b) != "raw-two-longer" {
		t.Fatalf("content %q", b)
	}
	st, _ := os.Stat(filepath.Join(e.dst, e.destRel, "DCIM/100CANON/IMG_0001.CR3"))
	if st.ModTime().Unix() != 1000 {
		t.Fatalf("mtime not preserved: %v", st.ModTime())
	}
	// history has a checksum per file
	if len(e.hist.Recs) != 3 {
		t.Fatalf("history %d", len(e.hist.Recs))
	}
	for _, r := range e.hist.Recs {
		if r.Status != "copied" || len(r.SHA256) != 64 || r.Dest == "" {
			t.Fatalf("bad record %+v", r)
		}
	}
	if e.hist.Recs[0].SHA256 != sum("raw-one") {
		t.Fatal("history checksum wrong")
	}
	// no leftovers
	for _, f := range e.tree() {
		if strings.HasSuffix(f, PartSuffix) {
			t.Fatalf("partial file left: %s", f)
		}
	}
}

// The headline scenario: same card comes back with extra files.
func TestSameCardReturnsWithExtraFilesOnlyNewAreCopied(t *testing.T) {
	e := newEnv(t)
	e.write(e.src, "DCIM/IMG_0001.CR3", "one", 1000)
	e.write(e.src, "DCIM/IMG_0002.CR3", "two", 1001)
	_, res := e.run(e.job())
	if res.Copied != 2 {
		t.Fatalf("first run %+v", res)
	}

	// Nothing new: nothing to do.
	e.hist.Recs = nil
	p, res := e.run(e.job())
	if p.NewFiles != 0 || p.KnownFiles != 2 || res.Copied != 0 || len(e.hist.Recs) != 0 {
		t.Fatalf("idle rerun plan=%+v res=%+v", p, res)
	}

	// Card returns with 2 more photos.
	e.write(e.src, "DCIM/IMG_0003.CR3", "three", 1002)
	e.write(e.src, "DCIM/101/IMG_0004.CR3", "four", 1003)
	// An old file must really not be touched: make the copy different on target
	// to prove it is not rewritten.
	marker := filepath.Join(e.dst, e.destRel, "DCIM/IMG_0001.CR3")
	os.WriteFile(marker, []byte("one"), 0o644)
	before, _ := os.Stat(marker)

	e.hist.Recs = nil
	p, res = e.run(e.job())
	if p.NewFiles != 2 || p.KnownFiles != 2 || res.Copied != 2 {
		t.Fatalf("returning card plan=%+v res=%+v", p, res)
	}
	var copied []string
	for _, r := range e.hist.Recs {
		copied = append(copied, r.Rel)
	}
	sort.Strings(copied)
	if strings.Join(copied, ",") != "DCIM/101/IMG_0004.CR3,DCIM/IMG_0003.CR3" {
		t.Fatalf("copied %v", copied)
	}
	after, _ := os.Stat(marker)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("old file was rewritten")
	}
	// all four live in the SAME card folder: no second folder created
	if len(e.tree()) != 4 {
		t.Fatalf("tree %v", e.tree())
	}
	entries, _ := os.ReadDir(filepath.Join(e.dst, "Smith/Wedding/Alex"))
	if len(entries) != 1 {
		t.Fatalf("a new card folder was created: %v", entries)
	}
}

func TestNeverOverwritesDifferentContent(t *testing.T) {
	e := newEnv(t)
	// pre-existing file on the target with same name but different content
	e.write(filepath.Join(e.dst, e.destRel), "DCIM/IMG_0001.CR3", "OLD-SHOT", 5)
	e.write(e.src, "DCIM/IMG_0001.CR3", "NEW-SHOT", 6) // same size, different bytes
	_, res := e.run(e.job())
	if res.Copied != 1 || res.Renamed != 1 {
		t.Fatalf("res %+v", res)
	}
	old, _ := os.ReadFile(filepath.Join(e.dst, e.destRel, "DCIM/IMG_0001.CR3"))
	if string(old) != "OLD-SHOT" {
		t.Fatalf("existing file was overwritten: %q", old)
	}
	nu, err := os.ReadFile(filepath.Join(e.dst, e.destRel, "DCIM/IMG_0001_1.CR3"))
	if err != nil || string(nu) != "NEW-SHOT" {
		t.Fatalf("renamed copy missing: %v %q", err, nu)
	}
}

func TestIdenticalExistingFileIsNotCopiedAgain(t *testing.T) {
	e := newEnv(t)
	e.write(filepath.Join(e.dst, e.destRel), "DCIM/IMG_0001.CR3", "same", 5)
	e.write(e.src, "DCIM/IMG_0001.CR3", "same", 6)
	_, res := e.run(e.job())
	if res.Identical != 1 || res.Copied != 0 {
		t.Fatalf("res %+v", res)
	}
	if len(e.tree()) != 1 {
		t.Fatalf("tree %v", e.tree())
	}
	// and it is now remembered
	p, _ := BuildPlan(context.Background(), e.job())
	if p.NewFiles != 0 {
		t.Fatalf("identical file not remembered: %+v", p)
	}
}

func TestResumeFromVerifiedPartial(t *testing.T) {
	e := newEnv(t)
	content := strings.Repeat("0123456789", 50)
	e.write(e.src, "DCIM/BIG.MP4", content, 10)
	part := filepath.Join(e.dst, e.destRel, "DCIM/BIG.MP4"+PartSuffix)
	os.MkdirAll(filepath.Dir(part), 0o755)
	os.WriteFile(part, []byte(content[:123]), 0o644)

	_, res := e.run(e.job())
	if res.Copied != 1 {
		t.Fatalf("res %+v", res)
	}
	b, _ := os.ReadFile(filepath.Join(e.dst, e.destRel, "DCIM/BIG.MP4"))
	if string(b) != content {
		t.Fatal("resumed content wrong")
	}
	if e.hist.Recs[0].Resumed != 123 {
		t.Fatalf("resume offset not logged: %+v", e.hist.Recs[0])
	}
	if e.hist.Recs[0].SHA256 != sum(content) {
		t.Fatal("checksum must cover the whole file, including the resumed prefix")
	}
}

func TestCorruptPartialIsRestartedNotTrusted(t *testing.T) {
	e := newEnv(t)
	content := strings.Repeat("abcdefghij", 30)
	e.write(e.src, "A.MOV", content, 10)
	part := filepath.Join(e.dst, e.destRel, "A.MOV"+PartSuffix)
	os.MkdirAll(filepath.Dir(part), 0o755)
	os.WriteFile(part, []byte("XXXX"+content[4:100]), 0o644) // bad prefix
	_, res := e.run(e.job())
	b, _ := os.ReadFile(filepath.Join(e.dst, e.destRel, "A.MOV"))
	if res.Copied != 1 || string(b) != content {
		t.Fatalf("res=%+v content ok=%v", res, string(b) == content)
	}
}

func TestCancelThenResume(t *testing.T) {
	e := newEnv(t)
	big := strings.Repeat("z", 4000)
	e.write(e.src, "a.bin", big, 1)
	e.write(e.src, "b.bin", "second", 2)
	j := e.job()
	j.ReportEvery = time.Nanosecond
	ctx, cancel := context.WithCancel(context.Background())
	plan, _ := BuildPlan(ctx, j)
	n := 0
	res, err := Run(ctx, j, plan, func(p Progress) {
		n++
		if p.BytesDone > 1000 {
			cancel()
		}
	})
	if err != nil || !res.Cancelled {
		t.Fatalf("expected cancelled run: %+v %v", res, err)
	}
	// nothing half-written masquerades as a finished file
	for _, f := range e.tree() {
		if !strings.HasSuffix(f, PartSuffix) {
			t.Fatalf("unexpected finished file after cancel: %s", f)
		}
	}
	// card is not marked copied for the unfinished files
	p2, res2 := e.run(e.job())
	if p2.NewFiles != 2 || res2.Copied != 2 || res2.Failed != 0 {
		t.Fatalf("resume plan=%+v res=%+v", p2, res2)
	}
	b, _ := os.ReadFile(filepath.Join(e.dst, e.destRel, "a.bin"))
	if string(b) != big {
		t.Fatal("content after resume wrong")
	}
}

func TestNotEnoughSpaceFailsBeforeCopying(t *testing.T) {
	e := newEnv(t)
	e.write(e.src, "a.bin", strings.Repeat("q", 1000), 1)
	j := e.job()
	j.FreeBytes = func(string) (uint64, error) { return 10, nil }
	p, _ := BuildPlan(context.Background(), j)
	_, err := Run(context.Background(), j, p, nil)
	if !errors.Is(err, ErrNoSpace) {
		t.Fatalf("want ErrNoSpace, got %v", err)
	}
	if len(e.tree()) != 0 {
		t.Fatal("must not start copying")
	}
}

func TestUnreadableSourceFileFailsOnlyThatFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	e := newEnv(t)
	e.write(e.src, "ok.jpg", "fine", 1)
	e.write(e.src, "bad.jpg", "secret", 2)
	os.Chmod(filepath.Join(e.src, "bad.jpg"), 0)
	_, res := e.run(e.job())
	if res.Copied != 1 || res.Failed != 1 {
		t.Fatalf("res %+v", res)
	}
}

func TestDestinationValidation(t *testing.T) {
	e := newEnv(t)
	for _, bad := range []string{"", "../x", "a/../b", "a//b", "."} {
		e.destRel = bad
		j := e.job()
		_, err := Run(context.Background(), j, &Plan{}, nil)
		if err == nil {
			t.Fatalf("destination %q must be rejected", bad)
		}
	}
}

func TestSourceIsNeverModified(t *testing.T) {
	e := newEnv(t)
	e.write(e.src, "x.jpg", "data", 1)
	before, _ := os.ReadFile(filepath.Join(e.src, "x.jpg"))
	e.run(e.job())
	after, _ := os.ReadFile(filepath.Join(e.src, "x.jpg"))
	if string(before) != string(after) {
		t.Fatal("source modified")
	}
	if _, err := os.Stat(filepath.Join(e.src, "x.jpg")); err != nil {
		t.Fatal("source file gone")
	}
}

func TestMeter(t *testing.T) {
	now := time.Unix(0, 0)
	m := NewMeter(4*time.Second, func() time.Time { return now })
	m.Add(0)
	now = now.Add(2 * time.Second)
	m.Add(200_000_000)
	if r := m.Rate(); r < 99e6 || r > 101e6 {
		t.Fatalf("rate %v", r)
	}
	if eta := m.ETA(400_000_000); eta < 3.9 || eta > 4.1 {
		t.Fatalf("eta %v", eta)
	}
	now = now.Add(10 * time.Second) // stall
	if m.Rate() > 20e6 {
		t.Fatalf("rate should decay when stalled: %v", m.Rate())
	}
}
