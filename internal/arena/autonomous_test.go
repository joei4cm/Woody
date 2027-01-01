package arena

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestDriversAgentOffline(t *testing.T) {
	if os.Getenv("WOODY_TEST_DRIVERS") != "1" {
		t.Skip("requires three locally tagged CLI images")
	}
	drivers := DiscoverDrivers(t.Context())
	if len(drivers) != 3 {
		t.Fatal(drivers)
	}
	for _, d := range drivers {
		t.Run(d.ID, func(t *testing.T) {
			actions := []ToolAction{{Tool: "search", Query: "func Add"}, {Tool: "read", Path: "sum.go"}, {Tool: "edit", Edits: []ToolEdit{{"sum.go", "a-b", "a+b"}}}, {Tool: "test"}, {Tool: "edit", Edits: []ToolEdit{{"sum.go", "a+b", "a + b"}}}}
			count := 0
			err := d.RunAgent(t.Context(), "worker", "请修复求和。\nFiles: sum.go", func(ctx context.Context, guide string) (ToolAction, error) {
				if len(guide) < 1 || count >= len(actions) {
					t.Fatal("invalid request")
				}
				return actions[count], nil
			}, func(ctx context.Context, a ToolAction) (string, bool, error) {
				if !reflect.DeepEqual(actions[count], a) {
					t.Fatal("different action")
				}
				count++
				return "已读取文件\n" + strings.Repeat("sum.go ", 1200), count == len(actions), nil
			})
			if err != nil || count != len(actions) {
				t.Fatal(err, count)
			}
		})
	}
}

func TestDriverAgentGrants(t *testing.T) {
	const req = "{\"system\":\"style\",\"prompt\":\"task\"}\n"
	const step = "{\"action\":{\"tool\":\"read\",\"path\":\"sum.go\"}}\n"
	const end = "{\"result\":\"done\"}\n"
	for _, tc := range []struct {
		frames             string
		decisions, actions int
		success            bool
	}{
		{req + step + end, 1, 1, true}, {req + step + req, 1, 1, false}, {req + step + end + end, 1, 1, false},
		{req + strings.Replace(step, "sum.go", ".env", 1), 1, 0, false}, {req + req, 1, 0, false},
		{strings.Replace(req, "task", "new", 1), 0, 0, false}, {req + step, 1, 1, false},
		{strings.Repeat(req+step, AgentTurns+1), AgentTurns, AgentTurns, false},
	} {
		calls, runs := 0, 0
		var out bytes.Buffer
		err := (Driver{ID: "codex"}).agentExchange(t.Context(), "model", "task", func(context.Context, string) (ToolAction, error) {
			calls++
			return ToolAction{Tool: "read", Path: "sum.go"}, nil
		}, func(context.Context, ToolAction) (string, bool, error) {
			runs++
			return "ok", tc.decisions == 1, nil
		}, &out, strings.NewReader(tc.frames))
		if calls != tc.decisions || runs != tc.actions || (err == nil) != tc.success {
			t.Errorf("%+v calls %d tools %d err %v", tc, calls, runs, err)
		}
	}
}
