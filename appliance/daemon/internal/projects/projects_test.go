package projects

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFolderAndClean(t *testing.T) {
	f, err := Folder("Acme / Co", "2026-12-05 1830 Sangeet", "Crew A", "Card 1")
	if err != nil || f != "Acme Co/2026-12-05 1830 Sangeet/Crew A/Card 1" {
		t.Fatalf("%q %v", f, err)
	}
	if _, err := Folder("A", "", "C", "D"); err == nil {
		t.Fatal("empty part")
	}
	if _, err := Folder("..", "E", "C", "D"); err == nil {
		t.Fatal(".. must not be a client")
	}
	if Clean("../../etc") != "etc" || Clean("a\\b") != "a b" {
		t.Fatalf("%q %q", Clean("../../etc"), Clean("a\\b"))
	}
}

func TestListsNewestFirstAndDriveFolders(t *testing.T) {
	drive := t.TempDir()
	os.MkdirAll(filepath.Join(drive, "OldClient/EvOld"), 0o755)
	os.MkdirAll(filepath.Join(drive, "_replaced"), 0o755)
	s := Open(filepath.Join(t.TempDir(), "p.json"))
	s.Remember("Acme", "Wedding", "Crew A")
	s.Remember("Beta", "Gala", "Crew B")
	s.Remember("acme", "Reception", "")
	l := s.Lists("Acme", drive)
	if l.Clients[0] != "acme" || l.Clients[1] != "Beta" || l.Clients[len(l.Clients)-1] != "OldClient" || len(l.Clients) != 3 {
		t.Fatalf("%v", l.Clients)
	}
	if l.Events[0] != "Reception" {
		t.Fatalf("%v", l.Events)
	}
	if l.Crews[0] != "Crew B" {
		t.Fatalf("%v", l.Crews)
	}
	if got := Open(filepath.Join(filepath.Dir(s.path), "p.json")).Lists("Beta", drive).Events; len(got) != 1 || got[0] != "Gala" {
		t.Fatal("not persisted")
	}
}

func TestNextCardAndEventName(t *testing.T) {
	drive := t.TempDir()
	os.MkdirAll(filepath.Join(drive, "A/E/C/Card 1"), 0o755)
	os.MkdirAll(filepath.Join(drive, "A/E/C/Card 7"), 0o755)
	if NextCard(drive, "A", "E", "C") != "Card 8" || NextCard(drive, "A", "E", "Other") != "Card 1" {
		t.Fatal("next card")
	}
	tm := time.Date(2026, 12, 5, 18, 30, 0, 0, time.UTC)
	if EventName(tm, false, "") != "2026-12-05" || EventName(tm, true, "") != "2026-12-05 1830" || EventName(tm, true, "Sangeet") != "2026-12-05 1830 Sangeet" {
		t.Fatal("event name")
	}
}

func TestCardsAreCounted(t *testing.T) {
	d := t.TempDir()
	for _, f := range []string{"Smith/2026-12-05 1830 Wedding/Crew A/Card 1", "Smith/2026-12-05 1830 Wedding/Crew A/Card 10", "Smith/2026-12-05 1830 Wedding/Crew A/Card 2",
		"Smith/2026-12-05 1830 Wedding/Crew B/Card 1", "2026-01-02_old/x", "card_ABCD", "tims"} {
		if err := os.MkdirAll(filepath.Join(d, f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := Open(filepath.Join(t.TempDir(), "p.json"))
	_ = s.Remember("Jones", "x", "Crew Z")
	l := s.Lists("Smith", d)
	l.Count(d, "Smith", "2026-12-05 1830 Wedding", "Crew A")
	if strings.Join(l.Clients, ",") != "Jones,Smith" {
		t.Fatal("clients", l.Clients)
	}
	if l.EventCards["2026-12-05 1830 Wedding"] != 4 || l.CrewCards["Crew A"] != 3 || strings.Join(l.Crews, ",") != "Crew A,Crew B,Crew Z" || strings.Join(l.Cards, ",") != "Card 1,Card 2,Card 10" {
		t.Fatalf("%+v", l)
	}
}
