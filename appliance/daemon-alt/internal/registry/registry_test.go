package registry

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var t0 = time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

func open(t *testing.T) (*Registry, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), ".backupbox", "registry.json")
	r, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	return r, p
}

func TestNewCardThenRecognisedByIDFile(t *testing.T) {
	r, _ := open(t)
	c, created, err := r.Resolve(Identity{IDFileID: "aaaaaaaaaaaa", FSUUID: "1234-ABCD"}, t0)
	if err != nil || !created {
		t.Fatalf("want new card, got created=%v err=%v", created, err)
	}
	if c.ID != "aaaaaaaaaaaa" {
		t.Fatalf("id file id must be adopted, got %q", c.ID)
	}
	// Returns with a different filesystem UUID (e.g. reformatted but ID file kept)
	c2, created, _ := r.Resolve(Identity{IDFileID: "aaaaaaaaaaaa", FSUUID: "FFFF-0000"}, t0.Add(time.Hour))
	if created || c2.ID != c.ID {
		t.Fatalf("expected same card via ID file")
	}
	if len(c2.FSUUIDs) != 2 {
		t.Fatalf("new uuid should be learned: %v", c2.FSUUIDs)
	}
}

func TestRecognisedByUUIDWhenNoIDFile(t *testing.T) {
	r, _ := open(t)
	c, _, _ := r.Resolve(Identity{FSUUID: "1234-ABCD"}, t0)
	c2, created, _ := r.Resolve(Identity{FSUUID: "1234-ABCD"}, t0)
	if created || c2.ID != c.ID {
		t.Fatalf("same UUID must be the same card")
	}
	// label alone is never an identity
	_, created, _ = r.Resolve(Identity{Label: "EOS_DIGITAL"}, t0)
	if !created {
		t.Fatalf("label alone must not match")
	}
	c3, created, _ := r.Resolve(Identity{FSUUID: "9999-9999", Label: "EOS_DIGITAL"}, t0)
	if !created || c3.ID == c.ID {
		t.Fatalf("different UUID without ID file is a different card")
	}
}

func TestPersistenceAndFileMemory(t *testing.T) {
	r, p := open(t)
	c, _, _ := r.Resolve(Identity{FSUUID: "U1"}, t0)
	k := FileKey{Rel: "DCIM/100/IMG_1.CR3", Size: 10, MTime: 100}
	if r.WasCopied(c.ID, k) {
		t.Fatal("not copied yet")
	}
	r.RecordFile(c.ID, k, "a/b/IMG_1.CR3", "sha")
	if err := r.FinishBackup(c.ID, t0); err != nil {
		t.Fatal(err)
	}
	r2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if !r2.WasCopied(c.ID, k) {
		t.Fatal("file memory lost after reload")
	}
	// changed size or mtime => not the same file version
	if r2.WasCopied(c.ID, FileKey{Rel: k.Rel, Size: 11, MTime: 100}) || r2.WasCopied(c.ID, FileKey{Rel: k.Rel, Size: 10, MTime: 101}) {
		t.Fatal("changed file must count as new")
	}
	got, ok := r2.Lookup(Identity{FSUUID: "U1"})
	if !ok || got.Backups != 1 {
		t.Fatalf("lookup after reload: %+v ok=%v", got, ok)
	}
}

func TestCardNamesAreSequentialAndEditable(t *testing.T) {
	r, _ := open(t)
	a, _, _ := r.Resolve(Identity{FSUUID: "A"}, t0)
	b, _, _ := r.Resolve(Identity{FSUUID: "B"}, t0)
	if a.Name != "Card-001" || b.Name != "Card-002" {
		t.Fatalf("names: %s %s", a.Name, b.Name)
	}
	if err := r.SetNaming(a.ID, "A001", "Smith/Wedding/Alex"); err != nil {
		t.Fatal(err)
	}
	a2, _ := r.Lookup(Identity{FSUUID: "A"})
	if a2.Name != "A001" || a2.Project != "Smith/Wedding/Alex" {
		t.Fatalf("naming not stored: %+v", a2)
	}
}

func TestCardIDFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if ReadCardID(dir) != "" {
		t.Fatal("no id file yet")
	}
	id := NewCardID()
	if err := WriteCardID(dir, id, t0); err != nil {
		t.Fatal(err)
	}
	if ReadCardID(dir) != id {
		t.Fatal("id mismatch")
	}
	os.WriteFile(filepath.Join(dir, IDFileName), []byte("garbage"), 0o644)
	if ReadCardID(dir) != "" {
		t.Fatal("garbage id file must be ignored")
	}
}

func TestCorruptRegistryIsAnError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.json")
	os.WriteFile(p, []byte("{nope"), 0o644)
	if _, err := Open(p); err == nil {
		t.Fatal("corrupt registry must not silently reset (would trigger full recopy)")
	}
}
