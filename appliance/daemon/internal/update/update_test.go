package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
