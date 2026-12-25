package cloud

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type oneDrive struct {
	base
	auth, api string
}

const oneScope = "Files.ReadWrite.AppFolder offline_access"

func (o *oneDrive) Name() string { return "onedrive" }
func (o *oneDrive) Begin(ctx context.Context) (*SignIn, error) {
	return o.device(ctx, o.auth+"/devicecode", oneScope)
}
func (o *oneDrive) Poll(ctx context.Context, s *SignIn) (*Token, error) {
	return o.token(ctx, o.auth+"/token", url.Values{"grant_type": {deviceGrant}, "device_code": {s.device}})
}
func (o *oneDrive) Finish(context.Context, *SignIn, string) (*Token, error) { return nil, ErrDenied }
func (o *oneDrive) Renew(ctx context.Context, refresh string) (*Token, error) {
	return o.token(ctx, o.auth+"/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "scope": {oneScope}})
}

func (o *oneDrive) Space(ctx context.Context, access string) (Space, error) {
	r, err := o.do(ctx, "GET", o.api+"/me/drive?$select=quota", access, nil, nil, -1)
	if err != nil {
		return Space{}, err
	}
	var d struct{ Quota struct{ Used, Total int64 } }
	_ = r.into(&d)
	return Space{d.Quota.Used, d.Quota.Total}, nil // the right for the own folder may not include it: then unknown
}

// OneDrive refuses these in names; the look-alikes keep the name readable.
var oneNames = strings.NewReplacer(`"`, "”", "*", "＊", ":", "：", "<", "＜", ">", "＞", "?", "？", `\`, "＼", "|", "｜")

func (o *oneDrive) item(remote string) string {
	return o.api + "/me/drive/special/approot:/" + escape(oneNames.Replace(remote))
}

type oneItem struct {
	ID   string
	Size int64
	File struct{ Hashes struct{ QuickXorHash string } }
}

func (o *oneDrive) Has(ctx context.Context, access, remote string, f Local) (bool, error) {
	r, err := o.do(ctx, "GET", o.item(remote), access, nil, nil, -1)
	if err != nil || r.status != 200 {
		return false, err
	}
	var it oneItem
	if r.into(&it) != nil || it.Size != f.Size {
		return false, nil
	}
	return o.equal(it, f)
}

func (o *oneDrive) equal(it oneItem, f Local) (bool, error) {
	if it.File.Hashes.QuickXorHash == "" {
		return it.Size == f.Size, nil // some accounts have no hash
	}
	h, err := xorOf(f.Path)
	return h == it.File.Hashes.QuickXorHash && it.Size == f.Size, err
}

func (o *oneDrive) Upload(ctx context.Context, access, remote string, f Local, sent func(int64)) error {
	var it oneItem
	if f.Size == 0 {
		r, err := o.do(ctx, "PUT", o.item(remote)+":/content", access, map[string]string{"Content-Type": "application/octet-stream"}, strings.NewReader(""), 0)
		if err == nil && r.status > 201 {
			err = fmt.Errorf("OneDrive answered %d", r.status)
		}
		return err
	}
	r, err := o.json(ctx, "POST", o.item(remote)+":/createUploadSession", access, map[string]any{"item": map[string]any{
		"@microsoft.graph.conflictBehavior": "replace", "fileSystemInfo": map[string]string{"lastModifiedDateTime": f.MTime.UTC().Format(time.RFC3339)}}})
	if err != nil {
		return err
	}
	var s struct{ UploadUrl string }
	if r.into(&s); s.UploadUrl == "" {
		return fmt.Errorf("OneDrive answered %d", r.status)
	}
	err = parts(ctx, f, 0, func(off int64, piece io.Reader, n int64) (int64, error) {
		// the address is the key: no sign-in may be sent along
		r, err := o.do(ctx, "PUT", s.UploadUrl, "", map[string]string{"Content-Range": fmt.Sprintf("bytes %d-%d/%d", off, off+n-1, f.Size)}, piece, n)
		if err != nil && ctx.Err() == nil { // where is it now?
			q, e2 := o.do(ctx, "GET", s.UploadUrl, "", nil, nil, -1)
			if next, ok := oneNext(q); e2 == nil && ok {
				return next, nil
			}
		}
		if err != nil {
			return off, err
		}
		if r.status == 200 || r.status == 201 {
			_ = r.into(&it)
			return f.Size, nil
		}
		if next, ok := oneNext(r); ok {
			return next, nil
		}
		return off, fmt.Errorf("OneDrive answered %d", r.status)
	}, sent)
	if err != nil {
		return err
	}
	if ok, err := o.equal(it, f); err != nil || !ok {
		if err == nil {
			err = ErrDamaged
		}
		return err
	}
	return nil
}

func oneNext(r reply) (int64, bool) {
	var d struct{ NextExpectedRanges []string }
	if r.into(&d) != nil || len(d.NextExpectedRanges) == 0 {
		return 0, false
	}
	a, _, _ := strings.Cut(d.NextExpectedRanges[0], "-")
	n, err := strconv.ParseInt(a, 10, 64)
	return n, err == nil
}
