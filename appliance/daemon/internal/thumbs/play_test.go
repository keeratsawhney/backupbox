package thumbs

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	f := filepath.Join(t.TempDir(), "a.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=1280x720:r=25:d=2", "-c:v", "mpeg4", f).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	s := &Service{}
	v, err := s.Info(context.Background(), f)
	if err != nil || v.Width != 1280 || v.Height != 720 || v.Seconds < 1.9 || v.Seconds > 2.2 {
		t.Fatal(v, err)
	}
	var b bytes.Buffer
	began := time.Now()
	if err := s.Play(context.Background(), f, 1, 800, &b); err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(b.Bytes(), []byte("Content-length")); n < 20 || n > 30 {
		t.Fatalf("%d pictures for one second", n)
	}
	if time.Since(began) < 350*time.Millisecond {
		t.Fatal("faster than the film")
	}
	i := bytes.Index(b.Bytes(), []byte{0xff, 0xd8})
	if c, err := jpeg.DecodeConfig(bytes.NewReader(b.Bytes()[i:])); err != nil || c.Width != 800 || c.Height != 450 {
		t.Fatal(c, err)
	}
	if err := s.Play(context.Background(), filepath.Join(t.TempDir(), "none.mp4"), 0, 800, &b); err == nil {
		t.Fatal("a missing file must be an error")
	}
}

// The quick way for camera-sized pictures gives the same size and turns the picture like the normal one.
func TestQuickDecode(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	im := image.NewRGBA(image.Rect(0, 0, 6000, 4000))
	for y := 0; y < 4000; y++ {
		for x := 0; x < 6000; x++ {
			im.Set(x, y, color.RGBA{uint8(x / 24), uint8(y / 16), 90, 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, im, &jpeg.Options{Quality: 85})
	for _, o := range []int{1, 6} {
		q := quickDecode(b.Bytes(), 1600)
		if q == nil {
			t.Fatal("not decoded")
		}
		fast, err := Render(q, 1600, o, 82)
		slow, err2 := Render(b.Bytes(), 1600, o, 82)
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		x, _ := jpeg.Decode(bytes.NewReader(fast))
		y, _ := jpeg.Decode(bytes.NewReader(slow))
		if x.Bounds() != y.Bounds() {
			t.Fatal(x.Bounds(), y.Bounds())
		}
		for _, p := range []image.Point{{100, 100}, {900, 900}, {300, 1000}} {
			r, g, _, _ := x.At(p.X, p.Y).RGBA()
			r2, g2, _, _ := y.At(p.X, p.Y).RGBA()
			if d := int(r>>8) - int(r2>>8); d > 6 || d < -6 {
				t.Fatal("other colours", o, p, r>>8, r2>>8)
			}
			if d := int(g>>8) - int(g2>>8); d > 6 || d < -6 {
				t.Fatal("other colours", o, p, g>>8, g2>>8)
			}
		}
	}
}
