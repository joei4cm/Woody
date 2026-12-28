package assets

import (
	"context"
	"io"
)

// The framework reads on a dedicated decoder goroutine, about a second
// ahead. Hand off the next window without reopening the output at seams.
// Waiting for another window never blocks the UI or the audio mixer.
type mixStream struct {
	ctx                 context.Context
	next                chan soundBlock
	current             soundBlock
	start, total, index int
}

func (d *mixStream) SampleRate() int { return mixRate }
func (d *mixStream) Channels() int   { return 1 }
func (d *mixStream) Len() int64      { return int64(d.total - d.start) }
func (d *mixStream) SetPosition(frame int64) error {
	// A scrub replaces this stream, so no need to retain discarded windows.
	i := d.start + int(frame)
	if frame < 0 || frame > d.Len() || !d.current.covers(i) {
		return io.EOF
	}
	d.index = i
	return nil
}
func (d *mixStream) Read(buf []float32) (int, error) {
	if d.index >= d.total || d.ctx.Err() != nil {
		return 0, io.EOF
	}
	if !d.current.covers(d.index) {
		select {
		case <-d.ctx.Done():
			return 0, io.EOF
		case b := <-d.next:
			if !b.covers(d.index) {
				return 0, io.ErrUnexpectedEOF
			}
			d.current = b
		}
	}
	n := copy(buf, d.current.samples[d.index-d.current.start:])
	d.index += n
	return n, nil
}
