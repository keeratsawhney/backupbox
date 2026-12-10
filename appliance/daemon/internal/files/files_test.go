package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListSortsAndHides(t *testing.T) {
	r := t.TempDir()
	os.MkdirAll(filepath.Join(r, "b-dir"), 0o755)
	os.MkdirAll(filepath.Join(r, ".backupbox"), 0o755)
	os.WriteFile(filepath.Join(r, "a.jpg"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(r, "c.jpg.bbx-part"), []byte("x"), 0o644)
	es, err := List(r, "/")
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 2 || es[0].Name != "b-dir" || !es[0].Dir || es[1].Name != "a.jpg" {
		t.Fatalf("%+v", es)
	}
}

func TestSafeJoinBlocksTraversalAndSymlinks(t *testing.T) {
	r := t.TempDir()
	out := t.TempDir()
	os.WriteFile(filepath.Join(out, "secret"), []byte("s"), 0o644)
	os.Symlink(out, filepath.Join(r, "link"))
	os.MkdirAll(filepath.Join(r, "ok"), 0o755)

	if p, err := SafeJoin(r, "../../etc/passwd"); err != nil || !filepath.HasPrefix(p, r) {
		t.Fatalf("traversal must be confined to root, got %q %v", p, err)
	}
	if _, err := SafeJoin(r, "link/secret"); err != ErrOutside {
		t.Fatalf("symlink escape not blocked: %v", err)
	}
	if _, err := SafeJoin(r, "link"); err != ErrOutside {
		t.Fatalf("symlink dir escape not blocked: %v", err)
	}
	if _, err := SafeJoin(r, "ok/new/file"); err != nil {
		t.Fatalf("non-existing path inside root must be fine: %v", err)
	}
}
