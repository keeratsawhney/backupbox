package power

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Input event types and codes of the kernel (linux/input-event-codes.h).
const (
	evKey        = 1
	evAbs        = 3
	btnTouch     = 0x14a
	keyPower     = 116 // the button on the Pi: it wakes the box as well
	absMTTrackID = 0x39
	eventSize    = 24 // struct input_event on 64-bit
)

// touchDown tells whether the events hold a finger that was just put on the panel.
func touchDown(b []byte) bool {
	for ; len(b) >= eventSize; b = b[eventSize:] {
		typ, code, val := binary.LittleEndian.Uint16(b[16:]), binary.LittleEndian.Uint16(b[18:]), int32(binary.LittleEndian.Uint32(b[20:]))
		if typ == evKey && (code == btnTouch || code == keyPower) && val == 1 || typ == evAbs && code == absMTTrackID && val >= 0 {
			return true
		}
	}
	return false
}

// isTouch: the device reports fingers (multi-touch positions, or an absolute position with BTN_TOUCH) or is the power button.
func isTouch(sysDir string) bool {
	keys := readTrim(filepath.Join(sysDir, "device/capabilities/key"))
	return hasBit(readTrim(filepath.Join(sysDir, "device/capabilities/abs")), 0x35) || hasBit(keys, btnTouch) || hasBit(keys, keyPower)
}

// hasBit reads a kernel bit list: 64-bit words in hex, the highest first.
func hasBit(list string, bit int) bool {
	w := strings.Fields(list)
	i := len(w) - 1 - bit/64
	if i < 0 {
		return false
	}
	v, err := strconv.ParseUint(w[i], 16, 64)
	return err == nil && v>>(bit%64)&1 == 1
}

// WatchTouch calls down for every finger put on a touch panel, straight from the kernel: waking the box must not
// depend on the browser. A panel that comes later is found too. It never returns.
func WatchTouch(sys, dev string, found func(name string), down func()) {
	var mu sync.Mutex
	open := map[string]bool{}
	for {
		ds, _ := filepath.Glob(filepath.Join(sys, "class/input/event*"))
		for _, d := range ds {
			d, n := d, filepath.Base(d)
			mu.Lock()
			known := open[n]
			mu.Unlock()
			if known || !isTouch(d) {
				continue
			}
			f, err := os.Open(filepath.Join(dev, n))
			if err != nil {
				continue
			}
			mu.Lock()
			open[n] = true
			mu.Unlock()
			found(readTrim(filepath.Join(d, "device/name")))
			go func() {
				b := make([]byte, 64*eventSize)
				for {
					k, err := f.Read(b)
					if err != nil {
						break
					}
					if touchDown(b[:k]) {
						down()
					}
				}
				f.Close()
				mu.Lock()
				delete(open, n)
				mu.Unlock()
			}()
		}
		time.Sleep(10 * time.Second)
	}
}
