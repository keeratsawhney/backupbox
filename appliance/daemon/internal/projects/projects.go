// Package projects keeps the lists of clients, events, crews and cards and builds backup folder paths.
// A name is only saved for the next time; folders are made by the backup when data is copied.
package projects

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store of names.
type Store struct {
	mu   sync.Mutex
	path string
	data data
}

type data struct {
	Clients []string            `json:"clients"` // newest first
	Events  map[string][]string `json:"events"`  // per client, newest first
	Crews   []string            `json:"crews"`
}

// Open loads the store.
func Open(path string) *Store {
	s := &Store{path: path, data: data{Events: map[string][]string{}}}
	if b, err := os.ReadFile(path); err == nil {
		var d data
		if json.Unmarshal(b, &d) == nil {
			if d.Events == nil {
				d.Events = map[string][]string{}
			}
			s.data = d
		}
	}
	return s
}

// Clean makes a name safe as a single folder name: no separators, no leading dots, trimmed.
func Clean(name string) string {
	var sb strings.Builder
	for _, r := range strings.TrimSpace(name) {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 32:
			sb.WriteRune(' ')
		default:
			sb.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(sb.String()), " ")
	out = strings.TrimLeft(out, ". ")
	if len(out) > 100 {
		out = strings.TrimSpace(out[:100])
	}
	return out
}

// Folder returns "client/event/crew/card" (slash separated) or an error when a part is missing.
func Folder(client, event, crew, card string) (string, error) {
	parts := []string{Clean(client), Clean(event), Clean(crew), Clean(card)}
	for _, p := range parts {
		if p == "" || p == ".." {
			return "", errors.New("client, event, crew and card are all needed")
		}
	}
	return strings.Join(parts, "/"), nil
}

func front(list []string, v string) []string {
	out := []string{v}
	for _, x := range list {
		if !strings.EqualFold(x, v) {
			out = append(out, x)
		}
	}
	if len(out) > 200 {
		out = out[:200]
	}
	return out
}

// Remember puts the names at the front of their lists.
func (s *Store) Remember(client, event, crew string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	client, event, crew = Clean(client), Clean(event), Clean(crew)
	if client != "" {
		s.data.Clients = front(s.data.Clients, client)
		if event != "" {
			k := strings.ToLower(client)
			s.data.Events[k] = front(s.data.Events[k], event)
		}
	}
	if crew != "" {
		s.data.Crews = front(s.data.Crews, crew)
	}
	return s.save()
}

// Add saves a single name (kind: client, event, crew).
func (s *Store) Add(kind, client, name string) error {
	switch kind {
	case "client":
		return s.Remember(name, "", "")
	case "event":
		return s.Remember(client, name, "")
	case "crew":
		return s.Remember("", "", name)
	}
	return errors.New("unknown kind")
}

func (s *Store) save() error {
	b, _ := json.MarshalIndent(s.data, "", " ")
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Lists is what the UI needs for the pickers.
type Lists struct {
	Clients []string `json:"clients"`
	Events  []string `json:"events"`
	Crews   []string `json:"crews"`
	// how many cards an event or a crew has on the drive, and the cards of the chosen crew
	EventCards map[string]int `json:"event_cards,omitempty"`
	CrewCards  map[string]int `json:"crew_cards,omitempty"`
	Cards      []string       `json:"cards,omitempty"`
}

// Count adds what is on the drive for a client, its event and the crew; crews that work on this event come first.
func (l *Lists) Count(drive, client, event, crew string) {
	if drive == "" || Clean(client) == "" {
		return
	}
	root := filepath.Join(drive, Clean(client))
	l.EventCards = map[string]int{}
	for _, e := range l.Events {
		for _, c := range mergeDirs(nil, filepath.Join(root, Clean(e))) {
			l.EventCards[e] += len(mergeDirs(nil, filepath.Join(root, Clean(e), c)))
		}
	}
	if Clean(event) == "" {
		return
	}
	here := mergeDirs(nil, filepath.Join(root, Clean(event)))
	l.CrewCards = map[string]int{}
	for i := len(here) - 1; i >= 0; i-- {
		l.Crews = front(l.Crews, here[i])
		l.CrewCards[here[i]] = len(mergeDirs(nil, filepath.Join(root, Clean(event), here[i])))
	}
	if Clean(crew) != "" {
		l.Cards = mergeDirs(nil, filepath.Join(root, Clean(event), Clean(crew)))
		sort.Slice(l.Cards, func(i, j int) bool {
			if len(l.Cards[i]) != len(l.Cards[j]) { // Card 2 before Card 10
				return len(l.Cards[i]) < len(l.Cards[j])
			}
			return l.Cards[i] < l.Cards[j]
		})
	}
}

// folders that are no client: made by a system, or named after a card by an older backup program
var notAName = regexp.MustCompile(`(?i)^(tims|internal|lost\+found|system volume information|\$recycle\.bin|recycler|\d{4}-\d\d-\d\d_.*|card_.*|\d{14}-\d{5}.*)$`)

// Lists returns the names; drive is the backup drive root whose folders are offered as well, and
// each event/crew carries the number of cards it has on the drive.
func (s *Store) Lists(client, drive string) Lists {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := Lists{Clients: append([]string{}, s.data.Clients...), Events: append([]string{}, s.data.Events[strings.ToLower(Clean(client))]...), Crews: append([]string{}, s.data.Crews...)}
	for _, c := range mergeDirs(nil, drive) {
		if !notAName.MatchString(c) {
			l.Clients = appendNew(l.Clients, c)
		}
	}
	if client != "" {
		l.Events = mergeDirs(l.Events, filepath.Join(drive, Clean(client)))
		// the crews of all events of this client on the drive, also when the box never saw their names
		for i, e := range l.Events {
			if i == 200 {
				break
			}
			for _, c := range mergeDirs(nil, filepath.Join(drive, Clean(client), Clean(e))) {
				l.Crews = appendNew(l.Crews, c)
			}
		}
	}
	return l
}

func appendNew(list []string, v string) []string {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return list
		}
	}
	return append(list, v)
}

func mergeDirs(list []string, dir string) []string {
	if dir == "" {
		return list
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return list
	}
	have := map[string]bool{}
	for _, x := range list {
		have[strings.ToLower(x)] = true
	}
	var extra []string
	for _, e := range es {
		n := e.Name()
		if e.IsDir() && !strings.HasPrefix(n, ".") && !strings.HasPrefix(n, "_") && !have[strings.ToLower(n)] {
			extra = append(extra, n)
		}
	}
	sort.Strings(extra)
	return append(list, extra...)
}

// NextCard suggests "Card N+1" for crew folders that exist on the drive.
func NextCard(drive, client, event, crew string) string {
	es, err := os.ReadDir(filepath.Join(drive, Clean(client), Clean(event), Clean(crew)))
	if err != nil {
		return "Card 1"
	}
	max := 0
	for _, e := range es {
		var n int
		if e.IsDir() && strings.HasPrefix(e.Name(), "Card ") {
			if _, err := fmtSscan(e.Name()[5:], &n); err == nil && n > max {
				max = n
			}
		}
	}
	return "Card " + itoa(max+1)
}

// EventName builds the folder name of a new event: "2026-12-05", "2026-12-05 1830" or "2026-12-05 1830 Sangeet".
func EventName(t time.Time, withTime bool, name string) string {
	s := t.Format("2006-01-02")
	if withTime {
		s += " " + t.Format("1504")
	}
	if n := Clean(name); n != "" {
		s += " " + n
	}
	return s
}
