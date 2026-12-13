// Package registry remembers which memory cards have been backed up to the
// current target drive, and which of their files were already copied.
//
// The registry lives ON the target drive (<target>/.backupbox/registry.json),
// so "this card was already copied to THIS drive" travels with the drive.
//
// A card is recognised by, in order:
//  1. the ID file stored on the card (.backupbox-id)
//  2. the filesystem UUID (+ label as a weak hint, never alone)
//
// Nothing here ever writes to the card; writing the ID file is done by the
// caller (see WriteCardID) only when the card is mounted read-write.
package registry

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// IDFileName is the identity file placed at the card's root.
const IDFileName = ".backupbox-id"

// CardIDFile is the JSON stored on the card.
type CardIDFile struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
}

// FileKey identifies a source file as it was when copied.
type FileKey struct {
	Rel   string
	Size  int64
	MTime int64 // unix seconds
}

// CopiedFile is the registry's memory of a copied file.
type CopiedFile struct {
	Size   int64  `json:"size"`
	MTime  int64  `json:"mtime"`
	Dest   string `json:"dest"` // relative to target root
	SHA256 string `json:"sha256"`
}

// Card is one known card.
type Card struct {
	ID        string                `json:"id"`
	FSUUIDs   []string              `json:"fs_uuids,omitempty"`
	Label     string                `json:"label,omitempty"`
	Name      string                `json:"name"`    // folder name used for the card, e.g. A001
	Project   string                `json:"project"` // last project dir (client/event/crew)
	FirstSeen time.Time             `json:"first_seen"`
	LastSeen  time.Time             `json:"last_seen"`
	Backups   int                   `json:"backups"`
	Files     map[string]CopiedFile `json:"files"` // key: rel path
}

// Identity is what the caller knows about a mounted card.
type Identity struct {
	IDFileID string // from the card's ID file, "" if absent
	FSUUID   string // filesystem UUID, "" if unknown
	Label    string
}

// Registry is safe for concurrent use.
type Registry struct {
	mu    sync.Mutex
	path  string
	cards map[string]*Card
	seq   int
}

type diskFormat struct {
	Version int              `json:"version"`
	Seq     int              `json:"seq"`
	Cards   map[string]*Card `json:"cards"`
}

// Open loads (or creates empty) the registry at path.
func Open(path string) (*Registry, error) {
	r := &Registry{path: path, cards: map[string]*Card{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	var d diskFormat
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("registry %s is corrupt: %w", path, err)
	}
	if d.Cards != nil {
		r.cards = d.Cards
	}
	r.seq = d.Seq
	for _, c := range r.cards {
		if c.Files == nil {
			c.Files = map[string]CopiedFile{}
		}
	}
	return r, nil
}

// NewCardID returns a fresh random card id.
func NewCardID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand failing is unrecoverable
	}
	return hex.EncodeToString(b[:])
}

// Lookup finds a card by identity without creating anything.
func (r *Registry) Lookup(id Identity) (*Card, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.lookupLocked(id)
	if c == nil {
		return nil, false
	}
	return clone(c), true
}

func (r *Registry) lookupLocked(id Identity) *Card {
	if id.IDFileID != "" {
		if c, ok := r.cards[id.IDFileID]; ok {
			return c
		}
	}
	if id.FSUUID != "" {
		for _, c := range r.cards {
			for _, u := range c.FSUUIDs {
				if u == id.FSUUID {
					return c
				}
			}
		}
	}
	return nil
}

// Resolve returns the card for this identity, creating a new entry when the
// card is unknown. created reports whether it is new. The returned card is a
// copy; use the Record* methods to change state.
func (r *Registry) Resolve(id Identity, now time.Time) (card *Card, created bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := r.lookupLocked(id); c != nil {
		// learn any identity facet we did not know yet
		if id.FSUUID != "" && !contains(c.FSUUIDs, id.FSUUID) {
			c.FSUUIDs = append(c.FSUUIDs, id.FSUUID)
		}
		if id.Label != "" {
			c.Label = id.Label
		}
		c.LastSeen = now
		if err := r.saveLocked(); err != nil {
			return nil, false, err
		}
		return clone(c), false, nil
	}
	cid := id.IDFileID
	if cid == "" {
		cid = NewCardID()
	}
	r.seq++
	c := &Card{
		ID: cid, Label: id.Label, Name: fmt.Sprintf("Card-%03d", r.seq),
		FirstSeen: now, LastSeen: now, Files: map[string]CopiedFile{},
	}
	if id.FSUUID != "" {
		c.FSUUIDs = []string{id.FSUUID}
	}
	r.cards[c.ID] = c
	if err := r.saveLocked(); err != nil {
		return nil, false, err
	}
	return clone(c), true, nil
}

// PeekName returns the default name the next new card would get.
func (r *Registry) PeekName() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return fmt.Sprintf("Card-%03d", r.seq+1)
}

// SetNaming stores the card folder name and the project used last.
func (r *Registry) SetNaming(cardID, name, project string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.cards[cardID]
	if !ok {
		return fmt.Errorf("unknown card %s", cardID)
	}
	if name != "" {
		c.Name = name
	}
	c.Project = project
	return r.saveLocked()
}

// WasCopied reports whether this exact file version was already copied.
func (r *Registry) WasCopied(cardID string, k FileKey) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.cards[cardID]
	if !ok {
		return false
	}
	f, ok := c.Files[k.Rel]
	return ok && f.Size == k.Size && f.MTime == k.MTime
}

// RecordFile remembers a copied file. Call Flush to persist (batched).
func (r *Registry) RecordFile(cardID string, k FileKey, dest, sha string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.cards[cardID]; ok {
		c.Files[k.Rel] = CopiedFile{Size: k.Size, MTime: k.MTime, Dest: dest, SHA256: sha}
	}
}

// FinishBackup bumps counters and persists.
func (r *Registry) FinishBackup(cardID string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.cards[cardID]; ok {
		c.Backups++
		c.LastSeen = now
	}
	return r.saveLocked()
}

// Flush persists the registry.
func (r *Registry) Flush() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.saveLocked()
}

// List returns copies of all cards.
func (r *Registry) List() []Card {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Card, 0, len(r.cards))
	for _, c := range r.cards {
		cc := clone(c)
		cc.Files = nil // keep listings small
		out = append(out, *cc)
	}
	return out
}

func (r *Registry) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(diskFormat{Version: 1, Seq: r.seq, Cards: r.cards}, "", " ")
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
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
	return os.Rename(tmp, r.path)
}

// ReadCardID reads the ID file from a mounted card root ("" if none/invalid).
func ReadCardID(cardRoot string) string {
	b, err := os.ReadFile(filepath.Join(cardRoot, IDFileName))
	if err != nil {
		return ""
	}
	var f CardIDFile
	if json.Unmarshal(b, &f) != nil || len(f.ID) < 8 || len(f.ID) > 64 {
		return ""
	}
	return f.ID
}

// WriteCardID writes the ID file to a card that is mounted read-write.
func WriteCardID(cardRoot, id string, now time.Time) error {
	b, _ := json.Marshal(CardIDFile{ID: id, Created: now.UTC()})
	return os.WriteFile(filepath.Join(cardRoot, IDFileName), b, 0o644)
}

func clone(c *Card) *Card {
	cc := *c
	cc.FSUUIDs = append([]string(nil), c.FSUUIDs...)
	cc.Files = make(map[string]CopiedFile, len(c.Files))
	for k, v := range c.Files {
		cc.Files[k] = v
	}
	return &cc
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
