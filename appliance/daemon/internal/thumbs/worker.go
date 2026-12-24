package thumbs

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// WorkerMain is the entry of "bbxd thumb-worker <file> <edge>". It limits itself first, then works.
// Exit codes: 0 ok (JPEG on stdout), 3 no embedded preview and no decoder, 5 unsupported type, 1 error.
func WorkerMain(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: thumb-worker <file> <edge>")
		return 1
	}
	limitSelf()
	edge, _ := strconv.Atoi(args[1])
	if edge <= 0 || edge > 4000 {
		edge = 480
	}
	b, err := makePreview(args[0], edge)
	switch err {
	case nil:
		os.Stdout.Write(b)
		return 0
	case ErrNoPreview:
		return 3
	case ErrUnsupported:
		return 5
	}
	fmt.Fprintln(os.Stderr, err)
	return 1
}

func limitSelf() {
	if v, _ := strconv.ParseInt(os.Getenv("BBX_MEM"), 10, 64); v > 0 {
		// RLIMIT_DATA, not RLIMIT_AS: the Go runtime reserves a lot of address space it never touches, which an
		// address-space limit counts; the data limit counts what is really allocated (and is inherited by heif-dec / ffmpeg).
		syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: uint64(v), Max: uint64(v)})
	}
	if v, _ := strconv.ParseInt(os.Getenv("BBX_CPU"), 10, 64); v > 0 {
		syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{Cur: uint64(v), Max: uint64(v) + 2})
	}
	syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, 19) // the lowest priority: the UI and copies come first
}

func kindOf(path string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(path), ".")) {
	case "jpg", "jpeg", "png":
		return "image"
	case "heic", "heif", "hif", "avif":
		return "heif"
	case "mp4", "mov", "m4v", "mts", "m2ts", "mxf", "mkv", "3gp", "mpg", "mpeg", "avi", "webm":
		return "video"
	case "gif", "webp", "bmp":
		return "other-image"
	case "txt", "xml", "xmp", "json", "log":
		return "unsupported"
	}
	return "raw" // everything else with an embedded preview: tiff based RAW, CR3, RAF, ...
}

func makePreview(path string, edge int) ([]byte, error) {
	switch kindOf(path) {
	case "unsupported":
		return nil, ErrUnsupported
	case "video", "other-image":
		return externalFrame(path, edge)
	}
	data, err := ReadLimited(path)
	if err != nil {
		return nil, err
	}
	cands, orient := Analyze(data)
	if len(cands) > 0 {
		pick := cands[len(cands)-1]
		for _, c := range cands {
			if c.Edge() >= edge {
				pick = c
				break
			}
		}
		// a picture that is smaller than what was asked for is of no use for the sharp preview, but better than nothing
		if pick.Edge() >= 2*edge && pick.Edge() > 3000 {
			if q := quickDecode(pick.Data, edge); q != nil {
				if b, err := Render(q, edge, orient, 82); err == nil {
					return b, nil
				}
			}
		}
		return Render(pick.Data, edge, orient, 82)
	}
	if kindOf(path) == "image" && bytes.HasPrefix(data, []byte("\x89PNG")) {
		return Render(data, edge, 1, 82)
	}
	if kindOf(path) == "heif" {
		return externalHeif(path, edge)
	}
	return nil, ErrNoPreview
}

// quickDecode lets ffmpeg decode a camera-sized JPEG at 1/2, 1/4 or 1/8 of its size: several times faster, and with
// much less memory, than decoding all of it. nil: do it the normal way.
func quickDecode(jp []byte, edge int) []byte {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil
	}
	w, h, ok := jpegDims(jp)
	if !ok {
		return nil
	}
	n := 0
	for n < 3 && max(w, h)>>(n+1) >= edge {
		n++
	}
	if n == 0 {
		return nil
	}
	var out bytes.Buffer
	c := exec.Command(bin, "-v", "error", "-noautorotate", "-lowres", strconv.Itoa(n), "-f", "mjpeg", "-i", "pipe:0", "-frames:v", "1",
		"-c:v", "mjpeg", "-q:v", "2", "-f", "image2pipe", "pipe:1")
	c.Stdin, c.Stdout = bytes.NewReader(jp), &out
	if err := runBounded(c, 15*time.Second); err != nil {
		return nil
	}
	if gw, gh, ok := jpegDims(out.Bytes()); !ok || max(gw, gh) < edge || (gw > gh) != (w > h) {
		return nil
	}
	return out.Bytes()
}

// externalHeif decodes with libheif's heif-dec (limits are inherited from this worker).
func externalHeif(path string, edge int) ([]byte, error) {
	bin, err := exec.LookPath("heif-dec")
	if err != nil {
		return nil, ErrNoPreview
	}
	tmp, err := os.MkdirTemp("", "bbxheif")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "o.jpg")
	if err := runBounded(exec.Command(bin, "-q", "80", path, out), 35*time.Second); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(out)
	if err != nil {
		// heif-dec numbers multi-image files o-1.jpg
		m, _ := filepath.Glob(filepath.Join(tmp, "o*.jpg"))
		if len(m) == 0 {
			return nil, ErrNoPreview
		}
		b, err = os.ReadFile(m[0])
		if err != nil {
			return nil, err
		}
	}
	return Render(b, edge, 1, 82)
}

func externalFrame(path string, edge int) ([]byte, error) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, ErrNoPreview
	}
	var out bytes.Buffer
	c := exec.Command(bin, "-v", "error", "-nostdin", "-threads", "1", "-ss", "1", "-i", path, "-frames:v", "1",
		"-vf", fmt.Sprintf("scale='min(%d,iw)':-2", edge), "-f", "image2pipe", "-c:v", "mjpeg", "-")
	c.Stdout = &out
	if err := runBounded(c, 30*time.Second); err != nil || out.Len() == 0 {
		// a very short clip has no frame at 1 s: try the first frame
		out.Reset()
		c = exec.Command(bin, "-v", "error", "-nostdin", "-threads", "1", "-i", path, "-frames:v", "1",
			"-vf", fmt.Sprintf("scale='min(%d,iw)':-2", edge), "-f", "image2pipe", "-c:v", "mjpeg", "-")
		c.Stdout = &out
		if err := runBounded(c, 30*time.Second); err != nil || out.Len() == 0 {
			return nil, ErrNoPreview
		}
	}
	return out.Bytes(), nil
}

// runBounded runs a command in its own process group and kills the group at the limit.
func runBounded(c *exec.Cmd, limit time.Duration) error {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := c.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		<-done
		return fmt.Errorf("stopped after %v", limit)
	}
}
