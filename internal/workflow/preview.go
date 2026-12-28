package workflow

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Preview is derived on demand, from a verified artifact, never from
// the prompt or a remote URL. Keep decoding work off the UI thread.
func Preview(ctx context.Context, dir *os.Root, step Step) ([]byte, error) {
	return preview(ctx, dir, step, false, -1)
}

// MotionPreview produces one bounded, silent 6 × 5 JPEG strip. The 30
// tiles represent equal fractions of the clip, including short SVD takes.
func MotionPreview(ctx context.Context, dir *os.Root, step Step) ([]byte, error) {
	return preview(ctx, dir, step, true, -1)
}

// SampleFrame uses exactly the same timestamp grid as MotionPreview but
// decodes from the original checked MP4. Never promote a JPEG thumbnail.
func SampleFrame(ctx context.Context, dir *os.Root, step Step, index int) ([]byte, error) {
	if index < 0 || index >= 30 {
		return nil, ErrOutput
	}
	return preview(ctx, dir, step, true, index)
}

func preview(ctx context.Context, dir *os.Root, step Step, motion bool, index int) ([]byte, error) {
	b, err := Read(dir, step.Output)
	if err != nil || digest(b) != step.Digest {
		return nil, ErrOutput
	}
	if !motion && filepath.Ext(step.Output) == ".png" {
		return Frame(b)
	}
	if filepath.Ext(step.Output) != ".mp4" || !completeMP4(b) {
		return nil, ErrOutput
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil || !filepath.IsAbs(bin) {
		return nil, ErrEditor
	}
	tmp, err := os.MkdirTemp("", "woody-preview-")
	if err != nil {
		return nil, ErrStore
	}
	defer os.RemoveAll(tmp)
	if os.WriteFile(filepath.Join(tmp, "clip.mp4"), b, 0600) != nil {
		return nil, ErrStore
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	// Each supported video profile has at least 14 frames. Sample the
	// entire cut, including mixed frame rates after final assembly.
	probe, err := exec.LookPath("ffprobe")
	if err != nil || !filepath.IsAbs(probe) {
		return nil, ErrEditor
	}
	field := "stream=nb_frames"
	if motion {
		field = "stream=duration"
	}
	info := exec.CommandContext(ctx, probe, "-v", "error", "-protocol_whitelist", "file", "-f", "mov", "-select_streams", "v:0", "-show_entries", field, "-of", "csv=p=0", "clip.mp4")
	info.Dir = tmp
	count, err := info.Output()
	if motion {
		duration, errDuration := strconv.ParseFloat(strings.TrimSpace(string(count)), 64)
		if err != nil || errDuration != nil || math.IsNaN(duration) || duration < .1 || duration > 600 {
			return nil, ErrEditor
		}
		if index == posterIndex {
			// Seek before decoding. A long cut should not require rendering
			// its opening half or extracting a whole contact sheet.
			filter := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,setsar=1", posterWidth, posterHeight)
			cmd := exec.CommandContext(ctx, bin, "-nostdin", "-v", "error", "-threads", "1", "-protocol_whitelist", "file", "-f", "mov", "-ss", fmt.Sprintf("%.6f", duration/2), "-i", "clip.mp4", "-map", "0:v:0", "-vf", filter, "-frames:v", "1", "-threads", "1", "-c:v", "mjpeg", "-q:v", "5", "-f", "image2pipe", "-")
			cmd.Dir = tmp
			data, err := cmd.Output()
			if err != nil || len(data) == 0 || len(data) > MaxPoster {
				return nil, ErrEditor
			}
			return data, nil
		}
		filter := fmt.Sprintf("setpts=PTS-STARTPTS,fps=30/%.6f,scale=320:180:force_original_aspect_ratio=decrease,pad=320:180:(ow-iw)/2:(oh-ih)/2,setsar=1,tpad=stop=30:stop_mode=clone,tile=6x5", duration)
		if index >= 0 {
			filter = fmt.Sprintf("setpts=PTS-STARTPTS,fps=30/%.6f,tpad=stop=30:stop_mode=clone,select=eq(n\\,%d),scale=w='min(1920,iw)':h='min(1920,ih)':force_original_aspect_ratio=decrease,setsar=1", duration, index)
			cmd := exec.CommandContext(ctx, bin, "-nostdin", "-v", "error", "-threads", "2", "-protocol_whitelist", "file", "-f", "mov", "-i", "clip.mp4", "-map", "0:v:0", "-vf", filter, "-frames:v", "1", "-threads", "1", "-c:v", "png", "-f", "image2pipe", "-")
			cmd.Dir = tmp
			out, err := cmd.Output()
			if err != nil || len(out) == 0 || len(out) > MaxPNG {
				return nil, ErrEditor
			}
			return Frame(out)
		}
		cmd := exec.CommandContext(ctx, bin, "-nostdin", "-v", "error", "-threads", "2", "-protocol_whitelist", "file", "-f", "mov", "-i", "clip.mp4", "-map", "0:v:0", "-vf", filter, "-frames:v", "1", "-threads", "1", "-c:v", "mjpeg", "-q:v", "4", "-f", "image2pipe", "-")
		cmd.Dir = tmp
		out, err := cmd.Output()
		if err != nil || len(out) == 0 || len(out) > 1500<<10 {
			return nil, ErrEditor
		}
		return out, nil
	}
	total, bad := strconv.Atoi(strings.TrimSpace(string(count)))
	if err != nil || bad != nil || total < 6 || total > 100000 {
		return nil, ErrEditor
	}
	filter := fmt.Sprintf("select='gte(n,floor((selected_n+0.5)*%d/6))',scale=360:216:force_original_aspect_ratio=decrease,pad=360:216:(ow-iw)/2:(oh-ih)/2,tile=3x2:padding=3", total)
	cmd := exec.CommandContext(ctx, bin, "-nostdin", "-v", "error", "-threads", "2", "-protocol_whitelist", "file", "-f", "mov", "-i", "clip.mp4", "-vf", filter, "-frames:v", "1", "-threads", "1", "-c:v", "png", "-f", "image2pipe", "-")
	cmd.Dir = tmp
	out, err := cmd.Output()
	if err != nil {
		return nil, ErrEditor
	}
	return Frame(out)
}
