//go:build linux

package battery

import (
	"fmt"
	"os"
	"syscall"
)

// I2C reads registers through /dev/i2c-N (needs `dtparam=i2c_arm=on` and the i2c-dev module).
type I2C struct{ f *os.File }

// OpenI2C opens /dev/i2c-<bus>.
func OpenI2C(bus int) (*I2C, error) {
	f, err := os.OpenFile(fmt.Sprintf("/dev/i2c-%d", bus), os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return &I2C{f: f}, nil
}

const i2cSlave = 0x0703

// ReadReg writes the register pointer and reads two bytes (big endian).
func (b *I2C) ReadReg(addr, reg uint8) (uint16, error) {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, b.f.Fd(), i2cSlave, uintptr(addr)); e != 0 {
		return 0, e
	}
	if _, err := b.f.Write([]byte{reg}); err != nil {
		return 0, err
	}
	buf := make([]byte, 2)
	if _, err := b.f.Read(buf); err != nil {
		return 0, err
	}
	return uint16(buf[0])<<8 | uint16(buf[1]), nil
}

// Close the bus.
func (b *I2C) Close() error { return b.f.Close() }
