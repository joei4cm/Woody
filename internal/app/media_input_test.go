package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/discover"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

// Run the test binary as a standalone ACP peer. Echo only a correctly
// formed image block; do not touch the project or contact a provider.
func TestImagePeer(t *testing.T) {
	if os.Getenv("WOODY_MEDIA_PEER") == "" {
		return
	}
	dec, enc := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	type object = map[string]any
	for _, method := range []string{"initialize", "session/new", "session/prompt"} {
		var msg object
		if dec.Decode(&msg) != nil || msg["method"] != method {
			os.Exit(2)
		}
		var result object
		switch method {
		case "initialize":
			result = object{"protocolVersion": 1, "agentCapabilities": object{"promptCapabilities": object{"image": true}}}
		case "session/new":
			result = object{"sessionId": "test"}
		case "session/prompt":
			parts := msg["params"].(object)["prompt"].([]any)
			if len(parts) != 2 || parts[0].(object)["type"] != "text" || strings.Contains(parts[0].(object)["text"].(string), "private-source") {
				os.Exit(3)
			}
			img := parts[1].(object)
			if img["type"] != "image" || img["mimeType"] != "image/png" || !strings.HasPrefix(img["data"].(string), "iVBOR") {
				os.Exit(4)
			}
			enc.Encode(object{"jsonrpc": "2.0", "method": "session/update", "params": object{"sessionId": "test", "update": object{"sessionUpdate": "agent_message_chunk", "content": img}}})
			result = object{"stopReason": "end_turn"}
		}
		enc.Encode(object{"jsonrpc": "2.0", "id": msg["id"], "result": result})
	}
	os.Exit(0)
}

func imagePeer(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX test launcher")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WOODY_MEDIA_PEER", exe)
	root := t.TempDir()
	bin := filepath.Join(root, "opencode")
	if err = os.WriteFile(bin, []byte("#!/bin/sh\nexec \"$WOODY_MEDIA_PEER\" -test.run=^TestImagePeer$\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestMediaConversation(t *testing.T) {
	bin := imagePeer(t)
	root := t.TempDir()
	m := NewModel(filepath.Join(root, "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.page = pageResearch
	m.newNotebook()
	m.agents = []discover.Agent{{ID: "opencode", Name: "OpenCode", Status: discover.Ready, BinaryPath: bin}}
	n := m.research.current
	n.member, n.draft = "opencode", "修改这张图片"
	a := testMedia(t)
	path := filepath.Join(root, "private-source.jpg")
	if err := os.WriteFile(path, a.raw[0].Data, 0600); err != nil {
		t.Fatal(err)
	}
	m.stageMedia(n, &n.input, "", path)
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return n.input != nil && !n.input.loading
	})
	input := n.input
	if input.target == "" || input.problem != "" || input.check("other") != mediaChanged {
		t.Fatal(input)
	}
	tt := ui.NewTester(m.View, 1180, 840)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		img, _ := m.thumbnail(input.name)
		return img != nil
	})
	tt.Frame()
	testui.Capture(t, tt, "woody-media-input")
	m.askResearch(n)
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return n.cancel == nil
	})
	if n.input != nil || len(n.turns) != 1 || n.repeatable || !workflow.MediaName(n.turns[0].files) {
		t.Fatal("image edit did not commit", n.problem, n.turns)
	}
	child := n.turns[0].files
	dir, err := m.outputRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	line, err := workflow.Versions(dir, child)
	if err != nil || len(line) != 2 || line[0] != input.name || line[1] != child {
		t.Fatal("wrong revision", line, err)
	}
	m.openCreative("")
	m.creative.mode = libraryMode
	tt.Frame()
	tt.Frame()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, name := range line {
			if img, _ := m.thumbnail(name); img == nil {
				return false
			}
		}
		return true
	})
	tt.Frame()
	testui.Capture(t, tt, "woody-media-library")
	if err := dir.WriteFile(input.name, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := input.load(t.Context(), m); err == nil {
		t.Fatal("accepted modified input")
	}
}

func TestPairedMediaConversation(t *testing.T) {
	bin := imagePeer(t)
	m := workspaceModel(t)
	m.agents = []discover.Agent{{ID: "opencode", Name: "OpenCode", Status: discover.Ready, BinaryPath: bin}}
	m.SelectAgent("opencode")
	phone := grantWork(t, m, true)
	other := grantWork(t, m, true)
	a := testMedia(t)
	text := a.store(t.Context(), m, "first")
	m.mu.Lock()
	device := m.sharing.host.Devices()[0]
	files := a.publish(m, device)
	m.thread().turns = []turn{{Question: "one", Answer: text, Files: files}}
	m.mu.Unlock()
	a.discard()
	view := fetchWork(t, phone).Work
	if !view.MediaInputs || len(view.Studio.Items) != 1 {
		t.Fatal("media capability not advertised", view.CanChat, view.Member)
	}
	op := link.Operation{Kind: "send", Mode: "ask", Media: view.Studio.Items[0].ID, Text: "edit"}
	op.Revision = fetchWork(t, other).Work.Revision
	if err := other.Send(t.Context(), link.Command{Op: &op}); err == nil {
		t.Fatal("foreign ticket accepted")
	}
	operate(t, phone, op)
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.waiting == nil
	})
	v := fetchWork(t, phone).Work
	if len(v.Studio.Items) != 2 || len(v.Messages) != 4 || v.Messages[3].Media == "" || v.Messages[3].Media == op.Media || v.CanRegenerate {
		t.Fatal("missing private revision", m.toolError, v.Messages, v.Studio.Items)
	}
	if len(fetchWork(t, other).Work.Studio.Items) != 0 {
		t.Fatal("new version leaked to another grant")
	}
}

func TestReferenceRecipient(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.page = pageResearch
	m.newNotebook()
	m.agents = []discover.Agent{{ID: "opencode", Name: "OpenCode", Status: discover.Ready, BinaryPath: imagePeer(t)}}
	n := m.research.current
	a := testMedia(t)
	a.store(t.Context(), m, "")
	name := a.publish(m, nil)
	a.discard()
	n.member, n.draft = "opencode", "保留构图，改成冬天"
	n.input = &mediaInput{name: name, target: "other"}
	tt := ui.NewTester(m.View, 1000, 720)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("确认") || m.mediaReady(n, n.input) {
		t.Fatal("wrong recipient accepted")
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if n.cancel != nil || n.draft == "" || n.problem != "" {
		t.Fatal("shortcut bypassed the disabled send action")
	}
	clickSave(t, tt, "确认")
	if !m.mediaReady(n, n.input) || n.cancel != nil {
		t.Fatal("confirmation must bind without sending")
	}
	clickSave(t, tt, "移除引用", "引用素材")
	tt.Frame()
	if !tt.HasText("媒体库") {
		t.Fatal("missing attachment menu", tt.Texts())
	}
	clickSave(t, tt, "媒体库")
	if !m.creative.open || m.creative.mode != libraryMode {
		t.Fatal("attachment menu did not open library")
	}
	clickSave(t, tt, "引用素材")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return n.input != nil && !n.input.loading })
	if n.draft != "保留构图，改成冬天" || n.input.name != name || !m.mediaReady(n, n.input) || m.creative.open {
		t.Fatal("draft or attachment lost")
	}
}
