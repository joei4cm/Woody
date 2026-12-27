package workflow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var ErrEditor = errors.New("ffmpeg unavailable or failed")

// Only accept clips produced by the preceding video nodes. A generated
// prompt cannot supply executable arguments, a playlist or a URL.
func (s *Step) assemble(ctx context.Context, dir *os.Root, files []Step) (string, error) {
	return s.assembleAspect(ctx, dir, files, "")
}
func (s *Step) assembleAspect(ctx context.Context, dir *os.Root, files []Step, aspect string) (string, error) {
	if len(files) < 2 || len(files) > MaxIdeas {
		return "", ErrPlan
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil || !filepath.IsAbs(bin) {
		return "", ErrEditor
	}
	tmp, err := os.MkdirTemp("", "woody-edit-")
	if err != nil {
		return "", ErrStore
	}
	defer os.RemoveAll(tmp)
	args := []string{"-nostdin", "-v", "error", "-n"}
	var filter, inputs strings.Builder
	fps := 6
	for _, step := range files {
		if IsCloud(step.Model) {
			fps = 24
			break
		}
		if VideoProfile(step.Model).Wan {
			fps = 16
		}
	}
	for i, file := range files {
		name := file.Output
		if filepath.Ext(name) != ".mp4" {
			return "", ErrOutput
		}
		b, err := Read(dir, name)
		if err != nil || digest(b) != file.Digest || !completeMP4(b) {
			return "", ErrOutput
		}
		src := fmt.Sprintf("in%d.mp4", i)
		if os.WriteFile(filepath.Join(tmp, src), b, 0600) != nil {
			return "", ErrStore
		}
		args = append(args, "-protocol_whitelist", "file", "-f", "mov", "-i", src)
		fmt.Fprintf(&filter, "[%d:v:0]setpts=PTS-STARTPTS", i)
		if fps >= 16 {
			w, h := dimensions(aspect, false)
			fmt.Fprintf(&filter, ",scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1", w, h, w, h)
		}
		if i == 0 {
			filter.WriteString(",fade=in:0:3")
		}
		if i == len(files)-1 && !IsCloud(file.Model) {
			fmt.Fprintf(&filter, ",fade=out:%d:3", max(14, VideoProfile(file.Model).Frames)-3)
		}
		fmt.Fprintf(&filter, ",fps=%d[v%d];", fps, i)
		fmt.Fprintf(&inputs, "[v%d]", i)
	}
	fmt.Fprintf(&filter, "%sconcat=n=%d:v=1:a=0[out]", inputs.String(), len(files))
	args = append(args, "-filter_complex", filter.String(), "-map", "[out]", "-an", "-map_metadata", "-1", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-fs", fmt.Sprint(MaxMP4+1), "final.mp4")
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = tmp
	if cmd.Run() != nil {
		return "", ErrEditor
	}
	dest := filepath.Join(tmp, "final.mp4")
	info, err := os.Stat(dest)
	if err != nil || info.Size() > MaxMP4 {
		return "", ErrOutput
	}
	b, err := os.ReadFile(dest)
	if err != nil {
		return "", ErrStore
	}
	return s.publish(dir, ".mp4", b)
}
