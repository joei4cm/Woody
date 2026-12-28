package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type clipTiming struct {
	first, end        int
	audioIn, audioOut float64
	start, frames     int
}

// Derive cut boundaries from verified media rather than the duration
// requested from a provider. Normalizing each segment to a whole number of
// output frames also keeps later sound cues aligned after concatenation.
func probeClip(ctx context.Context, tmp, src string, trim Trim, fps int) (clipTiming, error) {
	var c clipTiming
	bin, err := exec.LookPath("ffprobe")
	if err != nil || !filepath.IsAbs(bin) {
		return c, ErrEditor
	}
	cmd := exec.CommandContext(ctx, bin, "-v", "error", "-protocol_whitelist", "file", "-f", "mov", "-show_entries", "stream=codec_type,duration,nb_frames", "-of", "json", src)
	cmd.Dir = tmp
	raw, err := cmd.Output()
	var probe struct {
		Streams []struct {
			Kind     string `json:"codec_type"`
			Duration string `json:"duration"`
			Frames   string `json:"nb_frames"`
		}
	}
	if err != nil || json.Unmarshal(raw, &probe) != nil {
		return c, ErrEditor
	}
	sound := false
	for _, stream := range probe.Streams {
		if stream.Kind == "audio" {
			sound = true
		}
		if stream.Kind != "video" || c.frames > 0 {
			continue
		}
		duration, e := strconv.ParseFloat(stream.Duration, 64)
		count, bad := strconv.Atoi(stream.Frames)
		if bad != nil || count < 1 || count > 100000 || e != nil || !(duration > 0 && duration <= 600) {
			return c, ErrEditor
		}
		c.first, c.end = trim.Bounds(count)
		c.audioIn = duration * float64(c.first) / float64(count)
		c.audioOut = duration * float64(c.end) / float64(count)
		c.frames = max(1, int(math.Round((c.audioOut-c.audioIn)*float64(fps))))
	}
	if c.frames == 0 {
		return c, ErrEditor
	}
	if trim.Track.Gain > 0 && !sound {
		return c, ErrAudioTrack
	}
	return c, nil
}

// Each clip can contribute an inset, its original sound and an independently
// positioned PCM take. Only main clips extend the movie. All filenames are
// generated in a private directory and every filter value is bounded numeric.
func mixTracks(ctx context.Context, tmp string, dir *os.Root, files []Step, aspect string, fps int, args []string) ([]string, error) {
	timeline := make([]clipTiming, len(files))
	total, mains := 0, 0
	for i, file := range files {
		timing, err := probeClip(ctx, tmp, fmt.Sprintf("in%d.mp4", i), file.Trim, fps)
		if err != nil {
			return nil, err
		}
		if file.Trim.Track.Width == 0 {
			timing.start = total
			total += timing.frames
			mains++
		}
		timeline[i] = timing
	}
	if total < 1 {
		return nil, ErrPlan
	}
	var filter, main, tracks strings.Builder
	w, h := dimensions(aspect, false)
	at := func(percent int) int { return total * percent / 100 }
	for i, file := range files {
		layer := file.Trim.Track
		width, height := w, h
		if layer.Width > 0 {
			width, height = w*layer.Width/200*2, h*layer.Width/200*2
			timeline[i].start = at(layer.Start)
		} else {
			fmt.Fprintf(&main, "[v%d]", i)
		}
		c := timeline[i]
		fmt.Fprintf(&filter, "[%d:v:0]trim=start_frame=%d:end_frame=%d,setpts=PTS-STARTPTS,scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=%d,tpad=stop_mode=clone:stop=%d,trim=end_frame=%d", i, c.first, c.end, width, height, width, height, fps, c.frames, c.frames)
		if layer.Width > 0 {
			fmt.Fprintf(&filter, ",setpts=PTS+%d", c.start)
		}
		fmt.Fprintf(&filter, "[v%d];", i)
	}
	fmt.Fprintf(&filter, "%sconcat=n=%d:v=1:a=0[base];", main.String(), mains)
	out := "base"
	for i, file := range files {
		layer := file.Trim.Track
		if layer.Width == 0 {
			continue
		}
		x, y := "0", "0"
		if layer.Corner%2 == 1 {
			x = "W-w"
		}
		if layer.Corner >= 2 {
			y = "H-h"
		}
		if m := layer.Motion; m.Enabled {
			timing := timeline[i]
			visible := min(timing.frames, total-timing.start)
			x = overlayAxis("W-w", m.From.X, m.Via.X, m.To.X, m.At, timing.start, visible, fps)
			y = overlayAxis("H-h", m.From.Y, m.Via.Y, m.To.Y, m.At, timing.start, visible, fps)
		}
		next := fmt.Sprintf("overlay%d", i)
		fmt.Fprintf(&filter, "[%s][v%d]overlay=x=%s:y=%s:eof_action=pass:repeatlast=0[%s];", out, i, x, y, next)
		out = next
	}
	sound := 0
	seconds := func(frame int) float64 { return float64(frame) / float64(fps) }
	lane := func(input, offset, gain int, begin, end float64) {
		fmt.Fprintf(&filter, "[%d:a:0]asetpts=PTS-STARTPTS,atrim=start=%.8f:end=%.8f,asetpts=PTS-STARTPTS,aresample=48000,aformat=channel_layouts=stereo,volume=%.2f,adelay=%dS:all=1[a%d];", input, begin, end, float64(gain)/100, int64(offset)*48000/int64(fps), sound)
		fmt.Fprintf(&tracks, "[a%d]", sound)
		sound++
	}
	next := len(files)
	for i, file := range files {
		c, t := timeline[i], file.Trim.Track
		if t.Gain > 0 {
			lane(i, c.start, t.Gain, c.audioIn, c.audioOut)
		}
		v := t.Voice
		if v.ID == "" || v.Gain == 0 {
			continue
		}
		data, err := readVoice(ctx, dir, v.ID)
		if err != nil {
			return nil, err
		}
		name := fmt.Sprintf("dub%d.wav", i)
		if os.WriteFile(filepath.Join(tmp, name), data, 0600) != nil {
			return nil, ErrStore
		}
		duration, err := voiceDuration(ctx, tmp, name)
		if err != nil {
			return nil, err
		}
		args = append(args, "-protocol_whitelist", "file", "-f", "wav", "-i", name)
		lane(next, at(v.Start), v.Gain, duration*float64(v.In)/100, duration*float64(100-v.Out)/100)
		next++
	}
	if sound > 0 {
		fmt.Fprintf(&filter, "%samix=inputs=%d:normalize=0,alimiter=limit=0.95:level=0:latency=1,apad,atrim=end=%.8f[mix]", tracks.String(), sound, seconds(total))
	}
	args = append(args, "-filter_complex_threads", "2", "-filter_complex", strings.TrimSuffix(filter.String(), ";"), "-map", "["+out+"]")
	if sound > 0 {
		args = append(args, "-map", "[mix]", "-c:a", "aac", "-b:a", "160k")
	} else {
		args = append(args, "-an")
	}
	return append(args, "-t", fmt.Sprintf("%.8f", seconds(total))), nil
}

func voiceDuration(ctx context.Context, tmp, name string) (float64, error) {
	bin, err := exec.LookPath("ffprobe")
	if err != nil || !filepath.IsAbs(bin) {
		return 0, ErrEditor
	}
	cmd := exec.CommandContext(ctx, bin, "-v", "error", "-protocol_whitelist", "file", "-f", "wav", "-select_streams", "a:0", "-show_entries", "stream=duration", "-of", "csv=p=0", name)
	cmd.Dir = tmp
	raw, err := cmd.Output()
	sec, bad := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	if err != nil || bad != nil || !(sec > 0 && sec <= 3600) {
		return 0, ErrAudioTrack
	}
	return sec, nil
}
