package cloud

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

type gDrive struct {
	base
	auth, api string
	mu        sync.Mutex
	dirs      map[string]string // folder → its ID, for the account of the last sign-in
}

const gFolder = "application/vnd.google-apps.folder"

func (g *gDrive) Name() string { return "gdrive" }
func (g *gDrive) Begin(ctx context.Context) (*SignIn, error) {
	g.forget()
	return g.device(ctx, g.auth+"/device/code", "https://www.googleapis.com/auth/drive.file")
}
func (g *gDrive) Poll(ctx context.Context, s *SignIn) (*Token, error) {
	return g.token(ctx, g.auth+"/token", url.Values{"grant_type": {deviceGrant}, "device_code": {s.device}})
}
func (g *gDrive) Finish(context.Context, *SignIn, string) (*Token, error) { return nil, ErrDenied }
func (g *gDrive) Renew(ctx context.Context, refresh string) (*Token, error) {
	return g.token(ctx, g.auth+"/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
}

func (g *gDrive) forget() { g.mu.Lock(); g.dirs = map[string]string{}; g.mu.Unlock() }

func (g *gDrive) Space(ctx context.Context, access string) (Space, error) {
	r, err := g.do(ctx, "GET", g.api+"/drive/v3/about?fields=storageQuota", access, nil, nil, -1)
	if err != nil {
		return Space{}, err
	}
	var d struct{ StorageQuota struct{ Limit, Usage string } }
	_ = r.into(&d)
	u, _ := strconv.ParseInt(d.StorageQuota.Usage, 10, 64)
	l, _ := strconv.ParseInt(d.StorageQuota.Limit, 10, 64)
	return Space{u, l}, nil
}

type gItem struct {
	ID          string `json:"id"`
	Size        string `json:"size"`
	Md5Checksum string `json:"md5Checksum"`
}

var gQuote = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

// find looks for a name in a folder. Google allows the same name twice, the oldest one counts.
func (g *gDrive) find(ctx context.Context, access, parent, name string, folder bool) (*gItem, error) {
	op := "!="
	if folder {
		op = "="
	}
	q := fmt.Sprintf("name = '%s' and '%s' in parents and trashed = false and mimeType %s '%s'", gQuote.Replace(name), parent, op, gFolder)
	r, err := g.do(ctx, "GET", g.api+"/drive/v3/files?orderBy=createdTime&pageSize=1&fields=files(id,size,md5Checksum)&q="+url.QueryEscape(q), access, nil, nil, -1)
	if err != nil {
		return nil, err
	}
	var l struct{ Files []gItem }
	if r.status == 404 {
		return nil, errGone
	}
	if err := r.into(&l); err != nil || r.status != 200 {
		return nil, fmt.Errorf("Google Drive answered %d", r.status)
	}
	if len(l.Files) == 0 {
		return nil, nil
	}
	return &l.Files[0], nil
}

var errGone = errors.New("the folder in Google Drive is gone")

// dir finds or makes a folder and those above it.
func (g *gDrive) dir(ctx context.Context, access, p string, make bool) (string, error) {
	if p == "." || p == "" || p == "/" {
		return "root", nil
	}
	g.mu.Lock()
	id := g.dirs[p]
	g.mu.Unlock()
	if id != "" {
		return id, nil
	}
	parent, err := g.dir(ctx, access, path.Dir(p), make)
	if err != nil || parent == "" {
		return "", err
	}
	it, err := g.find(ctx, access, parent, path.Base(p), true)
	if err != nil {
		return "", err
	}
	if it == nil {
		if !make {
			return "", nil
		}
		r, err := g.json(ctx, "POST", g.api+"/drive/v3/files?fields=id", access, map[string]any{"name": path.Base(p), "mimeType": gFolder, "parents": []string{parent}})
		if err != nil {
			return "", err
		}
		it = &gItem{}
		if r.into(it); it.ID == "" {
			return "", fmt.Errorf("Google Drive answered %d", r.status)
		}
	}
	g.mu.Lock()
	g.dirs[p] = it.ID
	g.mu.Unlock()
	return it.ID, nil
}

func (g *gDrive) Has(ctx context.Context, access, remote string, f Local) (bool, error) {
	it, _, err := g.there(ctx, access, remote, false)
	if err != nil || it == nil || it.Size != strconv.FormatInt(f.Size, 10) {
		return false, err
	}
	h, err := md5Of(f.Path)
	return h == it.Md5Checksum, err
}

func (g *gDrive) there(ctx context.Context, access, remote string, make bool) (*gItem, string, error) {
	for try := 0; ; try++ {
		d, err := g.dir(ctx, access, "Backup Box/"+path.Dir(remote), make)
		if err != nil || d == "" {
			return nil, "", err
		}
		it, err := g.find(ctx, access, d, path.Base(remote), false)
		if err == errGone && try == 0 { // somebody deleted the folder there
			g.forget()
			continue
		}
		return it, d, err
	}
}

func (g *gDrive) Upload(ctx context.Context, access, remote string, f Local, sent func(int64)) error {
	old, dir, err := g.there(ctx, access, remote, true)
	if err != nil {
		return err
	}
	meta := map[string]any{"modifiedTime": f.MTime.UTC().Format(time.RFC3339)}
	method, u := "PATCH", ""
	if old != nil { // a new version of the same file: Google keeps the old one for a while
		u = "/" + old.ID
	} else {
		method, meta["name"], meta["parents"] = "POST", path.Base(remote), []string{dir}
	}
	r, err := g.json(ctx, method, g.api+"/upload/drive/v3/files"+u+"?uploadType=resumable&fields=id,size,md5Checksum", access, meta)
	if err != nil {
		return err
	}
	to := r.head.Get("Location")
	if to == "" {
		if r.status == 404 {
			g.forget()
		}
		return fmt.Errorf("Google Drive answered %d", r.status)
	}
	var it gItem
	put := func(rng string, body io.Reader, n int64) (int64, bool, error) {
		r, err := g.do(ctx, "PUT", to, "", map[string]string{"Content-Range": rng}, body, n)
		if err != nil {
			return 0, false, err
		}
		switch r.status {
		case 200, 201:
			_ = r.into(&it)
			return f.Size, true, nil
		case 308:
			_, end, ok := strings.Cut(r.head.Get("Range"), "-")
			if !ok {
				return 0, false, nil
			}
			e, err := strconv.ParseInt(end, 10, 64)
			return e + 1, false, err
		}
		return 0, false, fmt.Errorf("Google Drive answered %d", r.status)
	}
	if f.Size == 0 {
		if _, _, err = put("bytes */0", strings.NewReader(""), 0); err != nil {
			return err
		}
	}
	err = parts(ctx, f, 0, func(off int64, piece io.Reader, n int64) (int64, error) {
		next, _, err := put(fmt.Sprintf("bytes %d-%d/%d", off, off+n-1, f.Size), piece, n)
		if err != nil && ctx.Err() == nil { // where is it now?
			if at, _, e2 := put(fmt.Sprintf("bytes */%d", f.Size), strings.NewReader(""), 0); e2 == nil {
				return at, nil
			}
		}
		return next, err
	}, sent)
	if err != nil {
		return err
	}
	h, err := md5Of(f.Path)
	if err == nil && h != it.Md5Checksum {
		err = ErrDamaged
	}
	return err
}
