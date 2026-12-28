package workflow

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
)

func TestNodeProgressCloudReceipt(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	dir := versionRoot(t, t.TempDir())
	r := Routine{Wired: true, State: Running, Image: Soul, CloudApproved: true, Steps: []Step{{Idea: Idea{Tool: "shot", Text: "coast"}}}}
	c := Cloud{}.WithHiggsfield("private-key")
	pic := cloudPNG(t)
	submissions := 0
	c.transport = cloudHTTP(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/higgsfield-ai/soul/v2/standard":
			submissions++
			return cloudResponse(200, `{"request_id":"private-receipt"}`)
		case "/requests/private-receipt/status":
			if ctx.Err() == nil {
				return cloudResponse(200, `{"status":"queued"}`)
			}
			return cloudResponse(200, `{"status":"completed","images":[{"url":"https://static.example.org/pic"}]}`)
		case "/pic":
			return cloudResponse(200, pic)
		}
		t.Fatal(req.URL.Path)
		return nil, ErrCloud
	})
	var stages []string
	engine := Local().WithCloud(c).Track(func(p Progress) {
		if p.Ordinal != 1 || p.ID != "" || p.Total != 0 || p.Value != 0 || p.Preview != nil {
			t.Fatal("invalid event", p)
		}
		stages = append(stages, p.Stage)
		if p.Stage == StageQueue {
			stop()
		}
	})
	save := func(Routine) error { return nil }
	if err := Run(ctx, dir, &r, engine, save); !errors.Is(err, context.Canceled) || r.Steps[0].Pending == nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), dir, &r, engine, save); err != nil || submissions != 1 || !slices.Equal(stages, []string{StageSubmit, StageWait, StageQueue, StageWait, StageReceive}) {
		t.Fatal(err, stages, submissions)
	}
}

func TestNodeProgressTrialScopes(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var events []Progress
	e := Local().Track(func(p Progress) { events = append(events, p) })
	left, right := e.forNode(ctx, 2), e.forNode(t.Context(), 3)
	left.cloud.waiting("running")
	right.cloud.waiting("queued")
	stop()
	left.stage(StageReceive)
	right.cloud.waiting("unknown-private-state")
	if len(events) != 3 || events[0].Ordinal != 2 || events[0].Stage != StageGenerate || events[1].Ordinal != 3 || events[1].Stage != StageQueue || events[2].Ordinal != 3 || events[2].Stage != StageWait {
		t.Fatal(events)
	}
}
