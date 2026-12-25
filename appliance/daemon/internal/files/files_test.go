package files

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mk(t *testing.T, root, rel string, size int, mt time.Time) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, make([]byte, size), 0o644)
	os.Chtimes(p, mt, mt)
}

var base = time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

func TestJailRefusesEscapes(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	os.Symlink(outside, filepath.Join(root, "link"))
	for _, rel := range []string{"../etc", "a/../../etc", "link/secret", "/../.."} {
		abs, err := Jail(root, rel)
		if rel == "../etc" || rel == "a/../../etc" || rel == "/../.." {
			// cleaned into the root, never outside
			if err != nil || !strings.HasPrefix(abs, root) {
				t.Errorf("%s -> %s %v", rel, abs, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("symlink escape %q allowed: %s", rel, abs)
		}
	}
}

func TestListSortHideAndPaging(t *testing.T) {
	root := t.TempDir()
	mk(t, root, "IMG_10.JPG", 10, base)
	mk(t, root, "IMG_2.JPG", 300, base.Add(time.Hour))
	mk(t, root, "IMG_1.JPG", 20, base.Add(2*time.Hour))
	mk(t, root, ".hidden", 1, base)
	mk(t, root, "tims/x.jpg", 1, base)
	mk(t, root, "Sub/a.txt", 1, base)
	mk(t, root, "x.bbx-part", 1, base)
	os.MkdirAll(filepath.Join(root, "_replaced"), 0o755)
	l, err := List(root, "", ListOpts{})
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "Sub,_replaced,IMG_1.JPG,IMG_2.JPG,IMG_10.JPG" {
		t.Fatalf("natural sort, folders first, hidden gone: %v", names)
	}
	if !l.Entries[1].System {
		t.Fatal("_replaced is a system folder")
	}
	l, _ = List(root, "", ListOpts{Sort: "size", Desc: true})
	if l.Entries[2].Name != "IMG_2.JPG" {
		t.Fatalf("size sort: %+v", l.Entries)
	}
	l, _ = List(root, "", ListOpts{Sort: "date", Desc: true})
	if l.Entries[2].Name != "IMG_1.JPG" {
		t.Fatalf("date sort: %+v", l.Entries)
	}
	l, _ = List(root, "", ListOpts{Offset: 3, Limit: 1})
	if l.Total != 5 || len(l.Entries) != 1 || l.Entries[0].Name != "IMG_2.JPG" {
		t.Fatalf("%+v", l)
	}
}

func TestFindJumpsToMatch(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 50; i++ {
		mk(t, root, "P"+strings.Repeat("0", 2)+string(rune('A'+i%26))+string(rune('a'+i/26))+".jpg", 1, base)
	}
	mk(t, root, "wedding_cake.jpg", 1, base)
	l, _ := List(root, "", ListOpts{Find: "cake", Limit: 10})
	if len(l.Matches) != 1 || l.Entries[0].Name != "wedding_cake.jpg" {
		t.Fatalf("%+v", l)
	}
}

func TestNewTagOnPathToLatestBackup(t *testing.T) {
	root := t.TempDir()
	mk(t, root, "Acme/E1/Crew/Card 1/a.jpg", 1, base)
	mk(t, root, "Beta/E1/Crew/Card 1/a.jpg", 1, base)
	l, _ := List(root, "", ListOpts{NewPaths: []string{"Acme/E1/Crew/Card 1"}})
	if !l.Entries[0].New || l.Entries[1].New {
		t.Fatalf("%+v", l.Entries)
	}
	l, _ = List(root, "Acme/E1/Crew", ListOpts{NewPaths: []string{"Acme/E1/Crew/Card 1"}})
	if !l.Entries[0].New {
		t.Fatal("card folder should carry NEW")
	}
}

func TestFolderSizeCountsAndCaches(t *testing.T) {
	root := t.TempDir()
	mk(t, root, "A/1.jpg", 1000, base)
	mk(t, root, "A/B/2.jpg", 2000, base)
	mk(t, root, "A/.hidden", 99999, base)
	mk(t, root, "A/tims/t.jpg", 99999, base)
	s := NewSizer()
	r := s.Size(context.Background(), filepath.Join(root, "A"), false)
	if r.Bytes != 3000 || r.Files != 2 || r.Folders != 1 || r.Free <= 0 || r.Partial {
		t.Fatalf("%+v", r)
	}
	mk(t, root, "A/3.jpg", 5000, base)
	if s.Size(context.Background(), filepath.Join(root, "A"), false).Bytes != 3000 {
		t.Fatal("cached value expected")
	}
	if s.Size(context.Background(), filepath.Join(root, "A"), true).Bytes != 8000 {
		t.Fatal("refresh must count again")
	}
}

func TestFolderSizeTimeLimitReportsPartial(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 200; i++ {
		mk(t, root, "A/f"+string(rune('a'+i%26))+string(rune('a'+i/26))+".jpg", 1, base)
	}
	s := NewSizer()
	s.Limit = time.Nanosecond
	if !s.Size(context.Background(), filepath.Join(root, "A"), true).Partial {
		t.Fatal("expected partial")
	}
}

func TestRenameMkdirRules(t *testing.T) {
	root := t.TempDir()
	mk(t, root, "a.jpg", 1, base)
	mk(t, root, "b.jpg", 1, base)
	if Rename(root, "a.jpg", "b.jpg") == nil {
		t.Fatal("rename must not replace a file")
	}
	if Rename(root, "a.jpg", "../x") == nil || Rename(root, "a.jpg", "") == nil {
		t.Fatal("bad names")
	}
	if err := Rename(root, "a.jpg", "c.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := Mkdir(root, "", "New Folder"); err != nil {
		t.Fatal(err)
	}
	if Mkdir(root, "", "a/b") == nil {
		t.Fatal("slash in name")
	}
	if Rename(root, "", "x") == nil {
		t.Fatal("drive root")
	}
}

func TestDeleteReportsAndNeverFollowsLinks(t *testing.T) {
	root := t.TempDir()
	keep := t.TempDir()
	mk(t, keep, "precious.jpg", 10, base)
	mk(t, root, "D/a.jpg", 100, base)
	mk(t, root, "D/sub/b.jpg", 200, base)
	os.Symlink(keep, filepath.Join(root, "D", "sub", "link"))
	var last int
	res, err := Delete(context.Background(), root, []string{"D"}, func(d, tot int) { last = d })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "D")); err == nil {
		t.Fatal("folder still there")
	}
	if _, err := os.Stat(filepath.Join(keep, "precious.jpg")); err != nil {
		t.Fatal("the link target was deleted")
	}
	if res.Bytes != 300 || len(res.NotGone) != 0 || last == 0 {
		t.Fatalf("%+v", res)
	}
	if _, err := Delete(context.Background(), root, []string{""}, nil); err == nil {
		t.Fatal("deleting the whole drive must be refused")
	}
	if _, err := Delete(context.Background(), root, []string{"../x"}, nil); err != nil {
		// cleaned into the root: nothing to delete is fine
		t.Log(err)
	}
}

func TestCopyFilesAndFoldersVerifiedNeverOverwrites(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	mk(t, src, "Event/a.jpg", 100, base)
	mk(t, src, "Event/s/b.jpg", 200, base)
	mk(t, src, "single.jpg", 50, base)
	res, err := Copy(context.Background(), src, []string{"Event", "single.jpg"}, dst, "Copies/Here", nil)
	if err != nil || !res.Complete {
		t.Fatalf("%v %+v", err, res)
	}
	for _, p := range []string{"Copies/Here/Event/a.jpg", "Copies/Here/Event/s/b.jpg", "Copies/Here/single.jpg"} {
		if _, err := os.Stat(filepath.Join(dst, p)); err != nil {
			t.Errorf("missing %s", p)
		}
	}
	// a different single.jpg: older one is kept
	mk(t, src, "single.jpg", 77, base.Add(time.Hour))
	if _, err := Copy(context.Background(), src, []string{"single.jpg"}, dst, "Copies/Here", nil); err != nil {
		t.Fatal(err)
	}
	m, _ := filepath.Glob(filepath.Join(dst, "Copies/Here/_replaced/*/single.jpg"))
	if len(m) != 1 {
		t.Fatalf("old version not kept: %v", m)
	}
}

func TestCopyFolderIntoItselfRefused(t *testing.T) {
	root := t.TempDir()
	mk(t, root, "A/x.jpg", 1, base)
	if _, err := Copy(context.Background(), root, []string{"A"}, root, "A/sub", nil); err == nil {
		t.Fatal("copy into itself must be refused")
	}
}

func TestSystemFoldersSortLast(t *testing.T) {
	es := []Entry{{Name: "_reports", Dir: true, System: true}, {Name: "Card 2", Dir: true}, {Name: "Card 1", Dir: true}, {Name: "a.txt"}}
	sortEntries(es, "name", false)
	got := es[0].Name + "," + es[1].Name + "," + es[2].Name + "," + es[3].Name
	if got != "Card 1,Card 2,_reports,a.txt" {
		t.Fatal(got)
	}
	sortEntries(es, "date", true)
	if es[2].Name != "_reports" {
		t.Fatal("system folder moved up when sorting by date")
	}
}

func TestSortByType(t *testing.T) {
	d := t.TempDir()
	for _, n := range []string{"b.NEF", "a.mp4", "c.jpg", "a.nef", "d.JPG"} {
		os.WriteFile(filepath.Join(d, n), nil, 0o644)
	}
	os.MkdirAll(filepath.Join(d, "z.old"), 0o755)
	os.MkdirAll(filepath.Join(d, "y"), 0o755)
	l, err := List(d, "", ListOpts{Sort: "type"})
	got := ""
	for _, e := range l.Entries {
		got += e.Name + " "
	}
	if err != nil || got != "y z.old c.jpg d.JPG a.mp4 a.nef b.NEF " {
		t.Fatal(got, err)
	}
}

func TestMkdirNames(t *testing.T) {
	r := t.TempDir()
	if err := Mkdir(r, "", "Wedding Müller 12"); err != nil {
		t.Fatal(err)
	}
	if err := Mkdir(r, "Wedding Müller 12", "Crew A"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"", ".", "..", "a/b", `a\b`, "a:b", "a?", ".hidden", "end.", " a", "Wedding Müller 12"} {
		if Mkdir(r, "", n) == nil {
			t.Fatalf("%q was made", n)
		}
	}
	// a path that wants to leave the drive ends inside it
	_ = Mkdir(r, "../..", "x")
	if _, err := os.Stat(filepath.Join(r, "../../x")); err == nil {
		t.Fatal("made outside of the drive")
	}
}
