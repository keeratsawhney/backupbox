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
	"path/filepath"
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

// Part is one piece of a bundle.
type Part struct {
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

// Manifest is published next to every release.
type Manifest struct {
	Version   string `json:"version"`
	BundleURL string `json:"bundle_url"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Changelog string `json:"changelog_url"`
	// Parts are used instead of BundleURL when the host limits the size of a file: put together in this
	// order they are the bundle. SHA256 and Size are always those of the whole bundle.
	Parts []Part `json:"parts,omitempty"`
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
	ManifestURL string // one address, or several separated by spaces: the newest version wins
	Installed   string
	HTTP        *http.Client
	Installer   Installer
	TmpDir      string
	size        int64
	Ready       string        // the version the last Install put into the other slot
	Pause       time.Duration // between two tries of a download (0 = 10 s)
	// Progress, when set, hears about every step: download, check, install (with done and total; total 0 = unknown).
	Progress func(stage string, done, total int64)
	Channel  string // stable (default) or beta: sent to the server as ?channel=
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

// manifest asks every address. One that does not answer does not matter as long as another one does, so
// the boxes can be moved to another host without ever losing them.
func (u *Updater) manifest(ctx context.Context) (*Manifest, error) {
	var best *Manifest
	err := errors.New("no update server configured")
	for _, url := range strings.Fields(u.ManifestURL) {
		m, e := u.manifestFrom(ctx, url)
		if e != nil {
			err = e
			continue
		}
		if best == nil || CompareVersions(m.Version, best.Version) > 0 {
			best = m
		}
	}
	if best != nil {
		return best, nil
	}
	return nil, err
}

func (u *Updater) manifestFrom(ctx context.Context, url string) (*Manifest, error) {
	if u.Channel != "" && u.Channel != "stable" {
		// static hosting ignores the query, so a stable.json manifest has a beta.json sibling
		if strings.HasSuffix(url, "/stable.json") {
			url = strings.TrimSuffix(url, "stable.json") + u.Channel + ".json"
		}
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
	if m.Version == "" || (m.BundleURL == "" && len(m.Parts) == 0) || len(m.SHA256) != 64 {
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
	u.progress("download", 0, m.total())
	dir := u.TmpDir
	if dir == "" {
		dir = os.TempDir()
	} else {
		// what a power cut left behind
		old, _ := filepath.Glob(filepath.Join(dir, "bbx-update-*.raucb"))
		for _, f := range old {
			_ = os.Remove(f)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(dir, "bbx-update-*.raucb")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := u.download(ctx, m, f, log); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	h := sha256.New()
	u.progress("check", 0, m.total())
	if _, err := io.Copy(h, &counter{r: f, f: func(n int64) { u.progress("check", n, m.total()) }}); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != strings.ToLower(m.SHA256) {
		return errors.New("the download is damaged (checksum differs): nothing was installed")
	}
	log("Checksum ok, installing into the other slot")
	u.progress("install", 0, 100)
	if err := u.Installer.Install(ctx, f.Name(), func(l string) {
		if p, ok := raucPercent(l); ok {
			u.progress("install", int64(p), 100)
		}
		log(l)
	}); err != nil {
		return err
	}
	u.Ready = m.Version
	log("Done. The new version starts at the next restart; the old one stays as fall-back.")
	return nil
}

func (u *Updater) progress(stage string, done, total int64) {
	if u.Progress != nil {
		u.Progress(stage, done, total)
	}
}

func (m *Manifest) total() int64 {
	if m.Size > 0 {
		return m.Size
	}
	var n int64
	for _, p := range m.Parts {
		n += p.Size
	}
	return n
}

type counter struct {
	r io.Reader
	n int64
	f func(int64)
}

func (c *counter) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	c.f(c.n)
	return n, err
}

// raucPercent reads the "  40% Copying image to rootfs.1" lines of rauc.
func raucPercent(l string) (int, bool) {
	n, _, ok := strings.Cut(strings.TrimSpace(l), "%")
	if !ok {
		return 0, false
	}
	p, err := strconv.Atoi(strings.TrimSpace(n))
	return p, err == nil && p >= 0 && p <= 100
}

const (
	maxBundle     = 2 << 30
	downloadTries = 20
)

// download writes the bundle to f, part after part. There is no limit on the whole time (a slow Wi-Fi is
// fine), but a connection that delivers nothing for a minute is dropped. After a break it goes on where
// it stopped.
func (u *Updater) download(ctx context.Context, m *Manifest, f *os.File, log func(string)) error {
	parts := m.Parts
	if len(parts) == 0 {
		parts = []Part{{URL: m.BundleURL, Size: m.Size}}
	}
	var base int64
	u.size = m.total()
	tries := 0
	for _, p := range parts {
		var have int64
		for {
			n, err := u.downloadPart(ctx, p.URL, f, base, have)
			have = n
			if err == nil && (p.Size <= 0 || have >= p.Size) {
				break
			}
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			var se statusError
			if errors.As(err, &se) && se >= 400 && se < 500 {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if tries++; tries >= downloadTries {
				return err
			}
			log(fmt.Sprintf("Connection lost (%v), going on at %d MB", err, (base+have)>>20))
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(u.retryPause()):
			}
		}
		base += have
	}
	return nil
}

func (u *Updater) retryPause() time.Duration {
	if u.Pause > 0 {
		return u.Pause
	}
	return 10 * time.Second
}

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("server answered %d", int(e)) }

// downloadPart fetches one part from its byte `have` on, writes it to f behind the `base` bytes of the
// parts before it, and returns how much of the part is there now.
func (u *Updater) downloadPart(ctx context.Context, url string, f *os.File, base, have int64) (int64, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stall := time.AfterFunc(time.Minute, cancel)
	defer stall.Stop()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return have, err
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	c := *u.client()
	c.Timeout = 0
	resp, err := c.Do(req)
	if err != nil {
		return have, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 200:
		have = 0
	case resp.StatusCode == 206 && have > 0:
	default:
		return have, statusError(resp.StatusCode)
	}
	if err := f.Truncate(base + have); err != nil {
		return have, err
	}
	if _, err := f.Seek(base+have, io.SeekStart); err != nil {
		return have, err
	}
	buf := make([]byte, 1<<20)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			stall.Reset(time.Minute)
			if base+have+int64(n) > maxBundle {
				return have, errors.New("the bundle is too large")
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return have, err
			}
			have += int64(n)
			u.progress("download", base+have, u.size)
		}
		if rerr == io.EOF {
			return have, nil
		}
		if rerr != nil {
			return have, rerr
		}
	}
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
	reason := ""
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if v, ok := strings.CutPrefix(l, "LastError:"); ok && strings.TrimSpace(v) != "" {
			reason = strings.TrimSpace(v)
		}
		log(l)
	}
	if err := cmd.Wait(); err != nil {
		if reason != "" {
			return errors.New(reason)
		}
		return fmt.Errorf("the installer stopped: %w", err)
	}
	return nil
}
