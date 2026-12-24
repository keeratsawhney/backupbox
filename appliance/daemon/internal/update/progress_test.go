package update

import "testing"

func TestRaucPercent(t *testing.T) {
	for l, want := range map[string]int64{" 40% Copying image to rootfs.1": 40, "100% Installing done.": 100, "installing": -1, "LastError: 5% broken": -1} {
		got, ok := raucPercent(l)
		if !ok {
			got = -1
		}
		if int64(got) != want {
			t.Errorf("%q: %v", l, got)
		}
	}
}
