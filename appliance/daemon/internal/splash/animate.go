package splash

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// The start picture comes alive while the system starts: a soft light passes over the logo and the line grows smoothly.
// Frame 0 and the last one are exactly the picture of Render, so it can begin and end anywhere without a jump.

var light = [3]uint8{0xf6, 0xf8, 0xe8}

type point struct {
	at    int     // byte in the picture
	x, y  float64 // place in the logo, 0 to 1
	alpha int
}

// Anim draws the frames.
type Anim struct {
	F        Format
	Buf      []byte // the whole picture
	Top, End int    // the rows that change
	points   []point
	bx, by   int
	bw, bh   int
}

// NewAnim prepares everything that is the same in every frame.
func NewAnim(f Format, look Look, pct int) (*Anim, error) {
	if look.Logo != "yws" {
		return nil, errors.New("no logo to animate")
	}
	b, err := Render(f, look, "", pct)
	if err != nil {
		return nil, err
	}
	if f.Stride < f.W*f.BPP/8 {
		f.Stride = f.W * f.BPP / 8
	}
	logo, err := png.Decode(bytes.NewReader(logoPNG))
	if err != nil {
		return nil, err
	}
	a := &Anim{F: f, Buf: b, bw: f.W / 3, bh: max(f.W/266, 2), by: f.H * 88 / 100}
	a.bx = (f.W - a.bw) / 2
	x0, y0, w, h := logoBox(f, logo)
	a.Top, a.End = y0, min(a.by+a.bh, f.H)
	eachPixel(logo, h, func(x, y, alpha int) {
		if px, py := x0+x, y0+y; px >= 0 && py >= 0 && px < f.W && py < f.H {
			a.points = append(a.points, point{py*f.Stride + px*f.BPP/8, float64(x) / float64(w), float64(y) / float64(h), alpha})
		}
	})
	return a, nil
}

func logoBox(f Format, logo image.Image) (x, y, w, h int) {
	h = f.H * 64 / 100
	w = h * logo.Bounds().Dx() / logo.Bounds().Dy()
	return (f.W - w) / 2, f.H * 13 / 100, w, h
}

func (a *Anim) put(o int, c [3]uint8) {
	if a.F.BPP == 32 {
		a.Buf[o], a.Buf[o+1], a.Buf[o+2] = c[2], c[1], c[0]
		return
	}
	v := uint16(c[0]>>3)<<11 | uint16(c[1]>>2)<<5 | uint16(c[2]>>3)
	a.Buf[o], a.Buf[o+1] = byte(v), byte(v>>8)
}

const sweepEvery = 2.6 // seconds

// Frame draws the picture t seconds after the beginning, with the line at pct (0 to 100, with fractions).
func (a *Anim) Frame(t, pct float64) {
	// the light runs from the upper left to the lower right, then rests
	at := math.Mod(t, sweepEvery)/1.5*1.8 - 0.4
	for _, p := range a.points {
		d := (p.x*0.8 + p.y*0.2 - at) / 0.13
		g := 0.0
		if d > -3 && d < 3 && t > 0 {
			g = math.Exp(-d*d) * 0.85
		}
		var c [3]uint8
		for i := range c {
			on := int(float64(sage[i]) + g*(float64(light[i])-float64(sage[i])))
			c[i] = uint8((on*p.alpha + int(bg[i])*(255-p.alpha)) / 255)
		}
		a.put(p.at, c)
	}
	n := int(float64(a.bw) * math.Min(pct, 100) / 100)
	for y := a.by; y < a.by+a.bh && y < a.F.H; y++ {
		for x := 0; x < a.bw; x++ {
			c := bar
			if x < n {
				c = sage
				if tip := n - x; t > 0 && tip < 24 { // the tip of the line glows
					for i := range c {
						c[i] = uint8(int(c[i]) + (int(light[i])-int(c[i]))*(24-tip)/24)
					}
				}
			}
			a.put(y*a.F.Stride+(a.bx+x)*a.F.BPP/8, c)
		}
	}
}

// Animate runs until stop is closed (or longest is over) and leaves the plain picture behind. The file pctFile says how far
// the start is.
func Animate(dev, sysDir, pctFile string, look Look, pct int, stop <-chan os.Signal, longest time.Duration) error {
	f, err := ReadFormat(sysDir)
	if err != nil {
		return err
	}
	a, err := NewAnim(f, look, pct)
	if err != nil {
		return err
	}
	fb, err := os.OpenFile(dev, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer fb.Close()
	show := func(all bool) error {
		if all { // also the edges, in case the system wrote something there
			_, err := fb.WriteAt(a.Buf, 0)
			return err
		}
		_, err := fb.WriteAt(a.Buf[a.Top*a.F.Stride:a.End*a.F.Stride], int64(a.Top*a.F.Stride))
		return err
	}
	want := func() {
		if b, err := os.ReadFile(pctFile); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n >= pct && n <= 100 {
				pct = n
			}
		}
	}
	start, line := time.Now(), float64(pct)
	tick := time.NewTicker(33 * time.Millisecond)
	defer tick.Stop()
	for n := 0; time.Since(start) < longest; n++ {
		select {
		case <-stop:
			longest = 0
			continue
		case <-tick.C:
		}
		if n%4 == 0 {
			want()
		}
		line += (float64(pct) - line) * 0.09
		a.Frame(time.Since(start).Seconds(), line)
		if err := show(n%30 == 29); err != nil {
			return err
		}
	}
	want()
	a.Frame(0, float64(pct))
	return show(true)
}
