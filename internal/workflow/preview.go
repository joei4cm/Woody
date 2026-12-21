package workflow

import (
	"context"
	"fmt"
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
	b, err := Read(dir, step.Output)
	if err != nil || digest(b) != step.Digest {
		return nil, ErrOutput
	}
	if filepath.Ext(step.Output) == ".png" {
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
	info := exec.CommandContext(ctx, probe, "-v", "error", "-protocol_whitelist", "file", "-f", "mov", "-select_streams", "v:0", "-show_entries", "stream=nb_frames", "-of", "csv=p=0", "clip.mp4")
	info.Dir = tmp
	count, err := info.Output()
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
