package link

import (
	"context"
	"time"

	"woody/internal/workflow"
)

// CanvasSync never carries a command, execution permission or grant. An update
// is conditional on an exact room and version. Stale writes return the current
// document for a client-side three-way merge, including after a lost reply.
type CanvasSync struct {
	Wait, Submitted bool
	ID, Version     string
	Graph           *workflow.Canvas `json:",omitempty"`
}

// Snapshots include metadata only. An active editor requests the graph on
// first entry and on version changes. Submitted can change without edits.
type LiveCanvas struct {
	ID, Version, Author string
	Members             []string
	Slot                *CanvasSlot `json:",omitempty"`
	Items               []Output    `json:",omitempty"`
	Submitted, Applied  bool
}

func (c Client) SyncCanvas(ctx context.Context, req CanvasSync) (LiveCanvas, error) {
	var state LiveCanvas
	err := c.call(ctx, "canvas", req, &state)
	if err != nil {
		return LiveCanvas{}, err
	}
	if state.ID != req.ID || state.Version == "" || state.Applied && req.Graph == nil {
		return LiveCanvas{}, ErrConflict
	}
	if slot := state.Slot; slot != nil {
		if slot.Version != state.Version || slot.Submitted != state.Submitted || !slot.Graph.ValidDraft() {
			return LiveCanvas{}, ErrConflict
		}
	} else if req.Graph != nil || state.Version != req.Version {
		return LiveCanvas{}, ErrConflict
	}
	return state, nil
}

// Register under the same lock that compared the revision. Holding at most
// one waiting read per grant bounds idle work. Neither the host lock nor a
// cached response is held while waiting. Reauthorize before returning data.
type canvasWait struct {
	changed <-chan struct{}
	device  *Device
}

func (h *Host) waitCanvas(ctx context.Context, w canvasWait) {
	select {
	case <-ctx.Done():
	case <-w.changed:
	case <-time.After(3 * time.Second):
	}
	h.lock.Lock()
	w.device.waitingCanvas = false
	h.lock.Unlock()
}

// CanvasChanged is called under the host lock after durable publication,
// membership changes, closing the room or invalidating a credential.
func (h *Host) CanvasChanged() {
	if h.canvasChanged != nil {
		close(h.canvasChanged)
		h.canvasChanged = nil
	}
}
