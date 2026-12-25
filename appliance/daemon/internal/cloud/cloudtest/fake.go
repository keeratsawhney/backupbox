// Package cloudtest is a stand-in for the three cloud services, for tests and for trying the pages without an account.
package cloudtest

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"sync"

	"bbxd/internal/cloud"
)

// Fake answers like the three services.
type Fake struct {
	*httptest.Server
	mu        sync.Mutex
	Files     map[string][]byte // path in the cloud → content
	Approved  bool              // the person has typed the code in
	Cut       int               // this many pieces get lost on the way back: they arrive, the answer does not
	Damage    bool              // the next file arrives differently
	Full      bool
	Out       bool // the access tokens are no longer valid
	Pieces    int
	Challenge string
	up        map[string]*fakeUp
	dirs      map[string]string // Google folder ID → path
	n         int
}

type fakeUp struct {
	path string
	data []byte
}

// New starts one.
func New() *Fake {
	f := &Fake{Files: map[string][]byte{}, up: map[string]*fakeUp{}, dirs: map[string]string{"root": ""}}
	f.Server = httptest.NewServer(f)
	return f
}

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	out := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(v)
	}
	type m = map[string]any
	p := r.URL.Path
	lose := func() bool { // the piece has arrived, its answer gets lost
		f.Pieces++
		if f.Cut > 0 {
			f.Cut--
			c, _, _ := w.(http.Hijacker).Hijack()
			c.Close()
			return true
		}
		return false
	}
	store := func(p string, d []byte) []byte {
		d = append([]byte{}, d...)
		if f.Damage && len(d) > 0 {
			f.Damage, d[0] = false, d[0]^1
		}
		f.Files[p] = d
		return d
	}
	// sign-in
	q, _ := url.ParseQuery(string(body))
	switch p {
	case "/auth/devicecode":
		out(200, m{"device_code": "dev", "user_code": "ABCD-EFGH", "verification_uri": "https://microsoft.com/devicelogin", "expires_in": 900, "interval": 1})
		return
	case "/gauth/device/code":
		out(200, m{"device_code": "dev", "user_code": "WXYZ-1234", "verification_url": "https://www.google.com/device", "expires_in": 900, "interval": 1})
		return
	case "/auth/token", "/gauth/token", "/db/oauth2/token":
		switch g := q.Get("grant_type"); {
		case p == "/gauth/token" && q.Get("client_secret") != "s":
			out(401, m{"error": "invalid_client"})
		case g == "urn:ietf:params:oauth:grant-type:device_code" && !f.Approved:
			out(400, m{"error": "authorization_pending"})
		case g == "refresh_token" && q.Get("refresh_token") != "refresh":
			out(400, m{"error": "invalid_grant"})
		case g == "authorization_code":
			if h := sha256.Sum256([]byte(q.Get("code_verifier"))); q.Get("code") != "good" || f.Challenge != "" && base64.RawURLEncoding.EncodeToString(h[:]) != f.Challenge {
				out(400, m{"error": "invalid_grant"})
				return
			}
			fallthrough
		default:
			f.Out = false
			out(200, m{"access_token": "access", "refresh_token": "refresh", "expires_in": 3600})
		}
		return
	}
	session := strings.HasPrefix(p, "/session/")
	if session && r.Header.Get("Authorization") != "" {
		out(400, m{"error": "the sign-in was sent to an upload address"})
		return
	}
	if !session && (r.Header.Get("Authorization") != "Bearer access" || f.Out) {
		out(401, m{"error": "expired"})
		return
	}
	var in map[string]any
	_ = json.Unmarshal(body, &in)
	newUp := func(to string) string {
		f.n++
		id := fmt.Sprint("u", f.n)
		f.up[id] = &fakeUp{path: to}
		return id
	}
	rng := func(u *fakeUp) (from, total int, query bool) {
		h := strings.TrimPrefix(r.Header.Get("Content-Range"), "bytes ")
		if strings.HasPrefix(h, "*/") {
			fmt.Sscanf(h, "*/%d", &total)
			return len(u.data), total, true
		}
		var to int
		fmt.Sscanf(h, "%d-%d/%d", &from, &to, &total)
		return from, total, false
	}
	switch {
	// OneDrive
	case p == "/graph/me/drive":
		out(200, m{"quota": m{"used": 10, "total": 100}})
	case strings.HasPrefix(p, "/graph/me/drive/special/approot:/"):
		to := strings.TrimPrefix(p, "/graph/me/drive/special/approot:/")
		if strings.ContainsAny(strings.TrimSuffix(strings.TrimSuffix(to, ":/createUploadSession"), ":/content"), `:*?"<>|`) {
			out(400, m{"error": "bad name"})
		} else if t, ok := strings.CutSuffix(to, ":/createUploadSession"); ok {
			if f.Full {
				out(507, m{"error": m{"code": "quotaLimitReached"}})
				return
			}
			out(200, m{"uploadUrl": f.URL + "/session/one/" + newUp("onedrive/"+t)})
		} else if t, ok := strings.CutSuffix(to, ":/content"); ok {
			out(201, one(store("onedrive/"+t, body)))
		} else if d, ok := f.Files["onedrive/"+to]; ok {
			out(200, one(d))
		} else {
			out(404, m{})
		}
	case strings.HasPrefix(p, "/session/one/"):
		u := f.up[path.Base(p)]
		if r.Method == "GET" {
			out(200, m{"nextExpectedRanges": []string{fmt.Sprint(len(u.data), "-")}})
			return
		}
		from, total, _ := rng(u)
		if from != len(u.data) || len(body)%(320<<10) != 0 && from+len(body) != total {
			out(416, m{})
			return
		}
		u.data = append(u.data, body...)
		if lose() {
			return
		}
		if len(u.data) == total {
			out(201, one(store(u.path, u.data)))
		} else {
			out(202, m{"nextExpectedRanges": []string{fmt.Sprint(len(u.data), "-")}})
		}
	// Google Drive
	case p == "/g/drive/v3/about":
		out(200, m{"storageQuota": m{"limit": "100", "usage": "10"}})
	case p == "/g/drive/v3/files" && r.Method == "GET":
		var name, parent string
		s := r.URL.Query().Get("q")
		a := strings.Index(s, "' and '")
		name = strings.NewReplacer(`\'`, `'`, `\\`, `\`).Replace(strings.TrimPrefix(s[:a], "name = '"))
		parent, _, _ = strings.Cut(s[a+7:], "'")
		dir, ok := f.dirs[parent]
		if !ok {
			out(404, m{})
			return
		}
		full := path.Join(dir, name)
		l := []m{}
		if strings.Contains(s, "mimeType = ") {
			for id, d := range f.dirs {
				if d == full && id != "root" {
					l = append(l, m{"id": id})
				}
			}
		} else if d, ok := f.Files["gdrive/"+full]; ok {
			l = append(l, goog(full, d))
		}
		out(200, m{"files": l})
	case p == "/g/drive/v3/files":
		f.n++
		id := fmt.Sprint("d", f.n)
		f.dirs[id] = path.Join(f.dirs[in["parents"].([]any)[0].(string)], in["name"].(string))
		out(200, m{"id": id})
	case strings.HasPrefix(p, "/g/upload/drive/v3/files"):
		if f.Full {
			out(403, m{"error": m{"errors": []m{{"reason": "storageQuotaExceeded"}}}})
			return
		}
		to := strings.TrimPrefix(p, "/g/upload/drive/v3/files/file:")
		if r.Method == "POST" {
			to = path.Join(f.dirs[in["parents"].([]any)[0].(string)], in["name"].(string))
		}
		w.Header().Set("Location", f.URL+"/session/g/"+newUp("gdrive/"+to))
		w.WriteHeader(200)
	case strings.HasPrefix(p, "/session/g/"):
		u := f.up[path.Base(p)]
		from, total, query := rng(u)
		if from != len(u.data) || !query && len(body)%(256<<10) != 0 && from+len(body) != total {
			out(400, m{})
			return
		}
		u.data = append(u.data, body...)
		if !query && lose() {
			return
		}
		if len(u.data) == total {
			out(200, goog(strings.TrimPrefix(u.path, "gdrive/"), store(u.path, u.data)))
			return
		}
		if len(u.data) > 0 {
			w.Header().Set("Range", fmt.Sprint("bytes=0-", len(u.data)-1))
		}
		w.WriteHeader(308)
	// Dropbox
	case p == "/db/2/users/get_space_usage":
		out(200, m{"used": 10, "allocation": m{"allocated": 100}})
	case p == "/db/2/files/get_metadata":
		if d, ok := f.Files["dropbox"+in["path"].(string)]; ok {
			out(200, drop(d))
		} else {
			out(409, m{"error": m{".tag": "path"}})
		}
	case strings.HasPrefix(p, "/dbc/2/files/upload_session/"):
		var a struct {
			Cursor struct {
				ID     string `json:"session_id"`
				Offset int    `json:"offset"`
			}
			Commit struct{ Path string }
		}
		_ = json.Unmarshal([]byte(r.Header.Get("Dropbox-API-Arg")), &a)
		u := f.up[a.Cursor.ID]
		switch path.Base(p) {
		case "start":
			if f.Full {
				out(409, m{"error": m{".tag": "insufficient_space"}})
				return
			}
			out(200, m{"session_id": newUp("")})
			return
		case "append_v2":
			if a.Cursor.Offset != len(u.data) {
				out(409, m{"error": m{".tag": "incorrect_offset", "correct_offset": len(u.data)}})
				return
			}
			u.data = append(u.data, body...)
			if !lose() {
				out(200, nil)
			}
			return
		}
		out(200, drop(store("dropbox"+a.Commit.Path, u.data)))
	default:
		out(404, m{"error": "unknown " + p})
	}
}

func one(d []byte) any {
	return map[string]any{"id": "x", "size": len(d), "file": map[string]any{"hashes": map[string]string{"quickXorHash": cloud.QuickXor(d)}}}
}

func goog(p string, d []byte) map[string]any {
	h := md5.Sum(d)
	return map[string]any{"id": "file:" + p, "size": fmt.Sprint(len(d)), "md5Checksum": hex.EncodeToString(h[:])}
}

func drop(d []byte) any {
	return map[string]any{"size": len(d), "content_hash": cloud.ContentHash(d)}
}

// Snapshot copies what is in the cloud.
func (f *Fake) Snapshot() map[string][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string][]byte{}
	for k, v := range f.Files {
		out[k] = v
	}
	return out
}

// Set changes the fake while it runs.
func (f *Fake) Set(fn func(*Fake)) { f.mu.Lock(); fn(f); f.mu.Unlock() }
