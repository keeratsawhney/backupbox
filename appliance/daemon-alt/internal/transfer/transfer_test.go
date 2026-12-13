package transfer

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCountsBothDirections(t *testing.T) {
	tr := New()
	tr.Enable(true)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done := tr.Begin()
		defer done()
		if r.Method == "PUT" {
			io.Copy(io.Discard, tr.CountingReader(r.Body))
			return
		}
		cw := tr.CountingWriter(w)
		http.ServeContent(cw, r, "f.bin", time.Time{}, bytes.NewReader(make([]byte, 5000)))
	})
	srv := httptest.NewServer(h)
	defer srv.Close()

	resp, _ := http.Get(srv.URL)
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	req, _ := http.NewRequest("PUT", srv.URL, strings.NewReader(strings.Repeat("x", 3000)))
	r2, _ := http.DefaultClient.Do(req)
	r2.Body.Close()

	st := tr.Status()
	if st.TotalDown != 5000 || st.TotalUp != 3000 || st.Active != 0 {
		t.Fatalf("%+v", st)
	}
}

func TestFinishedIdle(t *testing.T) {
	tr := New()
	now := time.Unix(100, 0)
	tr.now = func() time.Time { return now }
	if tr.FinishedIdle(time.Second) {
		t.Fatal("disabled")
	}
	tr.Enable(true)
	now = now.Add(time.Hour)
	if tr.FinishedIdle(time.Second) {
		t.Fatal("nothing transferred yet: must not power off")
	}
	tr.touch(10, true)
	if tr.FinishedIdle(time.Minute) {
		t.Fatal("just transferred")
	}
	end := tr.Begin()
	now = now.Add(2 * time.Minute)
	if tr.FinishedIdle(time.Minute) {
		t.Fatal("request still active")
	}
	end()
	if tr.FinishedIdle(time.Minute) {
		t.Fatal("idle timer restarts when a request ends")
	}
	now = now.Add(2 * time.Minute)
	if !tr.FinishedIdle(time.Minute) {
		t.Fatal("should be finished")
	}
}
