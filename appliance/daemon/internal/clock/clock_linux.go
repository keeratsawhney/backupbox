//go:build linux

package clock

import (
	"syscall"
	"time"
)

// KernelSynced reports whether the kernel clock is synchronised (an NTP client has set it).
func KernelSynced() bool {
	var tx syscall.Timex
	state, err := syscall.Adjtimex(&tx)
	if err != nil {
		return false
	}
	const staUnsync = 0x0040
	return state != 5 /* TIME_ERROR */ && tx.Status&staUnsync == 0
}

// SetSystemTime sets the system clock (needs root).
func SetSystemTime(t time.Time) error {
	tv := syscall.NsecToTimeval(t.UnixNano())
	return syscall.Settimeofday(&tv)
}
