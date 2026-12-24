package clock

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNetTimeSkipsServersWithoutAPlausibleDate(t *testing.T) {
	want := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
	srv := func(d string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Date", d) }))
	}
	old, good := srv("Thu, 01 Jan 1970 00:00:10 GMT"), srv(want.Format(http.TimeFormat))
	defer old.Close()
	defer good.Close()
	saved := TimeURLs
	defer func() { TimeURLs = saved }()
	TimeURLs = []string{"http://127.0.0.1:1/", old.URL, good.URL}
	if got, err := NetTime(context.Background()); err != nil || !got.Equal(want) {
		t.Fatal(got, err)
	}
	TimeURLs = []string{old.URL}
	if _, err := NetTime(context.Background()); err == nil {
		t.Fatal("1970 must be refused")
	}
}

func TestCountryAndZone(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("fl=1\nloc=IN\ntls=x\n")) }))
	defer s.Close()
	saved := CountryURL
	defer func() { CountryURL = saved }()
	CountryURL = s.URL
	if c, err := Country(context.Background()); err != nil || c != "IN" {
		t.Fatal(c, err)
	}
	p := filepath.Join(t.TempDir(), "zone.tab")
	_ = os.WriteFile(p, []byte("# c\nIN\t+2232+08822\tAsia/Kolkata\nUS\t+1\tAmerica/New_York\tEastern\nUS\t+2\tAmerica/Chicago\tCentral\n"), 0o600)
	if z := ZoneOf(p, "IN"); z != "Asia/Kolkata" {
		t.Fatal(z)
	}
	if z := ZoneOf(p, "US"); z != "" {
		t.Fatal("a country with several zones must not be guessed", z)
	}
}
