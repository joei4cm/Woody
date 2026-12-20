package app

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/provider"
)

func TestDailyRegenerate(t *testing.T) {
	requests := make(chan string, 5)
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- string(body)
		io.WriteString(w, `{"content":[{"text":"UNIQUE_RESPONSE"}],"output":[{"type":"reasoning","summary":[{"type":"summary_text","text":"PUBLIC_EXPLANATION"}]}],"usage":{"input_tokens":123,"output_tokens":45}}`)
	})
	m.page = pageDM
	m.draft = "Explain the changes"
	tr := m.thread()
	tr.turns = nil
	tr.mode = askMode
	m.mu.Lock()
	m.submitMessage()
	m.mu.Unlock()
	wait := func() {
		t.Helper()
		waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	}
	wait()
	if !m.canRegenerate() || tr.summary() != "PUBLIC_EXPLANATION" {
		t.Fatalf("missing summary or retry: %v %q %s", tr.turns, tr.summary(), m.toolError)
	}
	first := <-requests
	tt := ui.NewTester(m.View, 1120, 760)
	tt.Frame()
	if tt.HasText("PUBLIC_EXPLANATION") {
		t.Fatal("summary open at rest")
	}
	clickSave(t, tt, "推理摘要")
	if !tt.HasText("PUBLIC_EXPLANATION") {
		t.Fatal("summary not accessible")
	}
	clickSave(t, tt, "重新生成")
	wait()
	if len(tr.turns) != 2 || tr.turns[0] != tr.turns[1] {
		t.Fatal("retry replaced original", tr.turns)
	}
	if second := <-requests; second != first || strings.Contains(second, "PUBLIC_EXPLANATION") {
		t.Fatal("answer or explanation fed back into retry")
	}
	m.draft = "keep"
	if m.regenerate() || m.draft != "keep" {
		t.Fatal("overwrote followup")
	}
	m.draft = ""
	tr.reply = "extra quote"
	if m.regenerate() {
		t.Fatal("attached new quote")
	}
	tr.reply = ""
	client := grantWork(t, m, true)
	w := fetchWork(t, client).Work
	if !w.CanRegenerate || w.ReplySummary != "PUBLIC_EXPLANATION" {
		t.Fatal("missing full client capability")
	}
	op := link.Operation{Kind: "send", Mode: "regenerate", Target: w.Messages[1].Anchor, Revision: w.Revision}
	if err := client.Send(t.Context(), link.Command{Op: &op}); err == nil {
		t.Fatal("accepted earlier anchor")
	}
	op.Target = w.Messages[len(w.Messages)-1].Anchor
	operate(t, client, op)
	wait()
	if third := <-requests; third != first {
		t.Fatal("regeneration sent a previous alternative as context")
	}
	if len(tr.turns) != 3 || tr.mode != askMode {
		t.Fatal("wrong remote action", tr.turns)
	}
	if err := client.Send(t.Context(), link.Command{Op: &op}); err == nil {
		t.Fatal("stale replay")
	}
}

func TestDailyNotebook(t *testing.T) {
	m := workspaceModel(t)
	m.page = pageResearch
	m.newNotebook()
	n := m.research.current
	n.draft = "How does this work?"
	m.mu.Lock()
	m.askResearch(n)
	m.mu.Unlock()
	wait := func() { waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return n.cancel == nil }) }
	wait()
	if !n.canRegenerate() {
		t.Fatal("no retry", n.member, n.problem)
	}
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	clickSave(t, tt, "重新生成")
	wait()
	if len(n.turns) != 2 {
		t.Fatal(n.turns)
	}
	tt.Frame()
	clickSave(t, tt, "重新编辑")
	if n.draft != "How does this work?" || n.canRegenerate() {
		t.Fatal("wrong draft", n.draft)
	}
	n.draft = ""
	n.refs = []excerpt{{name: "other"}}
	if n.canRegenerate() {
		t.Fatal("would include new project")
	}
}

func TestDailyFind(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageDM
	tr := m.thread()
	tr.turns = nil
	for i := range 20 {
		tr.turns = append(tr.turns, turn{Question: fmt.Sprintf("Question %02d", i), Answer: "body"})
	}
	tr.turns[0].Answer = "needle early"
	tr.turns[19].Answer = "needle late"
	draft := m.draft
	tt := ui.NewTester(m.View, 1120, 760)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("needle")
	tt.Frame()
	if !tr.find.open || tr.find.match != 20 {
		t.Fatalf("find not active: %+v", tr.find)
	}
	clickSave(t, tt, "上一个匹配项")
	if tr.find.match != 1 || !tt.HasText("needle early") || tr.scroll.Y > 120 {
		t.Fatal("did not reveal older match", tr.find, tr.scroll)
	}
	if m.draft != draft {
		t.Fatal("search modified composer")
	}
	clickSave(t, tt, "回到最新")
	tt.Frame()
	if tr.find.open || tr.scroll.MaxY-tr.scroll.Y > 48 {
		t.Fatal("return to bottom", tr.scroll)
	}
}

func TestDailyUsage(t *testing.T) {
	meter := &runMeter{}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { meter.add(provider.Usage{Used: 5, Reported: true, Priced: true, Cost: .25}) })
	}
	wg.Wait()
	meter.add(provider.Usage{})
	if meter.totals != (link.TaskUsage{Calls: 11, Reported: 10, Priced: 10, Tokens: 50, Cost: 2.5}) {
		t.Fatal(meter.totals)
	}
}
