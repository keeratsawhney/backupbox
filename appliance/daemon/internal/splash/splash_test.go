package splash

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func at(b []byte, f Format, x, y int) [4]byte {
	o := y*f.Stride + x*f.BPP/8
	var r [4]byte
	copy(r[:], b[o:])
	return r
}

func TestRenderPaintsBackgroundTitleAndBar(t *testing.T) {
	f := Format{W: 800, H: 480, BPP: 32, Stride: 3200}
	b, err := Render(f, Look{Name: "Backup Box"}, "Starting network", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 3200*480 {
		t.Fatal("size", len(b))
	}
	if got := at(b, f, 2, 2); got != [4]byte{0x15, 0x11, 0x0f, 0xff} {
		t.Fatalf("background (B,G,R,X): %v", got)
	}
	sageSeen, barDone, barTodo := false, false, false
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			switch at(b, f, x, y) {
			case [4]byte{0x90, 0xaf, 0xa9, 0xff}:
				sageSeen = true
				if y > 330 && x < 400 {
					barDone = true
				}
			case [4]byte{0x35, 0x2e, 0x2a, 0xff}:
				if x > 400 && y > 330 {
					barTodo = true
				}
			}
		}
	}
	if !sageSeen || !barDone || !barTodo {
		t.Fatalf("title/progress missing: %v %v %v", sageSeen, barDone, barTodo)
	}
}

func TestNoBarWithoutPercentAnd565(t *testing.T) {
	f := Format{W: 320, H: 240, BPP: 16}
	b, err := Render(f, Look{Name: "x"}, "", -1)
	if err != nil || len(b) != 640*240 {
		t.Fatal(err, len(b))
	}
	if _, err := Render(Format{W: 10, H: 10, BPP: 8}, Look{Name: "x"}, "", -1); err == nil {
		t.Fatal("8 bit accepted")
	}
}

func TestPaintReadsSysfsAndWritesDevice(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "virtual_size"), []byte("64,32\n"), 0o644)
	os.WriteFile(filepath.Join(d, "bits_per_pixel"), []byte("32\n"), 0o644)
	os.WriteFile(filepath.Join(d, "stride"), []byte("256\n"), 0o644)
	dev := filepath.Join(d, "fb0")
	os.WriteFile(dev, nil, 0o644)
	if err := Paint(dev, d, Look{Name: "BBX"}, "Hello", 10); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(dev); st.Size() != 256*32 {
		t.Fatal("wrote", st.Size())
	}
	if err := Paint(dev, filepath.Join(d, "none"), Look{Name: "x"}, "", -1); err == nil {
		t.Fatal("missing sysfs must be an error")
	}
}

func TestLogoIsDrawnAndTheChoiceIsRead(t *testing.T) {
	f := Format{W: 800, H: 480, BPP: 32, Stride: 3200}
	b, err := Render(f, Look{Logo: "yws"}, "", 20)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for y := 0; y < 400; y++ {
		for x := 0; x < f.W; x++ {
			if at(b, f, x, y) == [4]byte{0x90, 0xaf, 0xa9, 0xff} {
				n++
			}
		}
	}
	if n < 10000 || n > 100000 {
		t.Fatalf("logo pixels: %d", n)
	}
	p := filepath.Join(t.TempDir(), "s.json")
	if l := ReadLook(p); l.Logo != "yws" {
		t.Fatal("without settings the logo must show", l)
	}
	_ = os.WriteFile(p, []byte(`{"box_name":"Studio 1","logo":"none","brightness":50}`), 0o600)
	if l := ReadLook("/nonexistent", p); l.Logo != "none" || l.Name != "Studio 1" {
		t.Fatal(l)
	}
	_ = os.WriteFile(p, []byte(`{"brightness":50}`), 0o600) // settings from before this version
	if l := ReadLook(p); l.Logo != "yws" || l.Name != "Backup Box" {
		t.Fatal(l)
	}
}

func TestAnimationBeginsAndEndsWithThePlainPicture(t *testing.T) {
	for _, f := range []Format{{W: 800, H: 480, BPP: 32, Stride: 3264}, {W: 480, H: 320, BPP: 16}} {
		look := Look{Name: "x", Logo: "yws"}
		a, err := NewAnim(f, look, 5)
		if err != nil {
			t.Fatal(err)
		}
		first := append([]byte{}, a.Buf...)
		a.Frame(0, 5)
		if !bytes.Equal(first, a.Buf) {
			t.Fatal("jumps at the beginning")
		}
		a.Frame(0.8, 40)
		if bytes.Equal(first, a.Buf) {
			t.Fatal("does not move")
		}
		s := a.F.Stride
		if !bytes.Equal(first[:a.Top*s], a.Buf[:a.Top*s]) || !bytes.Equal(first[a.End*s:], a.Buf[a.End*s:]) {
			t.Fatal("draws outside its rows")
		}
		a.Frame(0, 80)
		if want, _ := Render(f, look, "", 80); !bytes.Equal(want, a.Buf) {
			t.Fatal("jumps at the end")
		}
	}
	if _, err := NewAnim(Format{W: 800, H: 480, BPP: 32}, Look{Logo: "none"}, 5); err == nil {
		t.Fatal("no logo, but animated")
	}
}

func BenchmarkFrame(b *testing.B) {
	a, _ := NewAnim(Format{W: 800, H: 480, BPP: 32}, Look{Logo: "yws"}, 5)
	for i := 0; i < b.N; i++ {
		a.Frame(0.8, 40)
	}
}
