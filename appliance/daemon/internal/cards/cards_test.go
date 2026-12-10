package cards

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIdentifyNewCardWritesIDFileAndIsStable(t *testing.T) {
	card := t.TempDir()
	a := Identify(card, "ABCD-1234")
	if a.Source != "bbx" || a.ID == "" || !a.Writable {
		t.Fatalf("unexpected %+v", a)
	}
	b := Identify(card, "ABCD-1234")
	if a.ID != b.ID {
		t.Fatalf("id changed between inserts: %s vs %s", a.ID, b.ID)
	}
}

func TestIdentifyLegacyFiles(t *testing.T) {
	card := t.TempDir()
	os.WriteFile(filepath.Join(card, "lbb_20240101120000_55555.lbbid"), nil, 0o644)
	os.WriteFile(filepath.Join(card, "lbb_20230101120000_11111.id"), nil, 0o644)
	id := Identify(card, "U")
	if id.Source != "legacy" || id.ID != "lbb_20240101120000_55555" {
		t.Fatalf("legacy id not recognised: %+v", id)
	}
	if _, err := os.Stat(filepath.Join(card, IDFile)); err == nil {
		t.Fatal("must not write a new ID file next to a legacy one")
	}
}

func TestIdentifyReadOnlyCardFallsBackToUUID(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	card := t.TempDir()
	os.Chmod(card, 0o555)
	defer os.Chmod(card, 0o755)
	id := Identify(card, "AB12-CD34")
	if id.Source != "uuid" || id.ID != "card_AB12-CD34" {
		t.Fatalf("%+v", id)
	}
}

func TestReadOnlyViaMissingDirFallsBack(t *testing.T) {
	id := Identify(filepath.Join(t.TempDir(), "gone"), "U-1")
	if id.Source != "uuid" || id.ID != "card_U-1" {
		t.Fatalf("%+v", id)
	}
	id = Identify(filepath.Join(t.TempDir(), "gone"), "")
	if id.Source != "new" || id.ID != "" {
		t.Fatalf("%+v", id)
	}
}

func TestRegistryRoundTripAndFindByUUID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cards.json")
	r := Open(path)
	id := Identity{ID: "bbx-1", UUID: "UU-1"}
	if k, _ := r.Find(id); k != "" {
		t.Fatal("unknown card found")
	}
	if err := r.Record(id, "NIKON", "nvme-1", "Acme/Wedding/Crew A/Card 1", Project{"Acme", "Wedding", "Crew A", "Card 1"}); err != nil {
		t.Fatal(err)
	}
	r2 := Open(path)
	// ID file deleted but same file system: found through the UUID
	k, e := r2.Find(Identity{ID: "other", UUID: "UU-1"})
	if k != "bbx-1" || e == nil || e.Client != "Acme" || e.Crew != "Crew A" || e.Card != "Card 1" {
		t.Fatalf("not recognised: %q %+v", k, e)
	}
	// formatted in camera: no ID file, new UUID -> new card
	if k, _ := r2.Find(Identity{ID: "bbx-new", UUID: "UU-2"}); k != "" {
		t.Fatal("formatted card must count as new")
	}
}

func TestEarlierFolders(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "A/E1/C/Card 1"), 0o755)
	os.MkdirAll(filepath.Join(root, "A/E2/C/Card 1"), 0o755)
	e := &Entry{Folders: []Folder{
		{Folder: "A/E1/C/Card 1", Medium: "m", Time: 1},
		{Folder: "A/E2/C/Card 1", Medium: "m", Time: 2},
		{Folder: "A/E3/gone", Medium: "m", Time: 3},
		{Folder: "A/E1/C/Card 1", Medium: "other-drive", Time: 4},
		{Folder: "../evil", Medium: "m", Time: 5},
	}}
	got := EarlierFolders(e, "m", root, "A/E2/C/Card 1")
	if len(got) != 1 || got[0] != filepath.Join(root, "A/E1/C/Card 1") {
		t.Fatalf("%v", got)
	}
	// folders of the old box match any drive
	e.Folders = append(e.Folders, Folder{Folder: "A/E2/C/Card 1", Medium: "target_nvme", Time: 9})
	got = EarlierFolders(e, "m", root, "A/E1/C/Card 1")
	if len(got) != 1 || got[0] != filepath.Join(root, "A/E2/C/Card 1") {
		t.Fatalf("%v", got)
	}
}

func TestImportLegacyRegistry(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.json")
	os.WriteFile(old, []byte(`{"cards":{"lbb_1":{"uuid":"U9","client":"Photo Team","crew":"Crew","card":"Card 3","folders":[{"folder":"Photo Team/Crew/Card 3","medium":"target_nvme","time":100}]}}}`), 0o644)
	r := Open(filepath.Join(dir, "new.json"))
	n, err := r.ImportLegacy(old)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	k, e := r.Find(Identity{ID: "lbb_1"})
	if k == "" || e.Card != "Card 3" || len(e.Folders) != 1 {
		t.Fatalf("%v %+v", k, e)
	}
	if n, _ := r.ImportLegacy(old); n != 0 {
		t.Fatal("import must be idempotent")
	}
}
