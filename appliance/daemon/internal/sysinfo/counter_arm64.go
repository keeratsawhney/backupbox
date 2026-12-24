package sysinfo

func counter() (ticks, freq uint64)

// SincePower is the time in seconds since the processor's own counter started: it runs from power on (or a restart),
// also while the Pi's bootloader works and no clock of the system exists yet.
func SincePower() float64 {
	t, f := counter()
	if f == 0 {
		return 0
	}
	return float64(t) / float64(f)
}
