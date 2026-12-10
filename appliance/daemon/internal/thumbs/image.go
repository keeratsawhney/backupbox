package thumbs

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
)

// Render turns a JPEG (or PNG) into a JPEG with the longest side at most edge, rotated by the
// EXIF orientation. Refuses pictures that would need too much memory.
func Render(src []byte, edge, orientation int, quality int) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return nil, fmt.Errorf("picture too large (%dx%d)", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	img = scaleDown(img, edge)
	img = orient(img, orientation)
	var out bytes.Buffer
	if quality <= 0 {
		quality = 82
	}
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// scaleDown shrinks with a box filter (area average): good quality for downscaling, no dependencies.
func scaleDown(src image.Image, edge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	long := w
	if h > long {
		long = h
	}
	if edge <= 0 || long <= edge {
		return toRGBA(src)
	}
	nw, nh := w*edge/long, h*edge/long
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	// fast paths for the types the JPEG decoder produces
	switch s := src.(type) {
	case *image.YCbCr:
		boxYCbCr(dst, s, b)
	default:
		boxGeneric(dst, src, b)
	}
	return dst
}

func toRGBA(src image.Image) image.Image {
	if r, ok := src.(*image.RGBA); ok {
		return r
	}
	d := image.NewRGBA(src.Bounds())
	draw.Draw(d, d.Bounds(), src, src.Bounds().Min, draw.Src)
	return d
}

func boxGeneric(dst *image.RGBA, src image.Image, b image.Rectangle) {
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	for y := 0; y < dh; y++ {
		sy0, sy1 := b.Min.Y+y*b.Dy()/dh, b.Min.Y+(y+1)*b.Dy()/dh
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < dw; x++ {
			sx0, sx1 := b.Min.X+x*b.Dx()/dw, b.Min.X+(x+1)*b.Dx()/dw
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			var r, g, bl, a, n uint64
			for yy := sy0; yy < sy1; yy++ {
				for xx := sx0; xx < sx1; xx++ {
					cr, cg, cb, ca := src.At(xx, yy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = uint8(r/n>>8), uint8(g/n>>8), uint8(bl/n>>8), uint8(a/n>>8)
		}
	}
}

func boxYCbCr(dst *image.RGBA, src *image.YCbCr, b image.Rectangle) {
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	for y := 0; y < dh; y++ {
		sy0, sy1 := b.Min.Y+y*b.Dy()/dh, b.Min.Y+(y+1)*b.Dy()/dh
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < dw; x++ {
			sx0, sx1 := b.Min.X+x*b.Dx()/dw, b.Min.X+(x+1)*b.Dx()/dw
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			var ys, cbs, crs, n int
			for yy := sy0; yy < sy1; yy++ {
				for xx := sx0; xx < sx1; xx++ {
					ys += int(src.Y[src.YOffset(xx, yy)])
					ci := src.COffset(xx, yy)
					cbs += int(src.Cb[ci])
					crs += int(src.Cr[ci])
					n++
				}
			}
			r, g, bl := ycbcr(ys/n, cbs/n, crs/n)
			i := dst.PixOffset(x, y)
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = r, g, bl, 255
		}
	}
}

func ycbcr(y, cb, cr int) (uint8, uint8, uint8) {
	yy := y << 16
	cb -= 128
	cr -= 128
	clamp := func(v int) uint8 {
		v >>= 16
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	return clamp(yy + 91881*cr + 1<<15), clamp(yy - 22554*cb - 46802*cr + 1<<15), clamp(yy + 116130*cb + 1<<15)
}

// orient applies an EXIF orientation value.
func orient(src image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	nw, nh := w, h
	if o >= 5 {
		nw, nh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

// ErrUnsupported is returned for a file the box cannot make a preview of.
var ErrUnsupported = errors.New("no preview for this kind of file")
