package app

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/workspace"
)

func TestResearchScopeAndTransfer(t *testing.T) {
	sent := make(chan string, 1)
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent <- string(body)
		io.WriteString(w, `{"content":[{"text":"核对字段"}]}`)
	})
	primary := m.currentProjectID
	before := m.draft
	dir := fixture(t)
	other, err := m.ws.CreateProject("client", workspace.KindGitRepo, dir)
	if err != nil {
		t.Fatal(err)
	}
	m.reloadWorkspace()
	for path, text := range map[string]string{dir: "CLIENT_SNAPSHOT", m.repoPath: "SERVER_SNAPSHOT"} {
		if err := os.WriteFile(filepath.Join(path, "fields.txt"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	tt := ui.NewTester(m.View, 1100, 740)
	tt.Frame()
	clickSave(t, tt, "会话视图", "查看 client", "fields.txt", "引用到会话")
	r := &m.research
	n := r.current
	if n == nil || len(n.refs) != 1 || n.refs[0].body != "CLIENT_SNAPSHOT" {
		t.Fatal("preview not attached")
	}
	if err := os.WriteFile(filepath.Join(dir, "fields.txt"), []byte("CHANGED"), 0600); err != nil {
		t.Fatal(err)
	}
	r.source = primary
	for _, path := range []string{".git/config", "../fields.txt", "id_rsa"} {
		r.path = path
		m.previewExcerpt()
		if r.preview != nil {
			t.Fatal("accepted", path)
		}
	}
	r.path = "fields.txt"
	m.previewExcerpt()
	if r.preview == nil {
		t.Fatal(r.problem)
	}
	n.addRef(*r.preview)
	n.draft = "compare"
	tt.Frame()
	clickSave(t, tt, "发送问题")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return n.cancel == nil })
	if len(n.turns) != 1 || n.turns[0].answer != "核对字段" {
		t.Fatalf("missing answer %q %+v", n.problem, n.turns)
	}
	body := <-sent
	if !strings.Contains(body, "SERVER_SNAPSHOT") || !strings.Contains(body, "CLIENT_SNAPSHOT") || strings.Contains(body, "PRIVATE_CHAT") || strings.Contains(body, "CHANGED") || strings.Contains(body, dir) {
		t.Fatal("incorrect prompt scope")
	}
	data, _ := json.Marshal(m.workView(link.Snapshot{Version: "v1"}))
	if strings.Contains(string(data), "SNAPSHOT") || strings.Contains(string(data), "核对字段") {
		t.Fatal("private research leaked to a paired project")
	}
	clickSave(t, tt, "新建会话")
	if r.current == n || len(r.current.refs) > 0 {
		t.Fatal("sessions not isolated")
	}
	clickSave(t, tt, "会话 2", "从回答起草")
	if !r.handoff || r.task.id != "" {
		t.Fatal("handoff requires explicit choice")
	}
	m.transferDraft()
	if m.opening || m.draft != before || m.currentProjectID != primary {
		t.Fatal("moved without choosing target")
	}
	r.task.id = other.ID
	tt.Frame()
	clickSave(t, tt, "新建任务草稿")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	if m.repoPath != dir || m.draft != "核对字段" || m.sessionState() != core.StateRepoOpen || len(m.thread().attachments) > 0 || len(m.thread().turns) != 0 || m.page != pageDM {
		t.Fatalf("transfer failed %s %q %v %s", m.repoPath, m.draft, m.page, m.repoError)
	}
	m.OpenRepo(m.projects[0].RootPath)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	if m.draft != before || len(n.refs) != 2 {
		t.Fatal("lost existing drafts or notebook")
	}
}

func TestViewLayoutAndProjectStages(t *testing.T) {
	m := collaborationModel(t)
	tt := ui.NewTester(m.View, 1100, 740)
	tt.Frame()
	clickSave(t, tt, "会话视图")
	tt.Frame()
	for _, tc := range []struct {
		label  string
		dx, dy float32
		pane   *assets.Pane
	}{{"会话列表", 55, 0, &m.panels().Left}, {"项目资料", -54, 0, &m.panels().Secondary}, {"输入区", 0, -54, &m.panels().Editor}} {
		r, ok := tt.Find("调整" + tc.label)
		if !ok {
			t.Fatalf("no grip %s", tc.label)
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		tt.Press(x, y)
		tt.Move(x+tc.dx, y+tc.dy)
		tt.Frame()
		tt.Release(x+tc.dx, y+tc.dy)
		tt.Frame()
		if tc.pane.Size <= 0 {
			t.Fatalf("%s drag failed at %+v", tc.label, r)
		}
	}
	clickSave(t, tt, "设置", "布局", "隐藏项目资料", "完成")
	if !m.panels().Secondary.Hidden {
		t.Fatal("did not collapse reference pane")
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	tt.Frame()
	if !m.panels().Editor.Hidden {
		t.Fatal("did not collapse composer")
	}
	m.loadLayout()
	if !m.panels().Secondary.Hidden || !m.panels().Editor.Hidden || m.panels().Left.Size == 0 {
		t.Fatal("layout was not saved")
	}
	tt.Key(ui.Cmd, ui.Key5)
	tt.Frame()
	if m.page != pageOverview || m.panels().Left.Size != 0 || m.panels().Editor.Hidden {
		t.Fatal("layout leaked to another view")
	}
	b := m.brief()
	b.Goal = "支付幂等"
	b.Acceptance = "重复请求只入账一次"
	clickSave(t, tt, "保存到本机", "团队协作", "头脑风暴")
	if !m.inRoom || m.groupRoom().mode != "ideas" || !strings.Contains(m.groupRoom().draft, b.Acceptance) {
		t.Fatal("team brief not available")
	}
	clickSave(t, tt, "项目视图", "团队协作", "画布分工")
	if !m.teamOpen || !m.flow.editing {
		t.Fatal("no flow")
	}
	m.teamOpen = false
	m.briefs = nil
	if m.brief().Goal != "支付幂等" {
		t.Fatal("brief not persisted")
	}
	m.currentProjectID = "other"
	if m.brief().Goal != "" {
		t.Fatal("brief crossed projects")
	}
}

func TestReferenceRegistrationPreservesActiveProject(t *testing.T) {
	m := collaborationModel(t)
	oldRoot, oldID, oldDraft := m.repoPath, m.currentProjectID, m.draft
	client := grantWork(t, m, true)
	repo := fixture(t)
	if err := m.registerReference(repo); err != nil {
		t.Fatal(err)
	}
	if err := m.registerReference(t.TempDir()); err == nil {
		t.Fatal("registered a non-repository")
	}
	if m.repoPath != oldRoot || m.currentProjectID != oldID || m.draft != oldDraft || len(m.projects) != 2 {
		t.Fatal("registration displaced the active project")
	}
	if got := fetchWork(t, client); got.Work == nil || got.Project != m.currentProjectName() {
		t.Fatal("registration changed client scope")
	}
	m.newNotebook()
	m.page = pageResearch
	m.research.task = projectTransfer{id: oldID, text: "more", appendTo: oldDraft}
	m.transferDraft()
	if m.page != pageDM || m.draft != oldDraft+"\nmore" || m.inRoom || m.dispatchWorkgroup {
		t.Fatal("expected append without dispatch")
	}
}

func TestHiddenFooterAndLayoutReset(t *testing.T) {
	m := collaborationModel(t)
	tt := ui.NewTester(m.View, 960, 720)
	tt.Frame()
	clickSave(t, tt, "协作板", "设置", "布局", "隐藏底部操作栏", "完成")
	if _, ok := tt.Find("返回对话"); ok {
		t.Fatal("hidden footer still interactive")
	}
	clickSave(t, tt, "设置", "布局", "恢复默认布局", "完成")
	if _, ok := tt.Find("返回对话"); !ok {
		t.Fatal("cannot restore footer")
	}
	clickSave(t, tt, "对话", "设置", "布局", "隐藏成员栏", "完成")
	if left, _ := m.paneWidths(960); left != 0 {
		t.Fatal("member list still takes space")
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if left, _ := m.paneWidths(960); left == 0 {
		t.Fatal("shortcut did not restore list")
	}
}

func TestNotebookSearch(t *testing.T) {
	n := &notebook{draft: "临时草稿", turns: []exchange{{question: "第一轮"}, {question: "第二轮", answer: "GET /api", sources: "web / handlers.go"}}}
	for _, q := range []string{"草稿", "第一", "第二轮", " get ", "HANDLERS.go", ""} {
		if !matchesNotebook(n, q) {
			t.Errorf("missing %q", q)
		}
	}
	if matchesNotebook(n, "unrelated") {
		t.Fatal("incorrect match")
	}
	var m Model
	m.research.query = "unrelated"
	m.newNotebook()
	if m.research.query != "" {
		t.Fatal("new notebook was filtered out")
	}
}
