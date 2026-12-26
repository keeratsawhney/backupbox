// Package splash paints the boot screen straight onto the framebuffer: dark studio background, the
// name in sage, and one progress line. It needs no graphics stack, so it can run first in the boot
// (before the compositor and the browser exist) and again at each boot stage with a new line.
package splash

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"strconv"
	"strings"
)

// Colours of the studio theme.
var (
	bg   = [3]uint8{0x0f, 0x11, 0x15}
	sage = [3]uint8{0xa9, 0xaf, 0x90}
	dim  = [3]uint8{0x7d, 0x82, 0x72}
	bar  = [3]uint8{0x2a, 0x2e, 0x35}
)

//go:embed yws-logo.png
var logoPNG []byte

// Look is what the owner chose in Settings > Customise.
type Look struct {
	Name string `json:"box_name"`
	Logo string `json:"logo"` // yws, none
}

// ReadLook takes the look from the first settings file that can be read; without one the box shows the logo.
func ReadLook(files ...string) Look {
	for _, f := range files {
		l := Look{Name: "Backup Box", Logo: "yws"}
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &l) == nil {
			return l
		}
	}
	return Look{Name: "Backup Box", Logo: "yws"}
}

// Format describes the framebuffer.
type Format struct {
	W, H   int
	BPP    int // 32 or 16
	Stride int // bytes per row
}

// Render draws the splash. pct < 0 hides the progress bar.
func Render(f Format, look Look, msg string, pct int) ([]byte, error) {
	if f.W <= 0 || f.H <= 0 || (f.BPP != 32 && f.BPP != 16) {
		return nil, fmt.Errorf("unsupported framebuffer %dx%d @%d", f.W, f.H, f.BPP)
	}
	if f.Stride < f.W*f.BPP/8 {
		f.Stride = f.W * f.BPP / 8
	}
	buf := make([]byte, f.Stride*f.H)
	px := func(x, y int, c [3]uint8) {
		if x < 0 || y < 0 || x >= f.W || y >= f.H {
			return
		}
		o := y*f.Stride + x*f.BPP/8
		if f.BPP == 32 { // XRGB8888, little endian
			buf[o], buf[o+1], buf[o+2], buf[o+3] = c[2], c[1], c[0], 0xff
		} else { // RGB565
			v := uint16(c[0]>>3)<<11 | uint16(c[1]>>2)<<5 | uint16(c[2]>>3)
			buf[o], buf[o+1] = byte(v), byte(v>>8)
		}
	}
	rect := func(x, y, w, h int, c [3]uint8) {
		for j := 0; j < h; j++ {
			for i := 0; i < w; i++ {
				px(x+i, y+j, c)
			}
		}
	}
	rect(0, 0, f.W, f.H, bg)
	unit := f.W / 133 // text scale grows with the screen: 6 on 800 px
	if unit < 1 {
		unit = 1
	}
	text := func(s string, y, scale int, c [3]uint8) {
		s = strings.ToUpper(s)
		w := len(s)*6*scale - scale
		x := (f.W - w) / 2
		for _, r := range s {
			g, ok := font[r]
			if !ok {
				g = font['?']
			}
			for row := 0; row < 7; row++ {
				for col := 0; col < 5; col++ {
					if g[row]&(1<<(4-col)) != 0 {
						rect(x+col*scale, y+row*scale, scale, scale, c)
					}
				}
			}
			x += 6 * scale
		}
	}
	barY := f.H/2 + 22*unit
	logo, err := image.Image(nil), error(nil)
	if look.Logo == "yws" {
		logo, err = png.Decode(bytes.NewReader(logoPNG))
	}
	if logo != nil && err == nil {
		// the logo alone, large; only the line below shows that the box is working
		x, y, _, h := logoBox(f, logo)
		drawLogo(logo, h, x, y, px)
		barY = f.H * 88 / 100
	} else {
		for unit > 1 && len(look.Name)*6*unit > f.W {
			unit--
		}
		text(look.Name, f.H/2-12*unit, unit, sage)
		if msg != "" {
			text(msg, f.H/2+6*unit, max(unit/3, 1), dim)
		}
	}
	if pct >= 0 {
		bw, bh := f.W/3, max(f.W/266, 2)
		bx, by := (f.W-bw)/2, barY
		rect(bx, by, bw, bh, bar)
		rect(bx, by, bw*min(pct, 100)/100, bh, sage)
	}
	return buf, nil
}

// drawLogo scales the logo to height h and lays it over the background.
func drawLogo(img image.Image, h, x0, y0 int, px func(x, y int, c [3]uint8)) {
	eachPixel(img, h, func(x, y, a int) {
		var c [3]uint8
		for i := range c {
			c[i] = uint8((int(sage[i])*a + int(bg[i])*(255-a)) / 255)
		}
		px(x0+x, y0+y, c)
	})
}

// eachPixel gives the pixels of the logo at height h that are not empty (averaged, so thin lines stay smooth).
func eachPixel(img image.Image, h int, f func(x, y, alpha int)) {
	b := img.Bounds()
	w := h * b.Dx() / b.Dy()
	grey, _ := img.(*image.Gray)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sum, n := 0, 0
			for sy := y * b.Dy() / h; sy <= ((y+1)*b.Dy()-1)/h; sy++ {
				for sx := x * b.Dx() / w; sx <= ((x+1)*b.Dx()-1)/w; sx++ {
					if grey != nil {
						sum += int(grey.GrayAt(b.Min.X+sx, b.Min.Y+sy).Y)
					} else {
						v, _, _, _ := img.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
						sum += int(v >> 8)
					}
					n++
				}
			}
			if a := sum / max(n, 1); a > 0 {
				f(x, y, a)
			}
		}
	}
}

// ReadFormat reads the framebuffer geometry from sysfs (dir is /sys/class/graphics/fb0).
func ReadFormat(dir string) (Format, error) {
	var f Format
	vs, err := os.ReadFile(dir + "/virtual_size")
	if err != nil {
		return f, err
	}
	if _, err := fmt.Sscanf(strings.TrimSpace(string(vs)), "%d,%d", &f.W, &f.H); err != nil {
		return f, err
	}
	bpp, err := os.ReadFile(dir + "/bits_per_pixel")
	if err != nil {
		return f, err
	}
	f.BPP, _ = strconv.Atoi(strings.TrimSpace(string(bpp)))
	if st, err := os.ReadFile(dir + "/stride"); err == nil {
		f.Stride, _ = strconv.Atoi(strings.TrimSpace(string(st)))
	}
	return f, nil
}

// Save draws the splash into a file instead: for the next start, and for the compositor (which wants rows without gaps).
// The file is only written when the picture is another one; it reports whether it was.
func Save(file, sysDir string, look Look, msg string, pct int) (bool, error) {
	f, err := ReadFormat(sysDir)
	if err != nil {
		return false, err
	}
	b, err := Render(f, look, msg, pct)
	if err != nil {
		return false, err
	}
	if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, b) {
		return false, nil
	}
	if err := os.WriteFile(file+".new", b, 0o644); err != nil {
		return false, err
	}
	return true, os.Rename(file+".new", file)
}

// Paint draws the splash on the framebuffer device.
func Paint(dev, sysDir string, look Look, msg string, pct int) error {
	f, err := ReadFormat(sysDir)
	if err != nil {
		return err
	}
	b, err := Render(f, look, msg, pct)
	if err != nil {
		return err
	}
	fb, err := os.OpenFile(dev, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer fb.Close()
	_, err = fb.WriteAt(b, 0)
	return err
}

// font is a 5x7 pixel font: seven rows, five bits each (bit 4 = left).
var font = map[rune][7]byte{
	' ': {}, '.': {0, 0, 0, 0, 0, 0x0c, 0x0c}, ':': {0, 0x0c, 0x0c, 0, 0x0c, 0x0c, 0}, '-': {0, 0, 0, 0x1f, 0, 0, 0},
	',': {0, 0, 0, 0, 0x0c, 0x04, 0x08}, '?': {0x0e, 0x11, 0x01, 0x02, 0x04, 0, 0x04}, '/': {1, 1, 2, 4, 8, 0x10, 0x10},
	'0': {0x0e, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0e}, '1': {0x04, 0x0c, 0x04, 0x04, 0x04, 0x04, 0x0e},
	'2': {0x0e, 0x11, 0x01, 0x02, 0x04, 0x08, 0x1f}, '3': {0x1f, 0x02, 0x04, 0x02, 0x01, 0x11, 0x0e},
	'4': {0x02, 0x06, 0x0a, 0x12, 0x1f, 0x02, 0x02}, '5': {0x1f, 0x10, 0x1e, 0x01, 0x01, 0x11, 0x0e},
	'6': {0x06, 0x08, 0x10, 0x1e, 0x11, 0x11, 0x0e}, '7': {0x1f, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0e, 0x11, 0x11, 0x0e, 0x11, 0x11, 0x0e}, '9': {0x0e, 0x11, 0x11, 0x0f, 0x01, 0x02, 0x0c},
	'A': {0x0e, 0x11, 0x11, 0x1f, 0x11, 0x11, 0x11}, 'B': {0x1e, 0x11, 0x11, 0x1e, 0x11, 0x11, 0x1e},
	'C': {0x0e, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0e}, 'D': {0x1e, 0x11, 0x11, 0x11, 0x11, 0x11, 0x1e},
	'E': {0x1f, 0x10, 0x10, 0x1e, 0x10, 0x10, 0x1f}, 'F': {0x1f, 0x10, 0x10, 0x1e, 0x10, 0x10, 0x10},
	'G': {0x0e, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0f}, 'H': {0x11, 0x11, 0x11, 0x1f, 0x11, 0x11, 0x11},
	'I': {0x0e, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0e}, 'J': {0x07, 0x02, 0x02, 0x02, 0x02, 0x12, 0x0c},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11}, 'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1f},
	'M': {0x11, 0x1b, 0x15, 0x15, 0x11, 0x11, 0x11}, 'N': {0x11, 0x11, 0x19, 0x15, 0x13, 0x11, 0x11},
	'O': {0x0e, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0e}, 'P': {0x1e, 0x11, 0x11, 0x1e, 0x10, 0x10, 0x10},
	'Q': {0x0e, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0d}, 'R': {0x1e, 0x11, 0x11, 0x1e, 0x14, 0x12, 0x11},
	'S': {0x0f, 0x10, 0x10, 0x0e, 0x01, 0x01, 0x1e}, 'T': {0x1f, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0e}, 'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0a, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x15, 0x0a}, 'X': {0x11, 0x11, 0x0a, 0x04, 0x0a, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x11, 0x0a, 0x04, 0x04, 0x04}, 'Z': {0x1f, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1f},
}
