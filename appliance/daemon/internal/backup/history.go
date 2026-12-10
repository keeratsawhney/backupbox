package backup

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Record is one line of the backup history.
type Record struct {
	Time     int64  `json:"time"`
	Client   string `json:"client"`
	Event    string `json:"event"`
	Crew     string `json:"crew"`
	Card     string `json:"card"`
	Folder   string `json:"folder"`
	Medium   string `json:"medium"`
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
	New      int    `json:"new"`
	Already  int    `json:"already"`
	Missing  int    `json:"missing"`
	Complete bool   `json:"complete"`
	Full     bool   `json:"full"`
	Seconds  int    `json:"seconds"`
}

// History is the append-only backup history (JSON lines).
type History struct {
	mu   sync.Mutex
	path string
}

// OpenHistory returns the history stored at path.
func OpenHistory(path string) *History { return &History{path: path} }

// Append adds a record.
func (h *History) Append(r Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(h.path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(h.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, _ := json.Marshal(r)
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// All returns every record, oldest first (damaged lines are skipped).
func (h *History) All() []Record {
	h.mu.Lock()
	defer h.mu.Unlock()
	f, err := os.Open(h.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) == nil && r.Time > 0 {
			out = append(out, r)
		}
	}
	return out
}

// Last returns the newest record.
func (h *History) Last() (Record, bool) {
	all := h.All()
	if len(all) == 0 {
		return Record{}, false
	}
	return all[len(all)-1], true
}

// CardsLeft estimates how many more cards fit into free bytes, from the average size of the
// last full, complete backups (backups that left files out because they were backed up before
// say nothing about how big a card is). Returns -1 when there is no history to go by.
func (h *History) CardsLeft(free int64) int {
	all := h.All()
	var sum int64
	n := 0
	for i := len(all) - 1; i >= 0 && n < 10; i-- {
		if all[i].Full && all[i].Complete && all[i].Bytes > 0 {
			sum += all[i].Bytes
			n++
		}
	}
	if n == 0 {
		return -1
	}
	avg := sum / int64(n)
	if free <= 0 {
		return 0
	}
	return int(free / avg)
}
