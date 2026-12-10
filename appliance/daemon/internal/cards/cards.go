// Package cards recognises memory cards and remembers them.
//
// A card has two identities: an ID file written to its root (".bbx-id", or the
// "<id>.lbbid" / "<id>.id" files of the old Backup Box, which are recognised
// so cards of the old box are still known) and the UUID of its file system.
// The registry maps both to the client / crew / card of earlier backups and to the
// folders those backups went to on a backup drive.
package cards

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// IDFile is the name of the ID file this system writes to a card.
const IDFile = ".bbx-id"

// MaxEarlierFolders bounds how many earlier folders are compared against.
const MaxEarlierFolders = 40

// Identity is what is known about a card that is in a reader right now.
type Identity struct {
	ID       string `json:"id"`        // key in the registry ("" if none could be determined)
	UUID     string `json:"uuid"`      // file system UUID ("" if unknown)
	Source   string `json:"source"`    // "bbx", "legacy", "uuid", "new"
	Writable bool   `json:"writable"`  // an ID file could be written
	LegacyID string `json:"legacy_id"` // ID from an old Backup Box file, if any
}

// Folder is one backup of a card on a backup drive.
type Folder struct {
	Folder string `json:"folder"` // relative to the backup drive root, slash separated
	Medium string `json:"medium"` // identifier of the backup drive (its file system UUID)
	Time   int64  `json:"time"`
	Event  string `json:"event,omitempty"`
}

// Entry is a known card.
type Entry struct {
	UUID    string   `json:"uuid,omitempty"`
	Name    string   `json:"name,omitempty"`
	Client  string   `json:"client,omitempty"`
	Event   string   `json:"event,omitempty"`
	Crew    string   `json:"crew,omitempty"`
	Card    string   `json:"card,omitempty"`
	Last    int64    `json:"last,omitempty"`
	Folders []Folder `json:"folders"`
}

// Registry is the store of known cards. Safe for concurrent use.
type Registry struct {
	mu    sync.Mutex
	path  string
	Cards map[string]*Entry `json:"cards"`
}

// Open loads the registry at path (an empty one if the file does not exist or is damaged).
func Open(path string) *Registry {
	r := &Registry{path: path, Cards: map[string]*Entry{}}
	b, err := os.ReadFile(path)
	if err != nil {
		return r
	}
	var raw struct {
		Cards map[string]*Entry `json:"cards"`
	}
	if json.Unmarshal(b, &raw) == nil && raw.Cards != nil {
		r.Cards = raw.Cards
	}
	return r
}

func (r *Registry) saveLocked() error {
	if r.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(struct {
		Cards map[string]*Entry `json:"cards"`
	}{r.Cards}, "", " ")
	if err != nil {
		return err
	}
	return atomicWrite(r.path, b, 0o644)
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Lookup reads the identity of a mounted card without changing anything. Source is "" when the
// card has no ID file yet.
func Lookup(mount, fsUUID string) Identity {
	id := Identity{UUID: fsUUID}
	if b, err := os.ReadFile(filepath.Join(mount, IDFile)); err == nil {
		if v := sanitizeID(string(b)); v != "" {
			id.ID, id.Source, id.Writable = v, "bbx", true
			return id
		}
	}
	// legacy IDs of the old Backup Box: "<id>.lbbid" and "<id>.id" files; the newest (sorted last) wins
	var legacy []string
	for _, ext := range []string{"lbbid", "id"} {
		m, _ := filepath.Glob(filepath.Join(mount, "*."+ext))
		for _, p := range m {
			base := strings.TrimSuffix(filepath.Base(p), "."+ext)
			if v := sanitizeID(base); v != "" && !strings.HasPrefix(base, ".") {
				legacy = append(legacy, v)
			}
		}
	}
	if len(legacy) > 0 {
		sort.Strings(legacy)
		id.LegacyID = legacy[len(legacy)-1]
		id.ID, id.Source = id.LegacyID, "legacy"
	}
	return id
}

// Create gives a card without ID file a new one (an ID file on the card). When the card cannot be
// written (locked, read-only) the file system UUID is the ID: it stays the same until the card is formatted.
func Create(mount, fsUUID string) Identity {
	id := Identity{UUID: fsUUID}
	nid := "bbx-" + randHex(8)
	if err := os.WriteFile(filepath.Join(mount, IDFile), []byte(nid+"\n"), 0o644); err == nil {
		id.ID, id.Source, id.Writable = nid, "bbx", true
		return id
	}
	if fsUUID != "" {
		id.ID, id.Source = "card_"+sanitizeID(fsUUID), "uuid"
		return id
	}
	id.Source = "new"
	return id
}

// Identify is Lookup followed by Create when the card has no ID yet. Never modifies existing files.
func Identify(mount, fsUUID string) Identity {
	if id := Lookup(mount, fsUUID); id.Source != "" {
		return id
	}
	return Create(mount, fsUUID)
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func sanitizeID(s string) string {
	s = strings.TrimSpace(s)
	var sb strings.Builder
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
			sb.WriteRune(c)
		}
	}
	return sb.String()
}

// Find returns the registry key and entry for a card, by ID first, then by file system UUID.
func (r *Registry) Find(id Identity) (string, *Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.findLocked(id.ID, id.UUID)
}

func (r *Registry) findLocked(id, uuid string) (string, *Entry) {
	if id != "" {
		if e, ok := r.Cards[id]; ok {
			return id, e
		}
	}
	if uuid != "" {
		// deterministic: smallest key wins
		keys := make([]string, 0, len(r.Cards))
		for k := range r.Cards {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if r.Cards[k].UUID == uuid {
				return k, r.Cards[k]
			}
		}
	}
	return "", nil
}

// Project is the client / event / crew / card a backup goes to.
type Project struct {
	Client, Event, Crew, Card string
}

// Record remembers that the backup of this card went to folder on medium.
func (r *Registry) Record(id Identity, name, medium, folder string, p Project) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key, e := r.findLocked(id.ID, id.UUID)
	if key == "" {
		key = id.ID
		if key == "" {
			key = "card_" + id.UUID
		}
		if key == "card_" {
			return errors.New("card has no identity")
		}
	}
	if e == nil {
		e = &Entry{}
	}
	if id.UUID != "" {
		e.UUID = id.UUID
	}
	if name != "" {
		e.Name = name
	}
	e.Last = time.Now().Unix()
	for _, kv := range []struct {
		dst *string
		v   string
	}{{&e.Client, p.Client}, {&e.Event, p.Event}, {&e.Crew, p.Crew}, {&e.Card, p.Card}} {
		if kv.v != "" {
			*kv.dst = kv.v
		}
	}
	folder = strings.Trim(filepath.ToSlash(folder), "/")
	kept := e.Folders[:0:0]
	for _, f := range e.Folders {
		if !(f.Folder == folder && f.Medium == medium) {
			kept = append(kept, f)
		}
	}
	kept = append(kept, Folder{Folder: folder, Medium: medium, Time: time.Now().Unix(), Event: p.Event})
	if len(kept) > MaxEarlierFolders {
		kept = kept[len(kept)-MaxEarlierFolders:]
	}
	e.Folders = kept
	r.Cards[key] = e
	return r.saveLocked()
}

// EarlierFolders lists the folders (absolute) of earlier backups of the card on the same backup
// drive that still exist, newest first, without the folder of the current backup.
// Folders recorded by the old Backup Box (medium "target_*") match any backup drive.
func EarlierFolders(e *Entry, medium, root, current string) []string {
	if e == nil {
		return nil
	}
	fs := append([]Folder(nil), e.Folders...)
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].Time > fs[j].Time })
	current = strings.Trim(filepath.ToSlash(current), "/")
	var out []string
	seen := map[string]bool{}
	for _, f := range fs {
		if f.Medium != medium && !strings.HasPrefix(f.Medium, "target_") {
			continue
		}
		rel := strings.Trim(filepath.ToSlash(f.Folder), "/")
		if rel == "" || rel == current || strings.Contains(rel, "..") {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if st, err := os.Stat(abs); err == nil && st.IsDir() && !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	return out
}

// ImportLegacy merges a cards.json written by the old Backup Box. Existing entries win.
// Returns the number of cards added.
func (r *Registry) ImportLegacy(path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var raw struct {
		Cards map[string]*Entry `json:"cards"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for k, e := range raw.Cards {
		if e == nil {
			continue
		}
		if _, ok := r.Cards[k]; ok {
			continue
		}
		if e.Folders == nil {
			e.Folders = []Folder{}
		}
		r.Cards[k] = e
		n++
	}
	return n, r.saveLocked()
}

// Count is the number of known cards.
func (r *Registry) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.Cards)
}
