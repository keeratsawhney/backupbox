//go:build !linux

package power

// WatchTouch does nothing away from the box.
func WatchTouch(sys, dev string, found func(name string), down func()) {}
