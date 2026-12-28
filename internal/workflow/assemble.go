package workflow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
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
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	args := []string{"-nostdin", "-v", "error", "-n"}
	var filter, inputs strings.Builder
	mixed := slices.ContainsFunc(files, func(s Step) bool { return s.Trim.Track != (Track{}) })
	fps := 6
	for _, step := range files {
		fps = max(fps, CutRate(step.Model))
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
		if !file.Trim.Valid() {
			return "", ErrPlan
		}
		if mixed {
			continue
		}
		frames := max(14, VideoProfile(file.Model).Frames)
		fmt.Fprintf(&filter, "[%d:v:0]", i)
		if file.Trim != (Trim{}) {
			// Read the actual downloaded video. Cloud providers may return
			// a different number of frames than the generation settings.
			count, err := sourceFrames(ctx, tmp, src)
			if err != nil {
				return "", err
			}
			start, end := file.Trim.Bounds(count)
			frames = end - start
			fmt.Fprintf(&filter, "trim=start_frame=%d:end_frame=%d,", start, end)
		}
		filter.WriteString("setpts=PTS-STARTPTS")
		if fps >= 16 {
			w, h := dimensions(aspect, false)
			fmt.Fprintf(&filter, ",scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1", w, h, w, h)
		}
		if i == 0 && frames >= 6 {
			filter.WriteString(",fade=in:0:3")
		}
		if i == len(files)-1 && !IsCloud(file.Model) && frames >= 6 {
			fmt.Fprintf(&filter, ",fade=out:%d:3", frames-3)
		}
		fmt.Fprintf(&filter, ",fps=%d[v%d];", fps, i)
		fmt.Fprintf(&inputs, "[v%d]", i)
	}
	if mixed {
		args, err = mixTracks(ctx, tmp, dir, files, aspect, fps, args)
		if err != nil {
			return "", err
		}
	} else {
		fmt.Fprintf(&filter, "%sconcat=n=%d:v=1:a=0[out]", inputs.String(), len(files))
		args = append(args, "-filter_complex", filter.String(), "-map", "[out]", "-an")
	}
	// concat emits a microsecond timebase without the final frame duration.
	// Explicit output rate keeps the MP4 video and audio boundaries aligned.
	args = append(args, "-r", strconv.Itoa(fps))
	args = append(args, "-map_metadata", "-1", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-fs", fmt.Sprint(MaxMP4+1), "final.mp4")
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
	for _, f := range files {
		if id := f.Trim.Track.Voice.ID; id != "" {
			if _, err := readVoice(ctx, dir, id); err != nil {
				return "", err
			}
		}
	}
	return s.publish(dir, ".mp4", b)
}

func sourceFrames(ctx context.Context, dir, name string) (int, error) {
	probe, err := exec.LookPath("ffprobe")
	if err != nil || !filepath.IsAbs(probe) {
		return 0, ErrEditor
	}
	cmd := exec.CommandContext(ctx, probe, "-v", "error", "-protocol_whitelist", "file", "-f", "mov", "-select_streams", "v:0", "-show_entries", "stream=nb_frames", "-of", "csv=p=0", name)
	cmd.Dir = dir
	raw, err := cmd.Output()
	n, bad := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || bad != nil || n < 1 || n > 100000 {
		return 0, ErrEditor
	}
	return n, nil
}
