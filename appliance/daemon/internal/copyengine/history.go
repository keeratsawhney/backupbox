package copyengine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Record is one line of the history file (JSON Lines).
type Record struct {
	Time     time.Time `json:"time"`
	JobID    string    `json:"job"`
	CardID   string    `json:"card"`
	CardName string    `json:"card_name,omitempty"`
	Rel      string    `json:"rel"`
	Dest     string    `json:"dest,omitempty"` // relative to target root
	Size     int64     `json:"size"`
	SHA256   string    `json:"sha256,omitempty"`
	Status   string    `json:"status"` // copied | identical | failed
	Resumed  int64     `json:"resumed_from,omitempty"`
	Renamed  bool      `json:"renamed,omitempty"` // dest name differs: collision
	Error    string    `json:"error,omitempty"`
}

// HistoryWriter receives one record per processed file.
type HistoryWriter interface {
	Write(Record) error
	Sync() error
}

// FileHistory appends JSON lines to a file on the target drive.
type FileHistory struct {
	mu sync.Mutex
	f  *os.File
}

// OpenHistory opens (creating) an append-only history file.
func OpenHistory(path string) (*FileHistory, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return &FileHistory{f: f}, nil
}

func (h *FileHistory) Write(r Record) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err = h.f.Write(append(b, '\n'))
	return err
}

func (h *FileHistory) Sync() error { h.mu.Lock(); defer h.mu.Unlock(); return h.f.Sync() }
func (h *FileHistory) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.f.Sync()
	return h.f.Close()
}

// MemHistory keeps records in memory (tests).
type MemHistory struct {
	mu   sync.Mutex
	Recs []Record
}

func (m *MemHistory) Write(r Record) error {
	m.mu.Lock()
	m.Recs = append(m.Recs, r)
	m.mu.Unlock()
	return nil
}
func (m *MemHistory) Sync() error { return nil }
