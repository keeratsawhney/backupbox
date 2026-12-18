// Package update checks for a newer version, lists what is new, and hands a verified image bundle to the
// A/B installer. The data partition is never touched by an update; the installer writes the inactive
// slot and switches to it for the next boot (and falls back on its own when that boot fails).
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Entry is one changelog entry.
type Entry struct {
	Version string `json:"version"` // 2026.12.1
	Date    string `json:"date"`
	Title   string `json:"title"`
	Text    string `json:"text"`
}

// ParseChangelog reads the changelog format of this project:
//
//	## 2026.12.1 (2026-12-10)
//	- **Title**: one line of explanation
//
// Entries come back newest first, in file order.
func ParseChangelog(r io.Reader) []Entry {
	var out []Entry
	var ver, date string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(l, "## "):
			h := strings.TrimSpace(l[3:])
			ver, date = h, ""
			if i := strings.Index(h, "("); i > 0 && strings.HasSuffix(h, ")") {
				ver, date = strings.TrimSpace(h[:i]), h[i+1:len(h)-1]
			}
		case strings.HasPrefix(l, "- ") && ver != "":
			e := Entry{Version: ver, Date: date}
			body := strings.TrimSpace(l[2:])
			if strings.HasPrefix(body, "**") {
				if j := strings.Index(body[2:], "**"); j >= 0 {
					e.Title = body[2 : 2+j]
					body = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body[4+j:]), ":"))
				}
			}
			e.Text = body
			if e.Title == "" {
				e.Title, e.Text = body, ""
			}
			out = append(out, e)
		}
	}
	return out
}

// CompareVersions compares "2026.12.1" style versions numerically part by part.
func CompareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// WhatsNew lists the entries newer than installed, at most max (25). When the installed version is
// unknown (""), the newest 6 are shown.
func WhatsNew(entries []Entry, installed string, max int) []Entry {
	if max <= 0 {
		max = 25
	}
	var out []Entry
	for _, e := range entries {
		if installed == "" || CompareVersions(e.Version, installed) > 0 {
			out = append(out, e)
		}
	}
	if installed == "" && len(out) > 6 {
		out = out[:6]
	}
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// Manifest is published next to every release.
type Manifest struct {
	Version   string `json:"version"`
	BundleURL string `json:"bundle_url"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Changelog string `json:"changelog_url"`
}

// Status is the answer of a check.
type Status struct {
	Installed string  `json:"installed"`
	Latest    string  `json:"latest"`
	Available bool    `json:"available"`
	Online    bool    `json:"online"`
	WhatsNew  []Entry `json:"whats_new"`
	Error     string  `json:"error,omitempty"`
}

// Updater talks to the release server and to the installer.
type Updater struct {
	ManifestURL string
	Installed   string
	HTTP        *http.Client
	Installer   Installer
	TmpDir      string
	Channel     string // stable (default) or beta: sent to the server as ?channel=
}

// Installer installs a verified bundle into the inactive slot. The real one calls RAUC.
type Installer interface {
	Install(ctx context.Context, bundle string, log func(string)) error
}

// Check asks the release server.
func (u *Updater) Check(ctx context.Context) Status {
	st := Status{Installed: u.Installed}
	m, err := u.manifest(ctx)
	if err != nil {
		st.Error = "offline or no release server: " + err.Error()
		return st
	}
	st.Online, st.Latest = true, m.Version
	st.Available = CompareVersions(m.Version, u.Installed) > 0
	if st.Available && m.Changelog != "" {
		if r, err := u.get(ctx, m.Changelog); err == nil {
			defer r.Close()
			st.WhatsNew = WhatsNew(ParseChangelog(r), u.Installed, 25)
		}
	}
	return st
}

func (u *Updater) client() *http.Client {
	if u.HTTP != nil {
		return u.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (u *Updater) get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	resp, err := u.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("server answered %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func (u *Updater) manifest(ctx context.Context) (*Manifest, error) {
	url := u.ManifestURL
	if u.Channel != "" && u.Channel != "stable" {
		sep := "?"
		if strings.Contains(url, "?") {
			sep = "&"
		}
		url += sep + "channel=" + u.Channel
	}
	r, err := u.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(&m); err != nil {
		return nil, err
	}
	if m.Version == "" || m.BundleURL == "" || len(m.SHA256) != 64 {
		return nil, errors.New("manifest incomplete")
	}
	return &m, nil
}

// Install downloads the bundle, checks its SHA-256 and gives it to the installer. Nothing is
// installed when the checksum differs.
func (u *Updater) Install(ctx context.Context, log func(string)) error {
	m, err := u.manifest(ctx)
	if err != nil {
		return err
	}
	if CompareVersions(m.Version, u.Installed) <= 0 {
		return errors.New("already up to date")
	}
	log("Downloading " + m.Version)
	r, err := u.get(ctx, m.BundleURL)
	if err != nil {
		return err
	}
	defer r.Close()
	dir := u.TmpDir
	if dir == "" {
		dir = os.TempDir()
	}
	f, err := os.CreateTemp(dir, "bbx-update-*.raucb")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), r); err != nil {
		f.Close()
		return err
	}
	f.Close()
	if hex.EncodeToString(h.Sum(nil)) != strings.ToLower(m.SHA256) {
		return errors.New("the download is damaged (checksum differs): nothing was installed")
	}
	log("Checksum ok, installing into the other slot")
	if err := u.Installer.Install(ctx, f.Name(), log); err != nil {
		return err
	}
	log("Done. The new version starts at the next restart; the old one stays as fall-back.")
	return nil
}

// RAUC installs with the rauc command line tool.
type RAUC struct{ Bin string }

// Install runs `rauc install`.
func (r RAUC) Install(ctx context.Context, bundle string, log func(string)) error {
	bin := r.Bin
	if bin == "" {
		bin = "rauc"
	}
	cmd := exec.CommandContext(ctx, bin, "install", bundle)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		log(sc.Text())
	}
	return cmd.Wait()
}
