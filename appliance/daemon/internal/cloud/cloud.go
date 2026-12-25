// Package cloud uploads files to OneDrive, Google Drive and Dropbox, with the standard library only.
//
// The box signs in with the narrowest right each service has: it sees only what it put there itself (OneDrive and
// Dropbox: a folder of its own under "Apps"; Google Drive: files made by this app). It never deletes anything there.
package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// App is the registration of the box's maker with a service. Google also wants a secret, which its own rules do not
// treat as one; it is still never logged or shown.
type App struct {
	ID     string `json:"id"`
	Secret string `json:"secret,omitempty"`
}

// Token is what a sign-in gives.
type Token struct {
	Access  string    `json:"access"`
	Refresh string    `json:"refresh"`
	Expires time.Time `json:"expires"`
}

// SignIn is a sign-in in progress. The person opens URL on a phone or computer. With Code set they type it in there and
// the box notices by itself (Poll). Without it the page shows a code which goes to Finish.
type SignIn struct {
	URL      string        `json:"url"`
	Code     string        `json:"code,omitempty"`
	Until    time.Time     `json:"until"`
	Interval time.Duration `json:"-"`
	device   string
	verifier string
}

// Space is the room in the account; Total 0 = unknown or unlimited.
type Space struct {
	Used  int64 `json:"used"`
	Total int64 `json:"total"`
}

// Service is one of the three.
type Service interface {
	Name() string
	Begin(ctx context.Context) (*SignIn, error)
	Poll(ctx context.Context, s *SignIn) (*Token, error) // ErrPending until the person is done
	Finish(ctx context.Context, s *SignIn, code string) (*Token, error)
	Renew(ctx context.Context, refresh string) (*Token, error)
	Space(ctx context.Context, access string) (Space, error)
	// Has tells whether exactly this file is there already.
	Has(ctx context.Context, access, remote string, f Local) (bool, error)
	// Upload sends the file and checks what arrived against it.
	Upload(ctx context.Context, access, remote string, f Local, sent func(int64)) error
}

// Local is a file on a drive of the box.
type Local struct {
	Path  string
	Size  int64
	MTime time.Time
}

var (
	ErrPending  = errors.New("waiting for the sign-in")
	ErrDenied   = errors.New("the sign-in was refused or took too long")
	ErrSignedIn = errors.New("signed out by the service, sign in again")
	ErrFull     = errors.New("the cloud storage is full")
	ErrDamaged  = errors.New("the file arrived differently, it is sent again")
	ErrChanged  = errors.New("the file changed while it was sent")
)

// Busy means: try again after Wait.
type Busy struct{ Wait time.Duration }

func (b Busy) Error() string { return "the service is busy" }

// TestURL replaces the real services by a stand-in (cloudtest). Only tests and the development mode set it.
var TestURL string

// Names are the services there are.
var Names = []string{"onedrive", "gdrive", "dropbox"}

// New returns the service with that name.
func New(name string, app App, c *http.Client) (Service, error) {
	if c == nil {
		c = &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 20 * time.Second, ResponseHeaderTimeout: 2 * time.Minute, IdleConnTimeout: time.Minute}}
	}
	if app.ID == "" {
		return nil, fmt.Errorf("%s: no app is registered", name)
	}
	b, u := base{app: app, c: c}, func(real, test string) string {
		if TestURL != "" {
			return TestURL + test
		}
		return real
	}
	switch name {
	case "onedrive":
		return &oneDrive{b, u("https://login.microsoftonline.com/common/oauth2/v2.0", "/auth"), u("https://graph.microsoft.com/v1.0", "/graph")}, nil
	case "gdrive":
		return &gDrive{base: b, auth: u("https://oauth2.googleapis.com", "/gauth"), api: u("https://www.googleapis.com", "/g"), dirs: map[string]string{}}, nil
	case "dropbox":
		return &dropbox{b, "https://www.dropbox.com/oauth2/authorize", u("https://api.dropboxapi.com", "/db"), u("https://content.dropboxapi.com", "/dbc")}, nil
	}
	return nil, fmt.Errorf("unknown cloud service %q", name)
}

type base struct {
	app App
	c   *http.Client
}

type reply struct {
	status int
	head   http.Header
	body   []byte
}

func (r reply) into(v any) error { return json.Unmarshal(r.body, v) }

// do sends one request and turns the answers all services share into our errors. Other answers are for the caller.
func (b base) do(ctx context.Context, method, u, access string, head map[string]string, body io.Reader, size int64) (reply, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return reply{}, errors.New("bad request")
	}
	if size >= 0 && body != nil {
		req.ContentLength = size
	}
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	for k, v := range head {
		req.Header.Set(k, v)
	}
	res, err := b.c.Do(req)
	if err != nil {
		var ue *url.Error // its text holds the address, which may hold an upload key
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return reply{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return reply{}, err
	}
	r := reply{res.StatusCode, res.Header, data}
	switch {
	case r.status == 401 && access != "":
		return r, ErrSignedIn
	case r.status == 507 || r.status >= 400 && (strings.Contains(string(data), "insufficient_space") || strings.Contains(string(data), "storageQuotaExceeded") || strings.Contains(string(data), "quotaLimitReached")):
		return r, ErrFull
	case r.status == 429 || r.status == 408 || r.status >= 500 || r.status == 403 && strings.Contains(strings.ToLower(string(data)), "ratelimit"):
		wait := 30 * time.Second
		if d, err := time.ParseDuration(res.Header.Get("Retry-After") + "s"); err == nil && d > 0 && d < time.Hour {
			wait = d
		}
		return r, Busy{wait}
	}
	return r, nil
}

func (b base) form(ctx context.Context, u string, v url.Values) (reply, error) {
	return b.do(ctx, "POST", u, "", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, strings.NewReader(v.Encode()), -1)
}

func (b base) json(ctx context.Context, method, u, access string, in any) (reply, error) {
	d, _ := json.Marshal(in)
	return b.do(ctx, method, u, access, map[string]string{"Content-Type": "application/json"}, strings.NewReader(string(d)), -1)
}

// token asks for one and reads the usual answers (RFC 6749, RFC 8628).
func (b base) token(ctx context.Context, u string, v url.Values) (*Token, error) {
	v.Set("client_id", b.app.ID)
	if b.app.Secret != "" {
		v.Set("client_secret", b.app.Secret)
	}
	r, err := b.form(ctx, u, v)
	if err != nil {
		return nil, err
	}
	var t struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int64  `json:"expires_in"`
		Error   string `json:"error"`
	}
	_ = r.into(&t)
	switch {
	case t.Access != "" && r.status == 200:
		if t.Expires <= 0 {
			t.Expires = 3600
		}
		return &Token{t.Access, t.Refresh, time.Now().Add(time.Duration(t.Expires) * time.Second)}, nil
	case t.Error == "authorization_pending" || t.Error == "slow_down":
		return nil, ErrPending
	case t.Error == "invalid_grant" && v.Get("grant_type") == "refresh_token":
		return nil, ErrSignedIn
	case t.Error == "access_denied" || t.Error == "authorization_declined" || t.Error == "expired_token" || t.Error == "invalid_grant" || t.Error == "bad_verification_code":
		return nil, ErrDenied
	}
	return nil, fmt.Errorf("the service answered %d %s", r.status, t.Error)
}

const deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"

func (b base) device(ctx context.Context, u, scope string) (*SignIn, error) {
	r, err := b.form(ctx, u, url.Values{"client_id": {b.app.ID}, "scope": {scope}})
	if err != nil {
		return nil, err
	}
	var d struct {
		Device   string `json:"device_code"`
		User     string `json:"user_code"`
		URI      string `json:"verification_uri"`
		URL      string `json:"verification_url"` // Google's own spelling
		Expires  int64  `json:"expires_in"`
		Interval int64  `json:"interval"`
		Error    string `json:"error"`
	}
	if err := r.into(&d); err != nil || d.Device == "" {
		return nil, fmt.Errorf("the service answered %d %s", r.status, d.Error)
	}
	if d.URI == "" {
		d.URI = d.URL
	}
	if d.Interval < 1 {
		d.Interval = 5
	}
	return &SignIn{URL: d.URI, Code: d.User, Until: time.Now().Add(time.Duration(d.Expires) * time.Second), Interval: time.Duration(d.Interval) * time.Second, device: d.Device}, nil
}

// chunk sizes: what has to be sent again after the connection broke, against the number of requests.
const chunk = 16 * 320 << 10 // 5 MiB: a multiple of what OneDrive (320 KiB) and Google (256 KiB) ask for

// parts opens the file and hands it out in pieces from the offset next returns. It makes sure that the file is still the
// one that was looked at.
func parts(ctx context.Context, f Local, from int64, send func(off int64, piece io.Reader, n int64) (next int64, err error), sent func(int64)) error {
	fh, err := os.Open(f.Path)
	if err != nil {
		return err
	}
	defer fh.Close()
	for off, fails := from, 0; off < f.Size; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(int64(chunk), f.Size-off)
		next, err := send(off, io.NewSectionReader(fh, off, n), n)
		if err != nil {
			return err
		}
		if next <= off {
			if fails++; fails > 5 {
				return errors.New("the service does not take the file")
			}
		} else {
			fails = 0
		}
		if off = next; sent != nil {
			sent(off)
		}
	}
	return same(f)
}

func same(f Local) error {
	st, err := os.Stat(f.Path)
	if err != nil {
		return err
	}
	if st.Size() != f.Size || !st.ModTime().Equal(f.MTime) {
		return ErrChanged
	}
	return nil
}

// escape makes a path safe inside an address, folder by folder.
func escape(p string) string {
	l := strings.Split(p, "/")
	for i := range l {
		l[i] = url.PathEscape(l[i])
	}
	return strings.Join(l, "/")
}
