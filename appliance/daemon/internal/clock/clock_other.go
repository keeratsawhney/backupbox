//go:build !linux

package clock

import (
	"errors"
	"time"
)

// KernelSynced: unknown away from the box, assume the computer's clock is right.
func KernelSynced() bool { return true }

// SetSystemTime is not allowed away from the box.
func SetSystemTime(t time.Time) error { return errors.New("cannot set the clock on this system") }
