package workflow

import "slices"

// MaskHistory is transient. Store only the two values the brush owns, so
// restoring a stroke cannot change the selected model, seed or ControlNet.
type MaskState struct {
	Mask    string
	Denoise float64
}

func (s Sampling) Mark() MaskState { return MaskState{s.Mask, s.Denoise} }
func (s *Sampling) Remember(stack []MaskState) []MaskState {
	return append(slices.Clone(stack[max(0, len(stack)-19):]), s.Mark())
}
func (s *Sampling) RestoreMask(from, to *[]MaskState) {
	if len(*from) == 0 {
		return
	}
	*to = s.Remember(*to)
	i := len(*from) - 1
	prev := (*from)[i]
	*from = (*from)[:i]
	s.Mask, s.Denoise = prev.Mask, prev.Denoise
}
func (s *Sampling) InvertMask() {
	mask, ok := DecodeMask(s.Mask)
	if !ok {
		return
	}
	for i := range mask {
		mask[i] = ^mask[i]
	}
	s.Mask = mask.Encode()
	if s.Mask == "" {
		s.Denoise = 0
	} else if s.Denoise == 0 {
		s.Denoise = .75
	}
}
