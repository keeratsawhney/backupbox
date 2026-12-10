// Package thumbs makes previews of pictures without ever endangering the box.
//
// Order of work for a file: (1) use the small JPEG the camera stored in it (RAW, HEIF/HIF, JPEG
// EXIF), (2) only if there is none, decode with an external decoder (libheif, ffmpeg). All of it
// runs in a separate worker process with limits on memory and CPU time and a wall clock timeout,
// at the lowest priority, and only ONE worker runs at a time on the whole box.
package thumbs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"io"
	"os"
	"sort"
)

// Candidate is an embedded JPEG found in a file.
type Candidate struct {
	Data   []byte
	Width  int
	Height int
	Source string
}

// Edge is the longest side.
func (c Candidate) Edge() int {
	if c.Width > c.Height {
		return c.Width
	}
	return c.Height
}

const (
	maxFile      = 256 << 20 // bytes of a file that are looked at for embedded previews
	maxCandidate = 64 << 20
	maxPixels    = 150_000_000
)

// ErrNoPreview means the file has no embedded preview.
var ErrNoPreview = errors.New("no embedded preview")

func jpegDims(b []byte) (w, h int, ok bool) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

func addCandidate(out *[]Candidate, b []byte, src string) {
	if len(b) < 4 || len(b) > maxCandidate || b[0] != 0xFF || b[1] != 0xD8 {
		return
	}
	if w, h, ok := jpegDims(b); ok {
		*out = append(*out, Candidate{Data: b, Width: w, Height: h, Source: src})
	}
}

// Candidates finds embedded JPEGs in data, using the structure of the format where it is known and a
// marker scan otherwise. Sorted by size, smallest first.
func Candidates(data []byte) []Candidate {
	c, _ := Analyze(data)
	return c
}

// Analyze is Candidates plus the EXIF orientation of the picture (1 when unknown).
func Analyze(data []byte) ([]Candidate, int) {
	var out []Candidate
	orient := Orientation(data)
	switch {
	case len(data) > 4 && data[0] == 0xFF && data[1] == 0xD8:
		addCandidate(&out, data, "file")
		out = append(out, exifThumb(data)...)
	case bytes.HasPrefix(data, []byte("FUJIFILMCCD-RAW")) && len(data) > 100:
		off, ln := int(binary.BigEndian.Uint32(data[84:])), int(binary.BigEndian.Uint32(data[88:]))
		if off > 0 && ln > 0 && off+ln <= len(data) {
			addCandidate(&out, data[off:off+ln], "raf")
		}
	case len(data) > 8 && (string(data[:2]) == "II" || string(data[:2]) == "MM"):
		out = append(out, tiffJPEGs(data, 0)...)
	case len(data) > 12 && string(data[4:8]) == "ftyp":
		var o int
		out, o = isoJPEGs(data)
		if o > 1 {
			orient = o
		}
	}
	if len(out) == 0 && !(len(data) > 2 && data[0] == 0xFF && data[1] == 0xD8) {
		out = scanMarkers(data)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Edge() < out[j].Edge() })
	return out, orient
}

// scanMarkers is the fallback for formats whose structure is not parsed: every "FF D8 FF" that
// starts a JPEG which decodes its header, up to the next start or the end of the file.
func scanMarkers(data []byte) []Candidate {
	var out []Candidate
	var starts []int
	for i := 0; i+3 < len(data); {
		j := bytes.Index(data[i:], []byte{0xFF, 0xD8, 0xFF})
		if j < 0 {
			break
		}
		starts = append(starts, i+j)
		i += j + 3
		if len(starts) > 64 {
			break
		}
	}
	for k, s := range starts {
		end := len(data)
		if k+1 < len(starts) {
			end = starts[k+1]
		}
		seg := data[s:end]
		if e := bytes.LastIndex(seg, []byte{0xFF, 0xD9}); e > 0 {
			seg = seg[:e+2]
		}
		addCandidate(&out, seg, "scan")
	}
	return out
}

// ---------- TIFF (most RAW formats, DNG, EXIF) ----------

type tiff struct {
	d  []byte
	bo binary.ByteOrder
}

func newTiff(d []byte) (*tiff, bool) {
	if len(d) < 8 {
		return nil, false
	}
	t := &tiff{d: d}
	switch string(d[:2]) {
	case "II":
		t.bo = binary.LittleEndian
	case "MM":
		t.bo = binary.BigEndian
	default:
		return nil, false
	}
	if t.bo.Uint16(d[2:]) != 42 {
		// 0x55 is Panasonic RW2 / Olympus ORF variants; they still have IFDs at the offset
		if v := t.bo.Uint16(d[2:]); v != 0x55 && v != 0x4F52 && v != 0x5352 {
			return nil, false
		}
	}
	return t, true
}

type ifdEntry struct {
	tag, typ uint16
	count    uint32
	val      uint32 // raw value/offset field
	raw      []byte // the 4 bytes of the value field
}

func (t *tiff) ifd(off uint32) ([]ifdEntry, uint32) {
	o := int(off)
	if o <= 0 || o+2 > len(t.d) {
		return nil, 0
	}
	n := int(t.bo.Uint16(t.d[o:]))
	if n > 4096 || o+2+n*12+4 > len(t.d) {
		return nil, 0
	}
	es := make([]ifdEntry, 0, n)
	for i := 0; i < n; i++ {
		b := t.d[o+2+i*12 : o+14+i*12]
		es = append(es, ifdEntry{tag: t.bo.Uint16(b), typ: t.bo.Uint16(b[2:]), count: t.bo.Uint32(b[4:]), val: t.bo.Uint32(b[8:]), raw: b[8:12]})
	}
	return es, t.bo.Uint32(t.d[o+2+n*12:])
}

func (t *tiff) values(e ifdEntry) []uint32 {
	size := map[uint16]int{3: 2, 4: 4, 8: 2, 9: 4}[e.typ]
	if size == 0 || e.count == 0 || e.count > 1<<16 {
		return nil
	}
	var b []byte
	if int(e.count)*size <= 4 {
		b = e.raw[:int(e.count)*size]
	} else {
		o := int(e.val)
		if o < 0 || o+int(e.count)*size > len(t.d) {
			return nil
		}
		b = t.d[o : o+int(e.count)*size]
	}
	out := make([]uint32, e.count)
	for i := range out {
		if size == 2 {
			out[i] = uint32(t.bo.Uint16(b[i*2:]))
		} else {
			out[i] = t.bo.Uint32(b[i*4:])
		}
	}
	return out
}

// tiffJPEGs walks IFD0, IFD1 and the SubIFDs for JPEG data: JPEGInterchangeFormat (0x0201/0x0202)
// and strips with compression 6/7.
func tiffJPEGs(d []byte, base int) []Candidate {
	t, ok := newTiff(d[base:])
	if !ok {
		return nil
	}
	var out []Candidate
	seen := map[uint32]bool{}
	var walk func(off uint32, depth int)
	walk = func(off uint32, depth int) {
		for n := 0; off != 0 && n < 8 && !seen[off]; n++ {
			seen[off] = true
			es, next := t.ifd(off)
			var jpOff, jpLen, comp uint32
			var stripOff, stripLen []uint32
			for _, e := range es {
				switch e.tag {
				case 0x0201:
					jpOff = e.val
				case 0x0202:
					jpLen = e.val
				case 0x0103:
					if v := t.values(e); len(v) > 0 {
						comp = v[0]
					}
				case 0x0111:
					stripOff = t.values(e)
				case 0x0117:
					stripLen = t.values(e)
				case 0x014A, 0x8769: // SubIFDs, Exif IFD
					if depth < 3 {
						for _, so := range t.values(e) {
							walk(so, depth+1)
						}
					}
				}
			}
			if jpOff != 0 && jpLen != 0 && int(jpOff)+int(jpLen) <= len(t.d) {
				addCandidate(&out, t.d[jpOff:jpOff+jpLen], "tiff-thumb")
			}
			if (comp == 6 || comp == 7) && len(stripOff) == 1 && len(stripLen) == 1 && int(stripOff[0])+int(stripLen[0]) <= len(t.d) {
				addCandidate(&out, t.d[stripOff[0]:stripOff[0]+stripLen[0]], "tiff-strip")
			}
			off = next
		}
	}
	walk(t.bo.Uint32(t.d[4:]), 0)
	return out
}

func exifThumb(jp []byte) []Candidate {
	// find APP1 "Exif\0\0" in the first segments
	i := 2
	for i+4 < len(jp) && jp[i] == 0xFF {
		m := jp[i+1]
		if m == 0xDA || m == 0xD9 {
			break
		}
		ln := int(binary.BigEndian.Uint16(jp[i+2:]))
		if ln < 2 || i+2+ln > len(jp) {
			break
		}
		seg := jp[i+4 : i+2+ln]
		if m == 0xE1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			return tiffJPEGs(seg[6:], 0)
		}
		i += 2 + ln
	}
	return nil
}

// Orientation returns the EXIF orientation (1-8) of a JPEG or TIFF based file, 1 when unknown.
func Orientation(data []byte) int {
	var tdata []byte
	if len(data) > 4 && data[0] == 0xFF && data[1] == 0xD8 {
		i := 2
		for i+4 < len(data) && data[i] == 0xFF {
			m := data[i+1]
			if m == 0xDA || m == 0xD9 {
				break
			}
			ln := int(binary.BigEndian.Uint16(data[i+2:]))
			if ln < 2 || i+2+ln > len(data) {
				break
			}
			if m == 0xE1 && bytes.HasPrefix(data[i+4:i+2+ln], []byte("Exif\x00\x00")) {
				tdata = data[i+10 : i+2+ln]
				break
			}
			i += 2 + ln
		}
	} else if len(data) > 8 && (string(data[:2]) == "II" || string(data[:2]) == "MM") {
		tdata = data
	}
	t, ok := newTiff(tdata)
	if !ok {
		return 1
	}
	es, _ := t.ifd(t.bo.Uint32(t.d[4:]))
	for _, e := range es {
		if e.tag == 0x0112 {
			if v := t.values(e); len(v) > 0 && v[0] >= 1 && v[0] <= 8 {
				return int(v[0])
			}
		}
	}
	return 1
}

// ---------- ISO base media (HEIF / HEIC / HIF / CR3) ----------

type box struct {
	typ        string
	start, end int // payload
}

func boxes(d []byte, from, to int) []box {
	var out []box
	for from+8 <= to && len(out) < 4096 {
		size := int(binary.BigEndian.Uint32(d[from:]))
		typ := string(d[from+4 : from+8])
		hdr := 8
		if size == 1 && from+16 <= to {
			size = int(binary.BigEndian.Uint64(d[from+8:]))
			hdr = 16
		} else if size == 0 {
			size = to - from
		}
		if size < hdr || from+size > to {
			break
		}
		out = append(out, box{typ, from + hdr, from + size})
		from += size
	}
	return out
}

func find(d []byte, bs []box, typ string) (box, bool) {
	for _, b := range bs {
		if b.typ == typ {
			return b, true
		}
	}
	return box{}, false
}

// isoJPEGs finds JPEG data in a HEIF family file: (a) items of type "jpeg", (b) the thumbnail inside
// the "Exif" item (Sony and Canon cameras store a JPEG there), then the marker scan of the caller.
func isoJPEGs(d []byte) ([]Candidate, int) {
	orient := 1
	top := boxes(d, 0, len(d))
	meta, ok := find(d, top, "meta")
	if !ok {
		return nil, 1
	}
	mb := boxes(d, meta.start+4, meta.end) // full box: 4 bytes version/flags
	iinf, ok1 := find(d, mb, "iinf")
	iloc, ok2 := find(d, mb, "iloc")
	if !ok1 || !ok2 {
		return nil, 1
	}
	types := map[uint32]string{}
	{
		ver := d[iinf.start]
		p := iinf.start + 4
		if ver == 0 {
			p += 2
		} else {
			p += 4
		}
		for _, b := range boxes(d, p, iinf.end) {
			if b.typ != "infe" || b.end-b.start < 12 {
				continue
			}
			v := d[b.start]
			q := b.start + 4
			var id uint32
			if v >= 3 {
				id = binary.BigEndian.Uint32(d[q:])
				q += 4
			} else {
				id = uint32(binary.BigEndian.Uint16(d[q:]))
				q += 2
			}
			q += 2
			if v >= 2 && q+4 <= b.end {
				types[id] = string(d[q : q+4])
			}
		}
	}
	// iloc
	var out []Candidate
	p := iloc.start
	ver := d[p]
	p += 4
	if p+2 > iloc.end {
		return nil, 1
	}
	offSize, lenSize := int(d[p]>>4), int(d[p]&15)
	baseSize, idxSize := int(d[p+1]>>4), int(d[p+1]&15)
	p += 2
	var count int
	if ver < 2 {
		count = int(binary.BigEndian.Uint16(d[p:]))
		p += 2
	} else {
		count = int(binary.BigEndian.Uint32(d[p:]))
		p += 4
	}
	rd := func(n int) int {
		var v int
		for i := 0; i < n && p < len(d); i++ {
			v = v<<8 | int(d[p])
			p++
		}
		return v
	}
	for i := 0; i < count && i < 1024 && p < iloc.end; i++ {
		var id int
		if ver < 2 {
			id = rd(2)
		} else {
			id = rd(4)
		}
		if ver == 1 || ver == 2 {
			rd(2) // construction method
		}
		rd(2) // data reference index
		base := rd(baseSize)
		ec := rd(2)
		for e := 0; e < ec && e < 64; e++ {
			if (ver == 1 || ver == 2) && idxSize > 0 {
				rd(idxSize)
			}
			o, l := rd(offSize), rd(lenSize)
			if e > 0 {
				continue
			}
			start := base + o
			if l <= 0 || start < 0 || start+l > len(d) {
				continue
			}
			switch types[uint32(id)] {
			case "jpeg":
				addCandidate(&out, d[start:start+l], "heif-jpeg-item")
			case "Exif":
				// 4 bytes: offset to the TIFF header
				if l > 8 {
					hdr := int(binary.BigEndian.Uint32(d[start:]))
					if t0 := start + 4 + hdr; t0 < start+l {
						out = append(out, tiffJPEGs(d[t0:start+l], 0)...)
						if o := Orientation(d[t0 : start+l]); o > 1 {
							orient = o
						}
					}
				}
			}
		}
	}
	return out, orient
}

// ReadLimited reads a file up to maxFile bytes.
func ReadLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxFile))
}
