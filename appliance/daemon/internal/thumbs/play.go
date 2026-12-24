package thumbs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The browser of the box has no video decoder, and the box has no loudspeaker: so ffmpeg decodes, and the page shows
// the pictures one after the other (without sound).

// PlayFPS is the number of pictures per second sent to the page.
const PlayFPS = 25

// VideoInfo is what the player has to know before it starts.
type VideoInfo struct {
	Seconds float64 `json:"seconds"`
	Width   int     `json:"width"`
	Height  int     `json:"height"`
	Codec   string  `json:"codec"`
}

var (
	durRe = regexp.MustCompile(`Duration: (\d+):(\d+):([\d.]+)`)
	vidRe = regexp.MustCompile(`Stream #.*Video: (\w+).*?(\d{2,5})x(\d{2,5})`)
)

func parseVideoInfo(s string) (VideoInfo, bool) {
	var v VideoInfo
	if m := durRe.FindStringSubmatch(s); m != nil {
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		sec, _ := strconv.ParseFloat(m[3], 64)
		v.Seconds = float64(h*3600+mi*60) + sec
	}
	m := vidRe.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	v.Codec = m[1]
	v.Width, _ = strconv.Atoi(m[2])
	v.Height, _ = strconv.Atoi(m[3])
	return v, true
}

func decoder(ctx context.Context, user func(*exec.Cmd), args ...string) (*exec.Cmd, error) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, ErrUnsupported
	}
	c := exec.CommandContext(ctx, bin, append([]string{"-hide_banner", "-nostdin"}, args...)...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if user != nil {
		user(c)
	}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	return c, nil
}

func (s *Service) asUser(c *exec.Cmd) {
	if s.UID != 0 {
		c.SysProcAttr.Credential = &syscall.Credential{Uid: s.UID, Gid: s.GID}
	}
}

// Info reads length, size and format of a video.
func (s *Service) Info(ctx context.Context, path string) (VideoInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	c, err := decoder(ctx, s.asUser, "-i", path)
	if err != nil {
		return VideoInfo{}, err
	}
	out, _ := c.CombinedOutput() // it always "fails": there is no output file
	v, ok := parseVideoInfo(string(out))
	if !ok {
		return v, ErrUnsupported
	}
	return v, nil
}

// Play writes the video from the given second on as JPEG pictures ("multipart", each with its length) at the speed of
// the film, until it ends or ctx is done. Only one film plays at a time: a new one stops the old one.
func (s *Service) Play(ctx context.Context, path string, from float64, edge int, w io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if s.playing != nil {
		s.playing()
	}
	s.playing = cancel
	s.mu.Unlock()
	v, err := s.Info(ctx, path)
	if err != nil {
		return err
	}
	args := []string{"-v", "error", "-skip_loop_filter", "all"}
	if v.Width*v.Height > 1920*1088 {
		args = append(args, "-skip_frame", "noref") // 4K and more: leave out the pictures that no other one needs
	}
	args = append(args, "-ss", strconv.FormatFloat(from, 'f', 2, 64), "-re", "-i", path, "-an", "-sn", "-dn", "-map", "0:v:0",
		"-vf", fmt.Sprintf("scale=w=%d:h=%d:force_original_aspect_ratio=decrease:force_divisible_by=2:flags=fast_bilinear,fps=%d,format=yuvj420p", edge, edge, PlayFPS),
		"-c:v", "mjpeg", "-q:v", "5", "-flush_packets", "1", "-f", "mpjpeg", "pipe:1")
	c, err := decoder(ctx, s.asUser, args...)
	if err != nil {
		return err
	}
	var e strings.Builder
	c.Stdout, c.Stderr = w, &e
	if err := c.Start(); err != nil {
		return err
	}
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, c.Process.Pid, 5) // a backup and the screen come first
	err = c.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return errors.New(strings.TrimSpace(e.String()))
	}
	return nil
}
