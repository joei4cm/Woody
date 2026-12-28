package link

import (
	"context"
	"time"
	"woody/internal/workflow"
)

// FetchAudio never falls back to a file download. Only an advertised host
// should be asked; the binary prefix rejects legacy visual preview replies.
func (c Client) FetchAudio(ctx context.Context, item Output, window workflow.AudioWindow) ([]byte, error) {
	if !item.Valid() || item.Format != "mp4" && item.Format != "wav" || !window.Valid() {
		return nil, ErrConflict
	}
	for attempt := 0; ; attempt++ {
		var packet []byte
		err := c.call(ctx, "node-preview", OutputRead{ID: item.ID, Digest: item.Digest, Audio: &window}, &packet)
		if err == nil {
			if !window.ValidPacket(packet) {
				return nil, ErrConflict
			}
			return packet, nil
		}
		if err != errPreviewBusy || attempt == 3 {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After((160 * time.Millisecond) << attempt):
		}
	}
}
