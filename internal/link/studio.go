package link

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"time"

	"woody/internal/workflow"
)

type Repair struct {
	Remedy                workflow.Remedy `json:",omitzero"`
	Suggested             bool            `json:",omitempty"`
	Incident              workflow.Incident
	Advice                string `json:",omitempty"`
	Checking, Unavailable bool   `json:",omitempty"`
}
type Launch struct {
	// Opaque handles for A, B and the assembled cut in this device's inbox.
	Takes        [3]string            `json:",omitzero"`
	Trial        workflow.Trial       `json:",omitzero"`
	Quality      workflow.Quality     `json:",omitzero"`
	Repair       Repair               `json:",omitzero"`
	ResumeToken  string               `json:",omitempty"`
	WaitToken    string               `json:",omitempty"`
	Nodes        [2]NodeProgress      `json:",omitzero"`
	Budget       workflow.CloudBudget `json:",omitzero"`
	UploadEnd    bool                 `json:",omitempty"`
	Providers    string               `json:",omitempty"`
	CloudNodes   int                  `json:",omitempty"`
	UploadFrame  bool                 `json:",omitempty"`
	CacheHits    int                  `json:",omitempty"`
	ID, Title    string
	Created      time.Time
	Steps, Done  int
	State        string
	Video, Image bool
}

// CanvasSlot holds only a draft explicitly shared with this grant. Its
// version is independent of chat history, execution and other devices.
type CanvasSlot struct {
	Version   string
	Graph     workflow.Canvas
	Submitted bool
}

type CanvasPeer struct{ ID, Name string }
type CanvasOffer struct {
	ID, From string
	Graph    workflow.Canvas
}

// Never project a host path, private prompt, ComfyUI ID or another grant's history.
type StudioView struct {
	PairPreview                     bool              `json:",omitempty"`
	TrialSupport                    bool              `json:",omitempty"`
	CurveSupport, TransitionSupport bool              `json:",omitempty"`
	AudioPreview                    bool              `json:",omitempty"`
	ReferenceSupport                bool              `json:",omitempty"`
	References                      []ReferenceCard   `json:",omitempty"`
	KeyframeSupport                 bool              `json:",omitempty"`
	TrackSupport                    bool              `json:",omitempty"`
	NodePosters                     bool              `json:",omitempty"`
	Planner, PlannerName            string            `json:",omitempty"`
	Story                           *CanvasSlot       `json:",omitempty"`
	MaterialSupport                 bool              `json:",omitempty"`
	Materials                       []Output          `json:",omitempty"`
	BudgetSupport                   bool              `json:",omitempty"`
	MotionPreview                   bool              `json:",omitempty"`
	RecentRuns                      []Launch          `json:",omitempty"`
	Incremental                     bool              `json:",omitempty"`
	NodeCache                       map[int]NodeCache `json:",omitempty"`
	AutoSeeds                       map[int]int64     `json:",omitempty"`
	Cached                          []int             `json:",omitempty"`
	MultiCanvas                     bool              `json:",omitempty"`
	Boards                          []LiveCanvas      `json:",omitempty"`
	Live                            *LiveCanvas       `json:",omitempty"`
	CanvasPeers                     []CanvasPeer      `json:",omitempty"`
	Incoming                        *CanvasOffer      `json:",omitempty"`
	Canvas                          *CanvasSlot       `json:",omitempty"`
	LoRAs, Controls                 []string          `json:",omitempty"`
	Items                           []Output
	Plans                           []Launch
	Models                          []string
	Active, Problem                 string
}

type Output struct {
	ID, Format, Digest string
	Created            time.Time
	Size               int
}

const OutputBlock = 384 << 10

type OutputRead struct {
	Audio      *workflow.AudioWindow `json:",omitempty"`
	Poster     bool                  `json:",omitempty"`
	Motion     bool                  `json:",omitempty"`
	ID, Digest string
	Offset     int
}

func (o Output) Valid() bool {
	limit := 0
	switch o.Format {
	case "md", "ics":
		limit = 256 << 10
	case "png", "wav":
		limit = 16 << 20
	case "mp4":
		limit = 96 << 20
	}
	_, err := hex.DecodeString(o.Digest)
	return o.Size > 0 && o.Size <= limit && len(o.Digest) == 64 && err == nil && ticketID.MatchString(o.ID)
}

// FetchOutput streams to a private staging file. Each block re-checks the
// grant. Do not reveal the file to a picker until the digest matches.
func (c Client) FetchOutput(ctx context.Context, o Output, w io.Writer, progress func(int)) error {
	if !o.Valid() {
		return ErrConflict
	}
	hash := sha256.New()
	dst := io.MultiWriter(w, hash)
	for off := 0; off < o.Size; {
		var data []byte
		if err := c.call(ctx, "output", OutputRead{ID: o.ID, Digest: o.Digest, Offset: off}, &data); err != nil {
			return err
		}
		if len(data) != min(OutputBlock, o.Size-off) {
			return ErrConflict
		}
		if _, err := dst.Write(data); err != nil {
			return err
		}
		off += len(data)
		if progress != nil {
			progress(off)
		}
	}
	if hex.EncodeToString(hash.Sum(nil)) != o.Digest {
		return ErrConflict
	}
	return ctx.Err()
}
