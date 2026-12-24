package power

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func event(typ, code uint16, val int32) []byte {
	b := make([]byte, eventSize)
	binary.LittleEndian.PutUint16(b[16:], typ)
	binary.LittleEndian.PutUint16(b[18:], code)
	binary.LittleEndian.PutUint32(b[20:], uint32(val))
	return b
}

func TestPowerButtonWakes(t *testing.T) {
	if !hasBit("10000000000000 0", keyPower) || !touchDown(event(evKey, keyPower, 1)) || touchDown(event(evKey, keyPower, 0)) {
		t.Fatal("the power button must wake the box")
	}
}

func TestWatchTouch(t *testing.T) {
	root := t.TempDir()
	dev := filepath.Join(root, "dev")
	_ = os.MkdirAll(dev, 0o755)
	mk := func(n, name, abs, key string) *os.File {
		d := filepath.Join(root, "class/input", n, "device")
		_ = os.MkdirAll(filepath.Join(d, "capabilities"), 0o755)
		_ = os.WriteFile(filepath.Join(d, "name"), []byte(name+"\n"), 0o644)
		_ = os.WriteFile(filepath.Join(d, "capabilities/abs"), []byte(abs+"\n"), 0o644)
		_ = os.WriteFile(filepath.Join(d, "capabilities/key"), []byte(key+"\n"), 0o644)
		p := filepath.Join(dev, n)
		if err := syscall.Mkfifo(p, 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(p, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	touch := mk("event2", "generic ft5x06 (00)", "260800000000003", "400 0 0 0 0 0")
	_ = mk("event0", "a keyboard", "0", "7fffffff 0")
	names, downs := make(chan string, 9), make(chan int, 9)
	go WatchTouch(root, dev, func(n string) { names <- n }, func() { downs <- 1 })
	if n := <-names; n != "generic ft5x06 (00)" {
		t.Fatal(n)
	}
	_, _ = touch.Write(append(event(evAbs, absMTTrackID, 7), event(evKey, btnTouch, 1)...))
	select {
	case <-downs:
	case <-time.After(2 * time.Second):
		t.Fatal("a finger was not seen")
	}
	_, _ = touch.Write(append(event(evAbs, absMTTrackID, -1), event(evKey, btnTouch, 0)...))
	select {
	case <-downs:
		t.Fatal("lifting the finger is not a touch")
	case <-names:
		t.Fatal("a keyboard is not a touch panel")
	case <-time.After(200 * time.Millisecond):
	}
}
