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
	Compare           bool   `json:",omitempty"`
	Meta              string `json:",omitempty"`
	Track, History    bool   `json:",omitempty"`
	Node              int    `json:",omitempty"`
	Presence, Preview string `json:",omitempty"`
	Wait, Submitted   bool
	ID, Version       string
	Graph             *workflow.Canvas `json:",omitempty"`
}

// CanvasEditor contains no credential, raw cursor or draft text. Node is a
// stable ID in this board, not the displayed ordinal.
type CanvasEditor struct {
	Name        string
	Node, Color int
}

type CanvasComment struct {
	ID, Author, Text string
	Node             int
	Created          time.Time
	Resolved         bool
}

type CanvasRevision struct {
	Label                         string `json:",omitempty"`
	Pinned                        bool   `json:",omitempty"`
	Version, Author, RestoredFrom string
	Created                       time.Time
	Nodes                         int
}

// Snapshots include metadata only. An active editor requests the graph on
// first entry and on version changes. Submitted can change without edits.
type LiveCanvas struct {
	OriginID            string            `json:",omitempty"`
	Comparison          *CanvasComparison `json:",omitempty"`
	NodeCache           map[int]NodeCache `json:",omitempty"`
	AutoSeeds           map[int]int64     `json:",omitempty"`
	Cached              []int             `json:",omitempty"`
	CommentsUnchanged   bool              `json:",omitempty"`
	Enhanced, Pinned    bool              `json:",omitempty"`
	Meta, Origin, Label string            `json:",omitempty"`
	Runs                []int             `json:",omitempty"`
	Comments            []CanvasComment   `json:",omitempty"`
	Name, Presence      string            `json:",omitempty"`
	Editors             []CanvasEditor    `json:",omitempty"`
	History             []CanvasRevision  `json:",omitempty"`
	Preview             *CanvasSlot       `json:",omitempty"`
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
	if preview := state.Preview; preview != nil && (req.Preview == "" || preview.Version != req.Preview || !preview.Graph.ValidDraft()) || preview == nil && req.Preview != "" {
		return LiveCanvas{}, ErrConflict
	}
	if req.Compare {
		v := state.Comparison
		if v == nil || v.BranchID != req.ID || v.BranchVersion != req.Version || v.BranchVersion != state.Version || v.BranchMeta != state.Meta || v.OriginID == "" || v.OriginID != state.OriginID || v.OriginID == v.BranchID || v.OriginVersion == "" || !v.Origin.ValidDraft() || !v.Branch.ValidDraft() || !v.Keep.ValidDraft() || !v.Take.ValidDraft() {
			return LiveCanvas{}, ErrConflict
		}
	} else if state.Comparison != nil {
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
	w.device.waitingCanvas = ""
	h.lock.Unlock()
}

// CanvasChanged is called under the host lock after durable publication,
// membership changes, closing the room or invalidating a credential.
func (h *Host) CanvasChanged(boards ...string) {
	if len(boards) == 0 {
		for id, signal := range h.canvasChanged {
			close(signal)
			delete(h.canvasChanged, id)
		}
		return
	}
	for _, id := range boards {
		if signal := h.canvasChanged[id]; signal != nil {
			close(signal)
			delete(h.canvasChanged, id)
		}
	}
}
