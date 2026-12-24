//go:build !arm64

package sysinfo

// SincePower is only known on the box.
func SincePower() float64 { return 0 }
