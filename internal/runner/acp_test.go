package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"woody/internal/agent"
)

// A real child process exercises framing, cancellation and permission
// responses without a signed-in account or a network request.
func TestACPFixture(t *testing.T) {
	mode := os.Getenv("WOODY_TEST_ACP")
	if mode == "" {
		return
	}
	if mode == "block" {
		time.Sleep(20 * time.Second)
		os.Exit(1)
	}
	in := json.NewDecoder(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	read := func() object {
		var m object
		if in.Decode(&m) != nil {
			os.Exit(2)
		}
		return m
	}
	reply := func(method string, result object) object {
		m := read()
		if m["method"] != method {
			os.Exit(3)
		}
		out.Encode(object{"jsonrpc": "2.0", "id": m["id"], "result": result})
		return m["params"].(object)
	}
	reply("initialize", object{"protocolVersion": 1})
	if mode == "probe" {
		var extra object
		if in.Decode(&extra) == nil {
			os.Exit(11)
		}
		os.Exit(0)
	}
	p := reply("session/new", object{"sessionId": "s", "modes": object{"availableModes": []object{{"id": "plan"}}}, "configOptions": []object{{"category": "model", "id": "model-choice"}, {"category": "thought_level", "id": "detail"}}})
	cwd, _ := os.Getwd()
	if p["cwd"] != cwd || len(p["mcpServers"].([]any)) != 0 {
		os.Exit(4)
	}
	if mode == "work" {
		os.WriteFile("acp-task.txt", []byte("ok"), 0600)
	} else {
		reply("session/set_mode", object{})
	}
	if mode == "inspect" {
		reply("session/set_config_option", object{"configOptions": []object{{"category": "thought_level", "id": "depth", "options": []object{{"value": "low"}, {"value": "xhigh"}, {"value": "unknown"}}}}})
		var extra object
		if in.Decode(&extra) == nil {
			os.Exit(12)
		}
		os.Exit(0)
	}
	for _, want := range []string{"model-choice:m1", "detail:high"} {
		cfg := reply("session/set_config_option", object{})
		if fmt.Sprint(cfg["configId"], ":", cfg["value"]) != want {
			os.Exit(5)
		}
	}
	msg := read()
	if msg["method"] != "session/prompt" || msg["params"].(object)["prompt"].([]any)[0].(object)["text"] != "hello" {
		os.Exit(6)
	}
	if mode == "media" || mode == "incomplete" {
		send := func(s, kind string, block any) {
			out.Encode(object{"jsonrpc": "2.0", "method": "session/update", "params": object{"sessionId": s, "update": object{"sessionUpdate": kind, "content": block, "status": "completed"}}})
		}
		private := object{"type": "image", "mimeType": "image/png", "data": "cHJpdmF0ZQ=="}
		send("other", "agent_message_chunk", private)
		send("s", "agent_thought_chunk", private)
		image := object{"type": "image", "mimeType": "image/png", "data": "aW1hZ2U="}
		send("s", "agent_message_chunk", image)
		send("s", "tool_call_update", []object{
			{"type": "content", "content": image},
			{"type": "content", "content": object{"type": "resource", "resource": object{"mimeType": "video/mp4", "blob": "bW92aWU="}}},
		})
		send("s", "agent_message_chunk", object{"type": "resource_link", "uri": "file:///private.png"})
		send("s", "agent_message_chunk", object{"type": "audio", "mimeType": "audio/wav", "data": "invalid!"})
		reason := "end_turn"
		if mode == "incomplete" {
			reason = "cancelled"
		}
		out.Encode(object{"jsonrpc": "2.0", "id": msg["id"], "result": object{"stopReason": reason}})
		os.Exit(0)
	}
	if mode == "quota" {
		out.Encode(object{"jsonrpc": "2.0", "id": msg["id"], "error": object{"code": -32603, "message": "insufficient_quota private-raw-message"}})
		os.Exit(0)
	}
	out.Encode(object{"jsonrpc": "2.0", "id": "permit", "method": "session/request_permission", "params": object{}})
	if read()["result"].(object)["outcome"].(object)["outcome"] != "cancelled" {
		os.Exit(7)
	}
	out.Encode(object{"jsonrpc": "2.0", "id": 44, "method": "fs/read_text_file", "params": object{}})
	if read()["error"] == nil {
		os.Exit(8)
	}
	for _, session := range []string{"s", "other"} {
		used := 120
		if session != "s" {
			used = 999
		}
		out.Encode(object{"jsonrpc": "2.0", "method": "session/update", "params": object{"sessionId": session, "update": object{"sessionUpdate": "usage_update", "used": used, "size": 32768}}})
	}
	for _, piece := range [][]string{{"s", "agent_thought_chunk", "secret"}, {"other", "agent_message_chunk", "foreign"}, {"s", "agent_message_chunk", "a"}, {"s", "agent_message_chunk", "b"}} {
		out.Encode(object{"jsonrpc": "2.0", "method": "session/update", "params": object{"sessionId": piece[0], "update": object{"sessionUpdate": piece[1], "content": object{"type": "text", "text": piece[2]}}}})
	}
	out.Encode(object{"jsonrpc": "2.0", "id": msg["id"], "result": object{"stopReason": "end_turn"}})
	os.Exit(0)
}

func fixtureACP(t *testing.T, mode string) ACP {
	t.Setenv("WOODY_TEST_ACP", mode)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return ACP{Binary: bin, Args: []string{"-test.run=^TestACPFixture$"}, Model: "m1", Effort: "high"}
}
func TestACPMedia(t *testing.T) {
	for _, mode := range []string{"media", "incomplete"} {
		client := fixtureACP(t, mode)
		called := false
		client.OnMedia = func(items []Media, skipped int) {
			called = true
			if len(items) != 2 || string(items[0].Data) != "image" || string(items[1].Data) != "movie" || skipped != 2 {
				t.Fatal(items, skipped)
			}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		out, err := client.Run(ctx, nil, "hello", func(string) { t.Error("non-text streamed as prose") })
		cancel()
		if called != (mode == "media") || (err == nil) != called || out != "" {
			t.Fatal(mode, called, err, out)
		}
	}
}

func TestACPConversation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	var frames []string
	client := fixtureACP(t, "chat")
	var used, size int
	client.OnUsage = func(u, s int) { used, size = u, s }
	got, err := client.Run(ctx, nil, "hello", func(part string) { frames = append(frames, part) })
	if err != nil || got != "ab" || strings.Join(frames, "/") != "a/ab" {
		t.Fatalf("reply=%q frames=%v err=%v", got, frames, err)
	}
	if used != 120 || size != 32768 {
		t.Fatal(used, size)
	}
	_, err = fixtureACP(t, "quota").Run(ctx, nil, "hello", nil)
	if agent.Issue(err) != agent.Quota || strings.Contains(err.Error(), "private-raw") {
		t.Fatalf("classification %v", err)
	}
}
func TestACPCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	_, err := fixtureACP(t, "block").Run(ctx, nil, "hello", nil)
	if err != context.DeadlineExceeded {
		t.Fatal(err)
	}
}

func TestACPProbe(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	if err := fixtureACP(t, "probe").Probe(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestACPInspect(t *testing.T) {
	levels, err := fixtureACP(t, "inspect").Inspect(t.Context())
	if err != nil || strings.Join(levels, " ") != "low xhigh" {
		t.Fatal(err, levels)
	}
}
