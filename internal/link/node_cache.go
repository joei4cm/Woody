package link

import (
	"context"
	"time"
	"woody/internal/workflow"
)

// NodeCache describes only outputs accessible from this revision. Output
// IDs have no meaning outside their device grant and current canvas.
type NodeCache struct {
	Hit           bool
	PreviousMatch bool `json:",omitempty"`
	Shared        bool `json:",omitempty"`
	Reason        string
	LastReason    string `json:",omitempty"`
	Bytes         int64
	Results       []Output `json:",omitempty"`
}

// NodePreview is prepared under the host lock. Decoding must run outside
// the lock, and authorization is rechecked under it before returning bytes.
type NodePreview struct {
	Render  func(context.Context) ([]byte, error)
	Current func() bool
}

type previewRequest struct {
	NodePreview
	device *Device
}

// A bounded contact sheet keeps the reply below the protocol's
// 2 MiB JSON limit. One active decoder per host, never on a polling path.
func (h *Host) renderNodePreview(ctx context.Context, p previewRequest) (int, any) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	img, err := p.Render(ctx)
	h.lock.Lock()
	defer h.lock.Unlock()
	h.previewActive = false
	if h.closed || !p.device.CanReceiveDraft() {
		return 403, nil
	}
	if ctx.Err() != nil || !p.Current() {
		return 409, nil
	}
	if err == workflow.ErrEditor {
		return 422, "请检查 FFmpeg 和 FFprobe"
	}
	if err != nil || len(img) == 0 || len(img) > 1500<<10 {
		return 409, nil
	}
	return 200, img
}

func (c Client) FetchNodePreview(ctx context.Context, item Output) ([]byte, error) {
	return c.FetchPreview(ctx, item, false)
}

func (c Client) FetchPreview(ctx context.Context, item Output, motion bool) ([]byte, error) {
	if !item.Valid() || item.Format != "mp4" {
		return nil, ErrConflict
	}
	var img []byte
	if err := c.call(ctx, "node-preview", OutputRead{ID: item.ID, Digest: item.Digest, Motion: motion}, &img); err != nil {
		return nil, err
	}
	if motion {
		if len(img) > 1500<<10 {
			return nil, ErrConflict
		}
		return img, nil
	}
	return workflow.Frame(img)
}

// FetchPoster never fetches an original, not even for PNGs. Call only on
// hosts that advertise NodePosters; legacy hosts return a contact sheet.
func (c Client) FetchPoster(ctx context.Context, item Output) ([]byte, error) {
	if !item.Valid() || item.Format != "png" && item.Format != "mp4" {
		return nil, ErrConflict
	}
	var data []byte
	// Two paired devices may open a board simultaneously. Retry only
	// explicit decoder contention, never a stale grant or a failed render.
	for attempt := 0; ; attempt++ {
		err := c.call(ctx, "node-preview", OutputRead{ID: item.ID, Digest: item.Digest, Poster: true}, &data)
		if err == nil {
			break
		}
		if err != errPreviewBusy {
			return nil, err
		}
		if attempt >= 3 {
			return nil, ErrConflict
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After((150 * time.Millisecond) << attempt):
		}
	}
	if len(data) == 0 || len(data) > workflow.MaxPoster {
		return nil, ErrConflict
	}
	return data, nil
}
