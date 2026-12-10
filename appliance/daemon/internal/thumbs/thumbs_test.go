package thumbs

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "thumb-worker" {
		os.Exit(WorkerMain(os.Args[2:]))
	}
	os.Exit(m.Run())
}

// gradient makes a w x h JPEG: red on the left half, blue on the right half
func gradient(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.Set(x, y, color.RGBA{220, 20, 20, 255})
			} else {
				img.Set(x, y, color.RGBA{20, 20, 220, 255})
			}
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, &jpeg.Options{Quality: 90})
	return b.Bytes()
}

func dims(t *testing.T, b []byte) (int, int) {
	t.Helper()
	c, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return c.Width, c.Height
}

func pixel(t *testing.T, b []byte, fx, fy float64) color.Color {
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	bb := img.Bounds()
	return img.At(int(float64(bb.Dx())*fx), int(float64(bb.Dy())*fy))
}

// tiffRAW builds a tiny little-endian TIFF "RAW": IFD0 with orientation and a SubIFD that holds a
// big JPEG preview (strip, compression 7), plus IFD1 with a small JPEG thumbnail.
func tiffRAW(big, small []byte, orientation uint16) []byte {
	le := binary.LittleEndian
	var buf bytes.Buffer
	buf.Write([]byte{'I', 'I', 42, 0, 8, 0, 0, 0})
	// layout: IFD0 at 8 (3 entries: orientation, subifd, next->IFD1), SubIFD, IFD1, data
	ifd0, subifd, ifd1 := 8, 8+2+3*12+4, 8+2+3*12+4+2+4*12+4
	dataStart := ifd1 + 2 + 2*12 + 4
	bigOff, smallOff := dataStart, dataStart+len(big)
	entry := func(tag, typ uint16, count, val uint32) []byte {
		e := make([]byte, 12)
		le.PutUint16(e, tag)
		le.PutUint16(e[2:], typ)
		le.PutUint32(e[4:], count)
		le.PutUint32(e[8:], val)
		return e
	}
	w16 := func(v int) { b := make([]byte, 2); le.PutUint16(b, uint16(v)); buf.Write(b) }
	w32 := func(v int) { b := make([]byte, 4); le.PutUint32(b, uint32(v)); buf.Write(b) }
	_ = ifd0
	w16(3)
	buf.Write(entry(0x0112, 3, 1, uint32(orientation)))
	buf.Write(entry(0x014A, 4, 1, uint32(subifd)))
	buf.Write(entry(0x0100, 4, 1, 100)) // a dummy width
	w32(ifd1)
	// subifd
	w16(4)
	buf.Write(entry(0x0103, 3, 1, 7))
	buf.Write(entry(0x0111, 4, 1, uint32(bigOff)))
	buf.Write(entry(0x0117, 4, 1, uint32(len(big))))
	buf.Write(entry(0x0100, 4, 1, 100))
	w32(0)
	// ifd1: thumbnail
	w16(2)
	buf.Write(entry(0x0201, 4, 1, uint32(smallOff)))
	buf.Write(entry(0x0202, 4, 1, uint32(len(small))))
	w32(0)
	buf.Write(big)
	buf.Write(small)
	return buf.Bytes()
}

func TestRenderScalesAndKeepsColours(t *testing.T) {
	out, err := Render(gradient(1200, 800), 300, 1, 85)
	if err != nil {
		t.Fatal(err)
	}
	w, h := dims(t, out)
	if w != 300 || h != 200 {
		t.Fatalf("%dx%d", w, h)
	}
	r, _, b, _ := pixel(t, out, 0.2, 0.5).RGBA()
	if r>>8 < 150 || b>>8 > 90 {
		t.Fatal("left side should stay red")
	}
	r, _, b, _ = pixel(t, out, 0.8, 0.5).RGBA()
	if b>>8 < 150 || r>>8 > 90 {
		t.Fatal("right side should stay blue")
	}
	// a smaller picture is not enlarged
	out, _ = Render(gradient(100, 50), 300, 1, 85)
	if w, _ := dims(t, out); w != 100 {
		t.Fatal("must not enlarge")
	}
}

func TestOrientationRotates(t *testing.T) {
	out, _ := Render(gradient(400, 200), 400, 6, 85) // rotate 90 cw: landscape becomes portrait
	w, h := dims(t, out)
	if w != 200 || h != 400 {
		t.Fatalf("%dx%d", w, h)
	}
	// left (red) half ends up on top after a 90 degree clockwise turn
	r, _, _, _ := pixel(t, out, 0.5, 0.2).RGBA()
	if r>>8 < 150 {
		t.Fatal("top should be red after rotation")
	}
}

func TestRAWUsesEmbeddedPreviewAndOrientation(t *testing.T) {
	raw := tiffRAW(gradient(1600, 1067), gradient(160, 106), 6)
	cands, o := Analyze(raw)
	if o != 6 || len(cands) != 2 || cands[0].Edge() != 160 || cands[1].Edge() != 1600 {
		t.Fatalf("o=%d %v", o, len(cands))
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "IMG_0001.ARW")
	os.WriteFile(p, raw, 0o644)
	s := &Service{CacheDir: filepath.Join(dir, "cache")}
	b, err := s.Thumb(context.Background(), p, 480)
	if err != nil {
		t.Fatal(err)
	}
	w, h := dims(t, b)
	if w != 320 || h != 480 { // 1600x1067 -> 480x320 -> rotated
		t.Fatalf("%dx%d", w, h)
	}
	// cached the second time (the file may disappear without breaking the result)
	b2, err := s.Thumb(context.Background(), p, 480)
	if err != nil || !bytes.Equal(b, b2) {
		t.Fatal("cache")
	}
}

func TestFujiRAFHeader(t *testing.T) {
	j := gradient(800, 600)
	data := make([]byte, 160)
	copy(data, "FUJIFILMCCD-RAW 0201")
	binary.BigEndian.PutUint32(data[84:], 160)
	binary.BigEndian.PutUint32(data[88:], uint32(len(j)))
	data = append(data, j...)
	c, _ := Analyze(data)
	if len(c) != 1 || c[0].Edge() != 800 {
		t.Fatalf("%v", c)
	}
}

func mkbox(typ string, payload ...[]byte) []byte {
	var b bytes.Buffer
	p := bytes.Join(payload, nil)
	binary.Write(&b, binary.BigEndian, uint32(8+len(p)))
	b.WriteString(typ)
	b.Write(p)
	return b.Bytes()
}

func u32(v int) []byte { b := make([]byte, 4); binary.BigEndian.PutUint32(b, uint32(v)); return b }
func u16(v int) []byte { b := make([]byte, 2); binary.BigEndian.PutUint16(b, uint16(v)); return b }

// heif builds a HEIF file whose only readable preview is the thumbnail inside the Exif item
// (that is how Sony HIF and Canon HEIC carry a JPEG); the pictures themselves are "hvc1" items.
func heif(thumb []byte, orientation uint16) []byte {
	le := binary.LittleEndian
	// exif item payload: 4 byte offset (0), then a TIFF with IFD0 (orientation) and IFD1 (jpeg)
	var tf bytes.Buffer
	tf.Write([]byte{'I', 'I', 42, 0, 8, 0, 0, 0})
	ent := func(tag, typ uint16, count, val uint32) []byte {
		e := make([]byte, 12)
		le.PutUint16(e, tag)
		le.PutUint16(e[2:], typ)
		le.PutUint32(e[4:], count)
		le.PutUint32(e[8:], val)
		return e
	}
	ifd1 := 8 + 2 + 12 + 4
	data := ifd1 + 2 + 24 + 4
	w := func(n int, v int) {
		b := make([]byte, n)
		if n == 2 {
			le.PutUint16(b, uint16(v))
		} else {
			le.PutUint32(b, uint32(v))
		}
		tf.Write(b)
	}
	w(2, 1)
	tf.Write(ent(0x0112, 3, 1, uint32(orientation)))
	w(4, ifd1)
	w(2, 2)
	tf.Write(ent(0x0201, 4, 1, uint32(data)))
	tf.Write(ent(0x0202, 4, 1, uint32(len(thumb))))
	w(4, 0)
	tf.Write(thumb)
	exif := append(make([]byte, 4), tf.Bytes()...)

	infe := func(id int, typ string) []byte {
		return mkbox("infe", []byte{2, 0, 0, 0}, u16(id), u16(0), []byte(typ), []byte{0})
	}
	iinf := mkbox("iinf", []byte{0, 0, 0, 0}, u16(2), infe(1, "hvc1"), infe(2, "Exif"))
	// iloc version 0: offset size 4, length size 4, base 0
	mkIloc := func(exifOff int) []byte {
		items := append(u16(1), u16(0)...)
		items = append(items, u16(1)...)
		items = append(items, u32(1000)...)
		items = append(items, u32(10)...)
		items = append(items, u16(2)...)
		items = append(items, u16(0)...)
		items = append(items, u16(1)...)
		items = append(items, u32(exifOff)...)
		items = append(items, u32(len(exif))...)
		return mkbox("iloc", []byte{0, 0, 0, 0}, []byte{0x44, 0x00}, u16(2), items)
	}
	ftyp := mkbox("ftyp", []byte("heic"), u32(0), []byte("heic"))
	metaLen := len(mkbox("meta", []byte{0, 0, 0, 0}, iinf, mkIloc(0)))
	exifOff := len(ftyp) + metaLen + 8 // after the mdat header
	meta := mkbox("meta", []byte{0, 0, 0, 0}, iinf, mkIloc(exifOff))
	mdat := mkbox("mdat", exif)
	return bytes.Join([][]byte{ftyp, meta, mdat}, nil)
}

func TestHEIFThumbnailFromExifItem(t *testing.T) {
	h := heif(gradient(640, 480), 3)
	c, o := Analyze(h)
	if len(c) != 1 || c[0].Edge() != 640 || o != 3 {
		t.Fatalf("cands %d o=%d", len(c), o)
	}
	p := filepath.Join(t.TempDir(), "A.HIF")
	os.WriteFile(p, h, 0o644)
	s := &Service{}
	b, err := s.Thumb(context.Background(), p, 320)
	if err != nil {
		t.Fatal(err)
	}
	if w, hh := dims(t, b); w != 320 || hh != 240 {
		t.Fatalf("%dx%d", w, hh)
	}
}

func TestHEIFWithoutEmbeddedPreviewUsesExternalDecoderUnderLimits(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "decoded.jpg")
	os.WriteFile(good, gradient(2000, 1500), 0o644)
	bin := filepath.Join(dir, "bin")
	os.MkdirAll(bin, 0o755)
	// a fake heif-dec: last argument is the output file
	os.WriteFile(filepath.Join(bin, "heif-dec"), []byte("#!/bin/sh\nfor a; do o=\"$a\"; done\ncp "+good+" \"$o\"\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	p := filepath.Join(dir, "plain.heic")
	os.WriteFile(p, append(mkbox("ftyp", []byte("heic"), u32(0)), mkbox("mdat", make([]byte, 100))...), 0o644)
	s := &Service{}
	b, err := s.Thumb(context.Background(), p, 480)
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := dims(t, b); w != 480 {
		t.Fatal("not scaled")
	}
}

func TestNoDecoderMeansNoPreviewNotAHang(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	p := filepath.Join(t.TempDir(), "plain.heic")
	os.WriteFile(p, append(mkbox("ftyp", []byte("heic"), u32(0)), mkbox("mdat", make([]byte, 100))...), 0o644)
	s := &Service{}
	if _, err := s.Thumb(context.Background(), p, 480); err != ErrNoPreview {
		t.Fatalf("%v", err)
	}
}

func TestGarbageAndBombsAreRefused(t *testing.T) {
	dir := t.TempDir()
	s := &Service{}
	g := filepath.Join(dir, "junk.jpg")
	os.WriteFile(g, bytes.Repeat([]byte{0xFF, 0xD8, 0xFF, 0x00}, 5000), 0o644)
	if _, err := s.Thumb(context.Background(), g, 480); err == nil {
		t.Fatal("garbage accepted")
	}
	// a JPEG that claims 30000 x 30000 pixels
	j := gradient(64, 64)
	for i := 0; i+9 < len(j); i++ {
		if j[i] == 0xFF && (j[i+1] == 0xC0 || j[i+1] == 0xC2) {
			binary.BigEndian.PutUint16(j[i+5:], 30000)
			binary.BigEndian.PutUint16(j[i+7:], 30000)
			break
		}
	}
	p := filepath.Join(dir, "bomb.jpg")
	os.WriteFile(p, j, 0o644)
	start := time.Now()
	if _, err := s.Thumb(context.Background(), p, 480); err == nil {
		t.Fatal("bomb accepted")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("bomb took too long to refuse")
	}
}

func TestHungWorkerIsKilledWithItsChildren(t *testing.T) {
	dir := t.TempDir()
	pidfile := filepath.Join(dir, "child.pid")
	script := filepath.Join(dir, "worker.sh")
	os.WriteFile(script, []byte("#!/bin/sh\nsleep 60 &\necho $! > "+pidfile+"\nwait\n"), 0o755)
	p := filepath.Join(dir, "a.jpg")
	os.WriteFile(p, gradient(10, 10), 0o644)
	s := &Service{Self: script, Timeout: 700 * time.Millisecond}
	start := time.Now()
	_, err := s.Thumb(context.Background(), p, 100)
	if err != ErrTimeout || time.Since(start) > 4*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
	time.Sleep(200 * time.Millisecond)
	b, _ := os.ReadFile(pidfile)
	pid := string(bytes.TrimSpace(b))
	if _, err := os.Stat("/proc/" + pid); err == nil {
		// a killed child can linger as zombie for a moment: check its state
		st, _ := os.ReadFile("/proc/" + pid + "/stat")
		if !bytes.Contains(st, []byte(") Z ")) {
			t.Fatalf("the worker's child is still running: %s", st)
		}
	}
}

func TestOnlyOneDecodeAtATimeAndBusyWhenQueueIsLong(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "slow.sh")
	os.WriteFile(script, []byte("#!/bin/sh\nsleep 1\nexit 3\n"), 0o755)
	mk := func(n string) string {
		p := filepath.Join(dir, n)
		os.WriteFile(p, gradient(10, 10), 0o644)
		return p
	}
	s := &Service{Self: script, QueueWait: 200 * time.Millisecond, Timeout: 5 * time.Second}
	a, b := mk("a.jpg"), mk("b.jpg")
	done := make(chan error, 1)
	go func() { _, err := s.Thumb(context.Background(), a, 100); done <- err }()
	time.Sleep(150 * time.Millisecond)
	if _, err := s.Thumb(context.Background(), b, 100); err != ErrBusy {
		t.Fatalf("second request while the first runs must be 'busy', got %v", err)
	}
	if err := <-done; err != ErrNoPreview {
		t.Fatalf("%v", err)
	}
}

func TestSmallPreviewComesFromCachedBigOne(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.jpg")
	os.WriteFile(p, gradient(2400, 1600), 0o644)
	s := &Service{CacheDir: filepath.Join(dir, "c")}
	if _, err := s.Thumb(context.Background(), p, 1600); err != nil {
		t.Fatal(err)
	}
	s.Self = "/nonexistent" // a worker start would now fail
	b, err := s.Thumb(context.Background(), p, 480)
	if err != nil {
		t.Fatalf("small preview should be derived from the big one: %v", err)
	}
	if w, _ := dims(t, b); w != 480 {
		t.Fatal("size")
	}
}

func TestCacheTrim(t *testing.T) {
	dir := t.TempDir()
	s := &Service{CacheDir: dir, CacheMax: 3000}
	s.init()
	for i := 0; i < 10; i++ {
		s.store(s.key("p"+string(rune('a'+i)), fakeInfo{}, 1), make([]byte, 1000))
		time.Sleep(2 * time.Millisecond)
	}
	var total int64
	filepath.Walk(dir, func(p string, i os.FileInfo, _ error) error {
		if !i.IsDir() {
			total += i.Size()
		}
		return nil
	})
	if total > 3000 {
		t.Fatalf("cache is %d bytes", total)
	}
}

type fakeInfo struct{ os.FileInfo }

func (fakeInfo) Size() int64        { return 1 }
func (fakeInfo) ModTime() time.Time { return time.Unix(1, 0) }
