package forge

import (
	"testing"
	"woody/internal/agent"
	"woody/internal/team"
)

func TestEvidenceBoundToReview(t *testing.T) {
	c, _, issue := setupLoop(t)
	home := t.TempDir()
	d, e := c.Delivery(home, 7)
	if e != nil {
		t.Fatal(e)
	}
	d.Jobs = []Assignment{{Member: "dev", Scope: "a", Goal: "implement", Criteria: "first\nsecond"}}
	b := &team.Batch{Relay: true, Jobs: []team.Job{{Member: "dev", Goal: "implement", Scope: "a", Worker: issueAgent{"a"}}}}
	ctx := t.Context()
	if _, e = c.Run(ctx, &d, *issue, b, agent.Verification{Command: "true"}, ""); e != nil {
		t.Fatal(e)
	}
	d, e = c.Delivery(home, 7)
	if e != nil || len(d.Evidence) != 2 || d.Evidence[0].Files[0] != "a" || d.Evidence[1].Criterion != "second" {
		t.Fatal(d, e)
	}
	if e = c.CommitReviewed(ctx, &d, []bool{true}); e != ErrReview {
		t.Fatal("partial signoff", e)
	}
	issue.Body = "changed"
	ok := []bool{true, true}
	if e = c.CommitReviewed(ctx, &d, ok); e != ErrStale {
		t.Fatal("issue drift", e)
	}
	issue.Body = ""
	d.Evidence[1].Member = "different"
	if e = c.CommitReviewed(ctx, &d, ok); e == nil {
		t.Fatal("accepted altered attribution")
	}
	d, _ = c.Delivery(home, 7)
	if e = c.CommitReviewed(ctx, &d, ok); e != nil {
		t.Fatal(e)
	}
	d, _ = c.Delivery(home, 7)
	if !d.Evidence[1].Accepted || d.Phase != Committed || git(ctx, d.Path(), "rev-parse", d.Head+"^{tree}") != d.Tree {
		t.Fatal(d)
	}
}
