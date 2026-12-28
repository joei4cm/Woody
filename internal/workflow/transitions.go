package workflow

import (
	"fmt"
	"strings"
)

// Transition belongs to an incoming main clip. Tenths is a requested
// duration in 100 ms steps, quantized to the output frame rate at export.
// The zero value preserves old timelines and their cache keys.
type Transition struct {
	Style  string
	Tenths int
}

const (
	Dissolve = "dissolve"
	PushLeft = "push-left"
	DipBlack = "dip-black"
)

func (t Transition) valid(width int) bool {
	if t == (Transition{}) {
		return true
	}
	return width == 0 && (t.Style == Dissolve || t.Style == PushLeft || t.Style == DipBlack) && t.Tenths >= 2 && t.Tenths <= 20
}

// CutRate is the contribution of one video to the output frame rate.
// Export and the timeline both use the highest rate among connected clips.
func CutRate(model string) int {
	if IsCloud(model) {
		return 24
	}
	if VideoProfile(model).Wan {
		return 16
	}
	return 6
}

// Keep the final incoming frame clear, even for clips shorter than the
// requested effect. A single-frame clip can only be a hard cut.
func (t Transition) Frames(total, fps int) int {
	if t.Style == "" || total < 2 || fps < 1 {
		return 0
	}
	return min(total-1, max(1, (t.Tenths*fps+5)/10))
}

// Each transition blends against a held outgoing frame, not against time
// borrowed from a neighboring clip. Absolute voice cues and inset timing
// remain stable, as does the length of a chain of consecutive transitions.
// Only allowlisted filters and verified numeric timing go into FFmpeg.
func transitionInputs(graph *strings.Builder, files []Step, times []clipTiming, w, h, fps int) string {
	var inputs strings.Builder
	previous := -1
	for i, file := range files {
		track := file.Trim.Track
		if track.Width > 0 {
			continue
		}
		clip := fmt.Sprintf("v%d", i)
		t := track.Transition
		n := t.Frames(times[i].frames, fps)
		if n > 0 {
			switch previous {
			case -1:
				fmt.Fprintf(graph, "color=c=black:s=%dx%d:r=%d,trim=end_frame=%d[hold%d];", w, h, fps, n+1, i)
			default:
				fmt.Fprintf(graph, "[tail%d]trim=start_frame=%d,loop=loop=%d:size=1:start=0,setpts=N,fps=%d[hold%d];", previous, times[previous].frames-1, n, fps, i)
			}
			hold := fmt.Sprintf("hold%d", i)
			effect := "fade"
			switch t.Style {
			case PushLeft:
				effect = "slideleft"
			case DipBlack:
				// Give the dip an explicit black frame at the midpoint. The
				// built-in fadeblack uses a version-dependent threshold.
				if n >= 2 {
					fmt.Fprintf(graph, "[%s]fade=t=out:s=0:n=%d[down%d];[%s]fade=t=in:s=%d:n=%d[up%d];", hold, n/2, i, clip, n/2, n-n/2, i)
					hold, clip = fmt.Sprintf("down%d", i), fmt.Sprintf("up%d", i)
				}
			}
			fmt.Fprintf(graph, "[%s][%s]xfade=transition=%s:duration=%.8f:offset=0,trim=end_frame=%d,setpts=PTS-STARTPTS[blend%d];", hold, clip, effect, float64(n)/float64(fps), times[i].frames, i)
			clip = fmt.Sprintf("blend%d", i)
		}
		// Split only if the next main layer consumes a held frame. An unbound
		// split output would fail the filtergraph, or needlessly buffer frames.
		for j := i + 1; j < len(files); j++ {
			next := files[j].Trim.Track
			if next.Width != 0 {
				continue
			}
			if next.Transition.Frames(times[j].frames, fps) > 0 {
				fmt.Fprintf(graph, "[%s]split=2[body%d][tail%d];", clip, i, i)
				clip = fmt.Sprintf("body%d", i)
			}
			break
		}
		fmt.Fprintf(&inputs, "[%s]", clip)
		previous = i
	}
	return inputs.String()
}
