package cloud

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"io"
	"os"
)

func hashFile(p string, h io.Writer) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.CopyBuffer(struct{ io.Writer }{h}, struct{ io.Reader }{f}, make([]byte, 1<<20))
	return err
}

func md5Of(p string) (string, error) {
	h := md5.New()
	err := hashFile(p, h)
	return hex.EncodeToString(h.Sum(nil)), err
}

// blockHash is Dropbox's content hash: SHA-256 over the SHA-256 of every 4 MiB.
type blockHash struct {
	all, cur hash.Hash
	n        int
}

func newBlockHash() *blockHash { return &blockHash{all: sha256.New(), cur: sha256.New()} }

func (b *blockHash) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		k := min(len(p), 4<<20-b.n)
		b.cur.Write(p[:k])
		if b.n += k; b.n == 4<<20 {
			b.close()
		}
		p = p[k:]
	}
	return total, nil
}

func (b *blockHash) close() { b.all.Write(b.cur.Sum(nil)); b.cur.Reset(); b.n = 0 }

func (b *blockHash) hex() string {
	if b.n > 0 {
		b.close()
	}
	return hex.EncodeToString(b.all.Sum(nil))
}

func blocksOf(p string) (string, error) {
	h := newBlockHash()
	err := hashFile(p, h)
	return h.hex(), err
}

// quickXor is OneDrive's hash: every byte is XORed into 160 bits, 11 bits further each time, and the length at the end.
type quickXor struct {
	v [20]byte
	n uint64
}

func (q *quickXor) Write(p []byte) (int, error) {
	// bytes that are 160 apart land on the same bits, so they are put together first
	var c [160]byte
	at := int(q.n % 160)
	for _, b := range p {
		c[at] ^= b
		if at++; at == 160 {
			at = 0
		}
	}
	for i, b := range c {
		bit := i * 11 % 160
		w := uint16(b) << (bit % 8)
		q.v[bit/8] ^= byte(w)
		q.v[(bit/8+1)%20] ^= byte(w >> 8)
	}
	q.n += uint64(len(p))
	return len(p), nil
}

func (q *quickXor) base64() string {
	v := q.v
	var l [8]byte
	binary.LittleEndian.PutUint64(l[:], q.n)
	for i := range l {
		v[12+i] ^= l[i]
	}
	return base64.StdEncoding.EncodeToString(v[:])
}

func xorOf(p string) (string, error) {
	var q quickXor
	err := hashFile(p, &q)
	return q.base64(), err
}

// QuickXor and ContentHash are the hashes OneDrive and Dropbox show.
func QuickXor(d []byte) string { var q quickXor; q.Write(d); return q.base64() }

func ContentHash(d []byte) string { h := newBlockHash(); h.Write(d); return h.hex() }
