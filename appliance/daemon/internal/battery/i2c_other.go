//go:build !linux

package battery

import "errors"

// I2C is only available on the box (Linux).
type I2C struct{}

// OpenI2C always fails away from the box.
func OpenI2C(bus int) (*I2C, error) { return nil, errors.New("no I2C on this system") }

// ReadReg is never reached.
func (b *I2C) ReadReg(addr, reg uint8) (uint16, error) { return 0, errors.New("no I2C") }

// Close does nothing.
func (b *I2C) Close() error { return nil }
