package cloud

import (
	"math/rand"
	"testing"
)

func TestQuickXor(t *testing.T) { // values of Microsoft's own code
	for in, want := range map[string]string{"": "AAAAAAAAAAAAAAAAAAAAAAAAAAA=", "\x4a": "SgAAAAAAAAAAAAAAAQAAAAAAAAA=", "\xb5\xb4": "taAFAAAAAAAAAAAAAgAAAAAAAAA="} {
		var q quickXor
		q.Write([]byte(in))
		if q.base64() != want {
			t.Fatalf("%x: %s", in, q.base64())
		}
	}
	d := make([]byte, 5000)
	rand.New(rand.NewSource(1)).Read(d)
	var a, b quickXor
	a.Write(d)
	for i := 0; i < len(d); i += 37 {
		b.Write(d[i:min(i+37, len(d))])
	}
	// the plain way: bit by bit
	var v [20]byte
	for i, c := range d {
		for k := 0; k < 8; k++ {
			if c>>k&1 == 1 {
				at := (i*11 + k) % 160
				v[at/8] ^= 1 << (at % 8)
			}
		}
	}
	if a != b || a.v != v {
		t.Fatal("wrong")
	}
}
