package app

import (
	"strings"
	"testing"
)

func TestCameraNames(t *testing.T) {
	for in, want := range map[string]string{"camera": "", "Camera2": "camera2", "camera-A7M4": "a7m4", "camera_r6ii": "r6ii", "camera fx3": "fx3"} {
		if got, ok := cameraName(in); !ok || got != want {
			t.Fatal(in, got, ok)
		}
	}
	for _, in := range []string{"", "cameraman", "bbx", "camera-", "camera-../x", "camera-a/b", "camera-a.b"} {
		if _, ok := cameraName(in); ok {
			t.Fatal(in)
		}
	}
	a := newEnv(t).a
	d, ok := a.backupDevice()
	if !ok {
		t.Fatal("no drive")
	}
	p, err := a.cameraInbox("camera-a7m4").Dir()
	if err != nil || !strings.HasPrefix(p, d.Mount+"/Camera/") || !strings.HasSuffix(p, "/a7m4") {
		t.Fatal(p, err)
	}
}
