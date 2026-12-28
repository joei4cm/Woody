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
	"time"
)

// Quality records sampled technical signals, never media, paths or prompt text.
// Checked with zero Samples means the check could not complete.
type Quality struct {
	Checked, Audio, ExpectedAudio, Assembled bool
	Width, Height, Millis, Samples           int
	Black, White, Still, DriftMS             int
}

func (q Quality) Risk() int {
	if q.Samples == 0 {
		return 0
	}
	risk := 0
	if q.Black+q.White >= 25 {
		risk += q.Black + q.White
	}
	if q.Still >= 75 {
		risk += q.Still / 2
	}
	if q.ExpectedAudio && !q.Audio {
		risk += 100
	}
	if q.DriftMS > 150 {
		risk += 30
	}
	return risk
}

func measure(q Quality, frames []byte) Quality {
	const area = 96 * 54
	n := len(frames) / area
	if n < 2 || n > 24 || len(frames)%area != 0 {
		return q
	}
	q.Samples = n
	for i := 0; i < n; i++ {
		sum, delta := 0, 0
		for j, v := range frames[i*area : (i+1)*area] {
			sum += int(v)
			if i > 0 {
				u := frames[(i-1)*area+j]
				delta += int(max(u, v) - min(u, v))
			}
		}
		if sum < area*10 {
			q.Black++
		}
		if sum > area*245 {
			q.White++
		}
		if i > 0 && delta*10 < area*12 {
			q.Still++
		}
	}
	q.Black, q.White, q.Still = q.Black*100/n, q.White*100/n, q.Still*100/(n-1)
	return q
}

func Assess(ctx context.Context, dir *os.Root, s Step) Quality {
	q := Quality{Checked: true}
	if filepath.Ext(s.Output) != ".mp4" {
		return q
	}
	data, err := Read(dir, s.Output)
	if err != nil || digest(data) != s.Digest || !completeMP4(data) {
		return q
	}
	probe, err := exec.LookPath("ffprobe")
	if err != nil || !filepath.IsAbs(probe) {
		return q
	}
	ff, err := exec.LookPath("ffmpeg")
	if err != nil || !filepath.IsAbs(ff) {
		return q
	}
	tmp, err := os.MkdirTemp("", "woody-qc-")
	if err != nil {
		return q
	}
	defer os.RemoveAll(tmp)
	if os.WriteFile(filepath.Join(tmp, "clip.mp4"), data, 0600) != nil {
		return q
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, probe, "-v", "error", "-protocol_whitelist", "file", "-f", "mov", "-show_entries", "stream=codec_type,width,height,start_time,duration", "-of", "json", "clip.mp4")
	cmd.Dir = tmp
	b, err := cmd.Output()
	var result struct {
		Streams []struct {
			CodecType     string `json:"codec_type"`
			Duration      string
			StartTime     string `json:"start_time"`
			Width, Height int
		}
	}
	if err != nil || json.Unmarshal(b, &result) != nil {
		return q
	}
	var v, a, vs, as float64
	for _, s := range result.Streams {
		d, _ := strconv.ParseFloat(s.Duration, 64)
		start, _ := strconv.ParseFloat(s.StartTime, 64)
		if s.CodecType == "video" && q.Width == 0 {
			q.Width, q.Height, v, vs = s.Width, s.Height, d, start
		}
		if s.CodecType == "audio" && !q.Audio {
			q.Audio, a, as = true, d, start
		}
	}
	if !(v > 0 && v <= 600) || min(q.Width, q.Height) <= 0 || max(q.Width, q.Height) > 8192 {
		return q
	}
	q.Millis = int(math.Round(v * 1000))
	if q.Audio {
		q.DriftMS = -1
	}
	if a > 0 {
		q.DriftMS = int(math.Round(1000 * max(math.Abs(as-vs), math.Abs(as+a-vs-v))))
	}
	filter := fmt.Sprintf("setpts=PTS-STARTPTS,fps=24/%.6f,scale=96:54,format=gray", v)
	cmd = exec.CommandContext(ctx, ff, "-nostdin", "-v", "error", "-threads", "1", "-protocol_whitelist", "file", "-f", "mov", "-i", "clip.mp4", "-map", "0:v:0", "-vf", filter, "-frames:v", "24", "-threads", "1", "-pix_fmt", "gray", "-f", "rawvideo", "pipe:1")
	cmd.Dir = tmp
	frames, err := cmd.Output()
	if err != nil {
		return q
	}
	return measure(q, frames)
}

func (r *Routine) InspectFinal(ctx context.Context, dir *os.Root) {
	if len(r.Steps) == 0 {
		return
	}
	s := r.Steps[len(r.Steps)-1]
	if s.Tool == "video" && r.Trial.Pick != 0 {
		r.Quality = r.Trial.Grades[0]
		if r.Trial.Pick == r.Trial.B {
			r.Quality = r.Trial.Grades[1]
		}
	} else if s.Tool == "video" || s.Tool == "join" {
		r.Quality = Assess(ctx, dir, s)
		r.Quality.Assembled = s.Tool == "join"
		for _, i := range s.Inputs {
			t := r.Steps[i].Trim.Track
			if s.Tool == "join" && (t.Gain > 0 || t.Voice.Gain > 0) {
				r.Quality.ExpectedAudio = true
			}
		}
	}
}
