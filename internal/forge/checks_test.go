package forge

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestCIRevisionGates(t *testing.T) {
	c, pr, _ := setupLoop(t)
	ctx := t.Context()
	p := *pr
	h := p.Head.SHA
	base := c.api
	status, conclusion, name := "completed", "success", "unit"
	var reviews []Comment
	var writes []string
	total := 1
	c.api = func(ctx context.Context, path string, in, out any) error {
		var v any
		switch {
		case strings.Contains(path, "/check-runs?"):
			var runs []any
			if name != "" {
				runs = append(runs, map[string]string{"name": name, "status": status, "conclusion": conclusion, "head_sha": h})
			}
			v = map[string]any{"check_runs": runs, "total_count": total}
		case strings.Contains(path, "/status?"):
			v = map[string]any{"sha": h, "total_count": 0}
		case strings.Contains(path, "/reviews?"):
			v = reviews
		case strings.HasSuffix(path, "/merge"):
			body := in.(putBody)
			if body["sha"] != h || body["merge_method"] != "squash" {
				t.Fatal(in)
			}
			writes = append(writes, "merge")
			v = map[string]any{"merged": true, "sha": h}
		case strings.HasSuffix(path, "/reviews"):
			body := in.(map[string]any)
			if body["commit_id"] != h || body["event"] != Approve {
				t.Fatal(in)
			}
			writes = append(writes, "approve")
			v = map[string]any{"id": 47}
		default:
			return base(ctx, path, in, out)
		}
		data, _ := json.Marshal(v)
		return json.Unmarshal(data, out)
	}
	expected, e := c.Report(ctx, p)
	if e != nil || !expected.Passed || expected.Blocked || expected.Reviewed {
		t.Fatal(expected, e)
	}
	if e = c.Merge(ctx, p); e != ErrReview {
		t.Fatal(e)
	}
	denied := func() {
		t.Helper()
		if _, err := c.WaitApproval(ctx, p, expected, "", nil); err == nil || len(writes) > 0 {
			t.Fatal(err, writes)
		}
	}
	name = ""
	denied()
	total = 0
	denied()
	name, total = "other", 1
	denied()
	name, conclusion = "unit", "failure"
	denied()
	conclusion = "success"
	pr.Base.SHA = strings.Repeat("1", 40)
	denied()
	pr.Base = p.Base
	pr.Head.SHA = strings.Repeat("2", 40)
	denied()
	pr.Head = p.Head
	pr.Mergeable = nil
	denied()
	pr.Mergeable = p.Mergeable
	reviews = []Comment{{State: "CHANGES_REQUESTED", User: User{"bob"}, Commit: h}}
	denied()
	reviews = nil
	self := p
	self.User.Login = c.Login
	if _, err := c.WaitApproval(ctx, self, expected, "", nil); err == nil {
		t.Fatal("self approval")
	}
	for _, state := range []string{"in_progress", "completed"} {
		status = state
		sub, cancel := context.WithCancel(ctx)
		_, err := c.WaitApproval(sub, p, expected, "", func(Report) { cancel() })
		cancel()
		if !errors.Is(err, context.Canceled) || len(writes) > 0 {
			t.Fatal(err, writes)
		}
	}
	if _, e = c.WaitApproval(ctx, p, expected, "", nil); e != nil {
		t.Fatal(e)
	}
	reviews = []Comment{{State: "APPROVED", User: User{"bob"}, Commit: strings.Repeat("3", 40)}}
	if e = c.Merge(ctx, p); e != ErrReview {
		t.Fatal(e)
	}
	reviews[0].Commit = h
	if e = c.Merge(ctx, p); e != nil || strings.Join(writes, ",") != "approve,merge" {
		t.Fatal(e, writes)
	}
}
