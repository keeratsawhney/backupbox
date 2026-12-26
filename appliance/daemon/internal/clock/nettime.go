package clock

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// TimeURLs are asked for the time when the time servers (NTP) have not answered yet. Plain HTTP on purpose: a secure
// connection needs a correct clock first. A wrong answer can do no more than set a wrong time, updates are signed.
var TimeURLs = []string{"http://connectivitycheck.gstatic.com/generate_204", "http://captive.apple.com/", "http://www.cloudflare.com/cdn-cgi/trace"}

// CountryURL tells the country of the internet connection (loc=XX).
var CountryURL = "https://www.cloudflare.com/cdn-cgi/trace"

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	// a redirect is the login page of a guest network: its time is as good, its page is not needed
	c := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return c.Do(req)
}

// NetTime reads the time from the Date header. All servers are asked at once, the first plausible answer counts.
func NetTime(ctx context.Context) (time.Time, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type answer struct {
		t   time.Time
		err error
	}
	got := make(chan answer, len(TimeURLs))
	for _, u := range TimeURLs {
		go func(u string) {
			r, err := get(ctx, u)
			if err != nil {
				got <- answer{err: err}
				return
			}
			r.Body.Close()
			t, err := http.ParseTime(r.Header.Get("Date"))
			if err != nil || !t.After(Earliest) {
				err = fmt.Errorf("no date from %s", u)
			}
			got <- answer{t, err}
		}(u)
	}
	err := errors.New("no server")
	for range TimeURLs {
		a := <-got
		if a.err == nil {
			return a.t, nil
		}
		err = a.err
	}
	return time.Time{}, err
}

// Country is the two-letter country of the connection.
func Country(ctx context.Context) (string, error) {
	r, err := get(ctx, CountryURL)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "loc="); ok && len(v) == 2 {
			return v, nil
		}
	}
	return "", errors.New("no country in the answer")
}

// ZoneOf returns the time zone of a country, or "" when it has several (then only a person can tell).
func ZoneOf(zoneTab, country string) string {
	f, err := os.Open(zoneTab)
	if err != nil {
		return ""
	}
	defer f.Close()
	found := ""
	for sc := bufio.NewScanner(f); sc.Scan(); {
		p := strings.Split(sc.Text(), "\t")
		if len(p) < 3 || p[0] != country {
			continue
		}
		if found != "" {
			return ""
		}
		found = strings.TrimSpace(p[2])
	}
	return found
}
