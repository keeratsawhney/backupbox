package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const changelog = `# Changelog

## 2026.12.3 (2026-12-10)
- **Known cards**: only new files are copied
- **Faster boot**: the UI is up in 9 s

## 2026.12.2 (2026-12-05)
- **Wi-Fi list in hotspot mode**: networks seen before are listed
- plain entry without a title

## 2026.12.1 (2026-12-01)
- **First version**: everything
`

func TestParseChangelog(t *testing.T) {
	es := ParseChangelog(strings.NewReader(changelog))
	if len(es) != 5 || es[0].Version != "2026.12.3" || es[0].Title != "Known cards" || es[0].Text != "only new files are copied" || es[0].Date != "2026-12-10" {
		t.Fatalf("%+v", es)
	}
	if es[3].Title != "plain entry without a title" {
		t.Fatalf("%+v", es[3])
	}
}

func TestCompareVersions(t *testing.T) {
	if CompareVersions("2026.12.10", "2026.12.9") != 1 || CompareVersions("2026.12.1", "2026.12.1") != 0 || CompareVersions("2026.2.1", "2026.12.1") != -1 || CompareVersions("2026.12", "2026.12.0") != 0 {
		t.Fatal("compare")
	}
}

func TestWhatsNew(t *testing.T) {
	es := ParseChangelog(strings.NewReader(changelog))
	n := WhatsNew(es, "2026.12.2", 25)
	if len(n) != 2 || n[1].Title != "Faster boot" {
		t.Fatalf("%+v", n)
	}
	if len(WhatsNew(es, "2026.12.3", 25)) != 0 {
		t.Fatal("nothing newer")
	}
	// unknown installed version: newest 6
	var big strings.Builder
	big.WriteString("## 2027.1.1\n")
	for i := 0; i < 10; i++ {
		big.WriteString("- **E" + string(rune('A'+i)) + "**: x\n")
	}
	if got := WhatsNew(ParseChangelog(strings.NewReader(big.String())), "", 25); len(got) != 6 {
		t.Fatalf("%d", len(got))
	}
	// limit
	if got := WhatsNew(ParseChangelog(strings.NewReader(big.String())), "2026.1.1", 3); len(got) != 3 {
		t.Fatal("limit")
	}
}

type fakeInstaller struct {
	got string
	err error
}

func (f *fakeInstaller) Install(_ context.Context, b string, log func(string)) error {
	f.got = b
	log("installing")
	return f.err
}

func server(t *testing.T, bundle []byte, sumOverride string) *httptest.Server {
	sum := sha256.Sum256(bundle)
	s := hex.EncodeToString(sum[:])
	if sumOverride != "" {
		s = sumOverride
	}
	mux := http.NewServeMux()
	var base string
	mux.HandleFunc("/m.json", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Manifest{Version: "2026.12.3", BundleURL: base + "/b.raucb", SHA256: s, Changelog: base + "/c.md"})
	})
	mux.HandleFunc("/b.raucb", func(w http.ResponseWriter, r *http.Request) { w.Write(bundle) })
	mux.HandleFunc("/c.md", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(changelog)) })
	srv := httptest.NewServer(mux)
	base = srv.URL
	return srv
}

func TestCheckAndInstall(t *testing.T) {
	srv := server(t, []byte("bundle-bytes"), "")
	defer srv.Close()
	fi := &fakeInstaller{}
	u := &Updater{ManifestURL: srv.URL + "/m.json", Installed: "2026.12.1", Installer: fi, TmpDir: t.TempDir()}
	st := u.Check(context.Background())
	if !st.Online || !st.Available || st.Latest != "2026.12.3" || len(st.WhatsNew) != 4 {
		t.Fatalf("%+v", st)
	}
	var log []string
	if err := u.Install(context.Background(), func(s string) { log = append(log, s) }); err != nil {
		t.Fatal(err)
	}
	if fi.got == "" || len(log) < 3 {
		t.Fatalf("%v %v", fi.got, log)
	}
}

func TestDamagedDownloadIsNeverInstalled(t *testing.T) {
	srv := server(t, []byte("bundle-bytes"), strings.Repeat("0", 64))
	defer srv.Close()
	fi := &fakeInstaller{}
	u := &Updater{ManifestURL: srv.URL + "/m.json", Installed: "2026.12.1", Installer: fi, TmpDir: t.TempDir()}
	if err := u.Install(context.Background(), func(string) {}); err == nil || fi.got != "" {
		t.Fatalf("installed a bundle with a wrong checksum: %v", err)
	}
}

func TestUpToDateAndOffline(t *testing.T) {
	srv := server(t, []byte("x"), "")
	u := &Updater{ManifestURL: srv.URL + "/m.json", Installed: "2026.12.3", Installer: &fakeInstaller{}}
	if st := u.Check(context.Background()); st.Available || !st.Online {
		t.Fatalf("%+v", st)
	}
	if err := u.Install(context.Background(), func(string) {}); err == nil {
		t.Fatal("nothing to install")
	}
	srv.Close()
	st := u.Check(context.Background())
	if st.Online || st.Error == "" {
		t.Fatalf("offline must be said: %+v", st)
	}
}

func TestBetaChannelReadsTheBetaManifest(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		fmt.Fprint(w, `{"version":"2027.1.0-beta.1"}`)
	}))
	defer srv.Close()
	u := &Updater{ManifestURL: srv.URL + "/dl/stable.json", Installed: "2026.12.1", Channel: "beta"}
	u.Check(context.Background())
	u.Channel = "stable"
	u.Check(context.Background())
	if len(paths) != 2 || paths[0] != "/dl/beta.json" || paths[1] != "/dl/stable.json" {
		t.Fatalf("paths %v", paths)
	}
}

func TestHotfixVersionsSortBetweenReleases(t *testing.T) {
	order := []string{"2026.12.1", "2026.12.1.1", "2026.12.1.2", "2026.12.2", "2027.1.0"}
	for i := 0; i+1 < len(order); i++ {
		if CompareVersions(order[i], order[i+1]) >= 0 || CompareVersions(order[i+1], order[i]) <= 0 {
			t.Fatalf("%s should be older than %s", order[i], order[i+1])
		}
	}
}

// The connection breaks twice and one server restart ignores the range: the file still ends up right.
func TestDownloadGoesOnAfterBrokenConnections(t *testing.T) {
	data := make([]byte, 300_000)
	for i := range data {
		data[i] = byte(i * 7)
	}
	sum := sha256.Sum256(data)
	var ranges []string
	mux := http.NewServeMux()
	mux.HandleFunc("/m.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"version":"2027.1.0","bundle_url":"http://%s/b","sha256":"%s","size":%d}`, r.Host, hex.EncodeToString(sum[:]), len(data))
	})
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		rg := r.Header.Get("Range")
		ranges = append(ranges, rg)
		from := 0
		fmt.Sscanf(rg, "bytes=%d-", &from)
		if from > 0 {
			w.WriteHeader(206)
		}
		end := len(data)
		if len(ranges) < 3 {
			end = from + 100_000
		}
		w.Write(data[from:end])
		if len(ranges) < 3 {
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	fi := &fakeInstaller{}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bbx-update-old.raucb"), []byte("left over"), 0o600)
	u := &Updater{ManifestURL: srv.URL + "/m.json", Installed: "2026.12.1", Installer: fi, TmpDir: dir, Pause: time.Millisecond}
	if err := u.Install(context.Background(), func(string) {}); err != nil {
		t.Fatal(err)
	}
	if len(ranges) != 3 || ranges[1] != "bytes=100000-" || ranges[2] != "bytes=200000-" {
		t.Fatalf("ranges %v", ranges)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestSeveralAddressesAndBundlesInParts(t *testing.T) {
	data := make([]byte, 250_000)
	for i := range data {
		data[i] = byte(i * 13)
	}
	sum := sha256.Sum256(data)
	broke := false
	mux := http.NewServeMux()
	mux.HandleFunc("/old/stable.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"version":"2026.12.2","bundle_url":"http://%s/none","sha256":"%064d","size":1}`, r.Host, 0)
	})
	mux.HandleFunc("/new/stable.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"version":"2027.1.0","sha256":"%s","size":%d,"parts":[{"url":"http://%s/p0","size":100000},{"url":"http://%s/p1","size":150000}]}`,
			hex.EncodeToString(sum[:]), len(data), r.Host, r.Host)
	})
	mux.HandleFunc("/p0", func(w http.ResponseWriter, r *http.Request) { w.Write(data[:100_000]) })
	mux.HandleFunc("/p1", func(w http.ResponseWriter, r *http.Request) {
		if !broke {
			broke = true
			w.Write(data[100_000:180_000])
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		if r.Header.Get("Range") != "bytes=80000-" {
			t.Errorf("range %q", r.Header.Get("Range"))
		}
		w.WriteHeader(206)
		w.Write(data[180_000:])
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	fi := &fakeInstaller{}
	u := &Updater{ManifestURL: srv.URL + "/gone/stable.json " + srv.URL + "/old/stable.json " + srv.URL + "/new/stable.json",
		Installed: "2026.12.1", Installer: fi, TmpDir: t.TempDir(), Pause: time.Millisecond}
	if st := u.Check(context.Background()); !st.Online || st.Latest != "2027.1.0" {
		t.Fatalf("%+v", st)
	}
	if err := u.Install(context.Background(), func(string) {}); err != nil {
		t.Fatal(err)
	}
}
