package media

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Folder pretends that sub folders of a directory are devices: <root>/cards/<name> are cards,
// <root>/backup is the backup drive, <root>/mirror (optional) a second drive, <root>/usb/<name> more drives. For development and
// tests on a machine without card readers.
type Folder struct{ Root string }

func (f Folder) List() ([]Device, error) {
	var out []Device
	add := func(dir, name string, kind Kind, removable bool) {
		uuid := strings.TrimSpace(readFile(filepath.Join(dir, ".bbx-uuid")))
		label := name
		id := uuid
		if id == "" {
			id = "folder-" + name
		}
		var size int64 = 64 << 30
		out = append(out, Device{ID: id, Dev: "folder:" + dir, Label: label, FSType: "folder", UUID: uuid, Kind: kind, Size: size, Removable: removable, Mount: dir})
	}
	if st, err := os.Stat(filepath.Join(f.Root, "backup")); err == nil && st.IsDir() {
		add(filepath.Join(f.Root, "backup"), "backup", KindBackup, false)
	}
	if st, err := os.Stat(filepath.Join(f.Root, "mirror")); err == nil && st.IsDir() {
		add(filepath.Join(f.Root, "mirror"), "mirror", KindDrive, false)
	}
	usb, _ := os.ReadDir(filepath.Join(f.Root, "usb")) // more drives
	for _, e := range usb {
		if e.IsDir() {
			add(filepath.Join(f.Root, "usb", e.Name()), e.Name(), KindDrive, false)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(f.Root, "cards"))
	names := []string{}
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, n := range names {
		add(filepath.Join(f.Root, "cards", n), n, KindCard, true)
	}
	return out, nil
}

func readFile(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}
