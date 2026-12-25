package cloud

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
	"unicode/utf16"
)

type dropbox struct {
	base
	page, api, content string
}

func (d *dropbox) Name() string { return "dropbox" }

// Begin: Dropbox has no codes for devices. Its page shows a code after the sign-in, which goes to Finish.
func (d *dropbox) Begin(context.Context) (*SignIn, error) {
	b := make([]byte, 48)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	v := base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(v))
	q := url.Values{"client_id": {d.app.ID}, "response_type": {"code"}, "token_access_type": {"offline"}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(h[:])}}
	return &SignIn{URL: d.page + "?" + q.Encode(), Until: time.Now().Add(15 * time.Minute), verifier: v}, nil
}
func (d *dropbox) Poll(context.Context, *SignIn) (*Token, error) { return nil, ErrPending }
func (d *dropbox) Finish(ctx context.Context, s *SignIn, code string) (*Token, error) {
	return d.token(ctx, d.api+"/oauth2/token", url.Values{"grant_type": {"authorization_code"}, "code": {strings.TrimSpace(code)}, "code_verifier": {s.verifier}})
}
func (d *dropbox) Renew(ctx context.Context, refresh string) (*Token, error) {
	return d.token(ctx, d.api+"/oauth2/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
}

func (d *dropbox) Space(ctx context.Context, access string) (Space, error) {
	r, err := d.do(ctx, "POST", d.api+"/2/users/get_space_usage", access, nil, nil, -1)
	if err != nil {
		return Space{}, err
	}
	var s struct {
		Used       int64
		Allocation struct{ Allocated int64 }
	}
	_ = r.into(&s)
	return Space{s.Used, s.Allocation.Allocated}, nil
}

type dropItem struct {
	Size int64  `json:"size"`
	Hash string `json:"content_hash"`
}

func (d *dropbox) Has(ctx context.Context, access, remote string, f Local) (bool, error) {
	r, err := d.json(ctx, "POST", d.api+"/2/files/get_metadata", access, map[string]string{"path": "/" + remote})
	if err != nil {
		return false, err
	}
	var it dropItem
	if r.status != 200 || r.into(&it) != nil || it.Size != f.Size {
		if r.status != 200 && r.status != 409 { // 409: not found
			return false, fmt.Errorf("Dropbox answered %d", r.status)
		}
		return false, nil
	}
	h, err := blocksOf(f.Path)
	return h == it.Hash, err
}

// arg is JSON for a header: everything beyond ASCII is escaped.
func arg(v any) string {
	j, _ := json.Marshal(v)
	var b strings.Builder
	for _, r := range string(j) {
		if r < 127 {
			b.WriteRune(r)
		} else if r > 0xffff {
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04x\u%04x`, hi, lo)
		} else {
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}

func (d *dropbox) send(ctx context.Context, access, what string, a any, body io.Reader, n int64) (reply, error) {
	return d.do(ctx, "POST", d.content+"/2/files/upload_session/"+what, access, map[string]string{"Dropbox-API-Arg": arg(a), "Content-Type": "application/octet-stream"}, body, n)
}

func (d *dropbox) Upload(ctx context.Context, access, remote string, f Local, sent func(int64)) error {
	r, err := d.send(ctx, access, "start", map[string]bool{"close": false}, strings.NewReader(""), 0)
	if err != nil {
		return err
	}
	var s struct {
		ID string `json:"session_id"`
	}
	if r.into(&s); s.ID == "" {
		return fmt.Errorf("Dropbox answered %d", r.status)
	}
	cur := func(off int64) map[string]any { return map[string]any{"session_id": s.ID, "offset": off} }
	err = parts(ctx, f, 0, func(off int64, piece io.Reader, n int64) (int64, error) {
		var r reply
		var err error
		for try := 0; ; try++ {
			if r, err = d.send(ctx, access, "append_v2", map[string]any{"cursor": cur(off), "close": false}, piece, n); err == nil || err == ErrSignedIn || err == ErrFull || ctx.Err() != nil || try == 2 {
				break
			}
			piece.(io.Seeker).Seek(0, io.SeekStart) // the same piece again: it says where it is if it had arrived
			time.Sleep(time.Duration(try+1) * time.Second)
		}
		if err != nil {
			return off, err
		}
		if r.status == 200 {
			return off + n, nil
		}
		var e struct {
			Error struct {
				Tag     string `json:".tag"`
				Correct *int64 `json:"correct_offset"`
			}
		}
		if r.into(&e); e.Error.Correct != nil {
			return *e.Error.Correct, nil
		}
		return off, fmt.Errorf("Dropbox answered %d", r.status)
	}, sent)
	if err != nil {
		return err
	}
	h, err := blocksOf(f.Path)
	if err != nil {
		return err
	}
	r, err = d.send(ctx, access, "finish", map[string]any{"cursor": cur(f.Size), "commit": map[string]any{"path": "/" + remote, "mode": "overwrite", "mute": true, "client_modified": f.MTime.UTC().Format("2006-01-02T15:04:05Z")}}, strings.NewReader(""), 0)
	if err != nil {
		return err
	}
	var it dropItem
	if r.status != 200 || r.into(&it) != nil {
		return fmt.Errorf("Dropbox answered %d", r.status)
	}
	if it.Hash != h {
		return ErrDamaged
	}
	return nil
}
