package cloud_test

import (
	"bytes"
	"context"
	"math/rand"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bbxd/internal/cloud"
	"bbxd/internal/cloud/cloudtest"
)

const chunk = 5 << 20

var all = cloud.Names

func service(t *testing.T, f *cloudtest.Fake, n string) cloud.Service {
	cloud.TestURL = f.URL
	s, err := cloud.New(n, cloud.App{ID: "app", Secret: map[string]string{"gdrive": "s"}[n]}, f.Client())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func local(t *testing.T, n int) (cloud.Local, []byte) {
	d := make([]byte, n)
	rand.New(rand.NewSource(int64(n))).Read(d)
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, d, 0o644)
	st, _ := os.Stat(p)
	return cloud.Local{p, st.Size(), st.ModTime()}, d
}

func TestSignIn(t *testing.T) {
	ctx := context.Background()
	for _, n := range all {
		f := cloudtest.New()
		s := service(t, f, n)
		in, err := s.Begin(ctx)
		if err != nil || in.URL == "" || time.Until(in.Until) < time.Minute {
			t.Fatal(n, in, err)
		}
		if _, err := s.Poll(ctx, in); err != cloud.ErrPending {
			t.Fatal(n, err)
		}
		var tk *cloud.Token
		if n == "dropbox" {
			u, _ := url.Parse(in.URL)
			f.Challenge = u.Query().Get("code_challenge")
			if in.Code != "" || f.Challenge == "" || u.Query().Get("token_access_type") != "offline" {
				t.Fatal(in)
			}
			if _, err = s.Finish(ctx, in, "wrong"); err != cloud.ErrDenied {
				t.Fatal(err)
			}
			tk, err = s.Finish(ctx, in, " good\n")
		} else {
			f.Approved = true
			tk, err = s.Poll(ctx, in)
		}
		if err != nil || tk.Refresh != "refresh" || time.Until(tk.Expires) < 50*time.Minute {
			t.Fatal(n, tk, err)
		}
		if _, err := s.Renew(ctx, "refresh"); err != nil {
			t.Fatal(n, err)
		}
		if _, err := s.Renew(ctx, "old"); err != cloud.ErrSignedIn {
			t.Fatal(n, err)
		}
		if sp, err := s.Space(ctx, "access"); err != nil || sp != (cloud.Space{10, 100}) {
			t.Fatal(n, sp, err)
		}
		f.Close()
	}
}

func TestUpload(t *testing.T) {
	ctx := context.Background()
	for _, n := range all {
		f := cloudtest.New()
		s := service(t, f, n)
		in := map[string]string{"onedrive": "onedrive/", "gdrive": "gdrive/Backup Box/", "dropbox": "dropbox/"}[n]
		for i, size := range []int{0, 5, chunk, 2*chunk + 777} {
			name := []string{"Müller & Söhne/Day 1/leer.xmp", "Müller & Söhne/Day 1/#50% 'x'.jpg", "a/b.nef", "a/c 📷.mov"}[i]
			l, d := local(t, size)
			if has, err := s.Has(ctx, "access", name, l); has || err != nil {
				t.Fatal(n, name, has, err)
			}
			var last int64
			f.Set(func(f *cloudtest.Fake) { f.Cut = i / 3 * 2 }) // the connection breaks twice in the big one
			if err := s.Upload(ctx, "access", name, l, func(v int64) { last = v }); err != nil {
				t.Fatal(n, name, err)
			}
			if got, ok := f.Files[in+name]; !ok || !bytes.Equal(got, d) || last != int64(size) {
				t.Fatal(n, name, ok, len(got), last)
			}
			if has, err := s.Has(ctx, "access", name, l); !has || err != nil {
				t.Fatal(n, name, has, err)
			}
		}
		if len(f.Files) != 4 {
			t.Fatal(n, len(f.Files))
		}
		l, d := local(t, 9)
		f.Set(func(f *cloudtest.Fake) { f.Damage = true })
		if err := s.Upload(ctx, "access", "a/x", l, nil); err != cloud.ErrDamaged {
			t.Fatal(n, err)
		}
		if err := s.Upload(ctx, "access", "a/x", l, nil); err != nil || !bytes.Equal(f.Files[in+"a/x"], d) {
			t.Fatal(n, err)
		}
		f.Set(func(f *cloudtest.Fake) { f.Full = true })
		if err := s.Upload(ctx, "access", "a/y", l, nil); err != cloud.ErrFull {
			t.Fatal(n, err)
		}
		f.Set(func(f *cloudtest.Fake) { f.Full, f.Out = false, true })
		if err := s.Upload(ctx, "access", "a/y", l, nil); err != cloud.ErrSignedIn {
			t.Fatal(n, err)
		}
		f.Set(func(f *cloudtest.Fake) { f.Out = false })
		l.Size-- // it grew since it was looked at
		if err := s.Upload(ctx, "access", "a/z", l, nil); err != cloud.ErrChanged {
			t.Fatal(n, err)
		}
		f.Close()
	}
}

func TestNamesOneDriveRefuses(t *testing.T) {
	f := cloudtest.New()
	defer f.Close()
	l, _ := local(t, 3)
	if err := service(t, f, "onedrive").Upload(context.Background(), "access", `A: "B"/what?.jpg`, l, nil); err != nil {
		t.Fatal(err)
	}
	if f.Files["onedrive/A： ”B”/what？.jpg"] == nil {
		t.Fatal(f.Files)
	}
}
