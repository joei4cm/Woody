package app

import (
	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/discover"
	"woody/internal/provider"
	"woody/internal/workspace"
)

// demoBody draws a fixed screen for screenshots, so a picture can be taken
// without a live task. It uses the same pieces as the live views.
func (m *Model) demoBody(c *ui.Context, p paint) {
	switch m.demo {
	case demoStream:
		m.demoStream(c, p)
	case demoIcons:
		m.demoIcons(c, p)
	case demoProvider:
		m.seedDemoProvider()
		m.providerPage(c, p)
	default:
		if m.demo == demoEmptyWG {
			m.seedDemoEmptyWorkgroup()
		} else {
			m.seedDemoAgents()
		}
		m.panes(c, p, m.demoWorkbench)
		switch m.demo {
		case demoNewGroup:
			m.newWorkgroupOpen = true
			m.newWorkgroupName = "登录与鉴权组"
			m.newWorkgroupMembers = map[string]bool{"claude": true, "provider:reviewer": true}
			m.newWorkgroupDialog(c, p)
		case demoSwitcher:
			m.projectMenuOpen = true
			m.projectMenu(c, p)
		}
	}
}

func (m *Model) seedDemoEmptyWorkgroup() {
	m.fixture = true
	m.agents = []discover.Agent{
		{ID: "claude", Name: "Claude Code", BinaryPath: "/usr/local/bin/claude", Version: "v2.0.14", Status: discover.Ready},
		{ID: "codex", Name: "Codex", BinaryPath: "/usr/local/bin/codex", Version: "v0.19.0", Status: discover.InstalledUnverified},
	}
	m.projects = []workspace.Project{{ID: "p-demo", Name: "payments-api", Kind: workspace.KindGitRepo, RootPath: "/tmp/payments-api"}}
	m.currentProjectID = "p-demo"
	m.workgroups = nil
	m.currentWorkgroupID = ""
	m.dispatchWorkgroup = false
	m.selectedID = "claude"
	m.own = []provider.ConfiguredAgent{{ID: "reviewer", DisplayName: "Reviewer", Role: "代码审查", AvatarID: "profiles/blue-visor", Modalities: []string{"LLM"}, ProviderID: "anthropic", ModelID: "claude-haiku-4-5"}}
}

func (m *Model) seedDemoAgents() {
	if len(m.agents) > 0 {
		return
	}
	m.fixture = true
	m.agents = []discover.Agent{
		{ID: "claude", Name: "Claude Code", BinaryPath: "/usr/local/bin/claude", Version: "v2.0.14", Status: discover.Ready, Detection: "claude auth status reported loggedIn"},
		{ID: "codex", Name: "Codex", BinaryPath: "/usr/local/bin/codex", Version: "v0.19.0", Status: discover.InstalledUnverified, Detection: "找到二进制，无法探测登录态"},
		{ID: "pi", Name: "Pi", BinaryPath: "/usr/local/bin/pi", Version: "v0.8.1", Status: discover.NotLoggedIn, Detection: "明确未登录", LoginHint: "pi auth login <provider>"},
		{ID: "agy", Name: "Antigravity", Status: discover.Missing, Detection: "PATH 未命中"},
	}
	if m.selectedID == "" || m.selectedID == "fake" {
		m.selectedID = "codex"
	}
	// Fixture workgroup for screenshots only; no Nova/Lin/Mina fake members.
	if len(m.workgroups) == 0 {
		m.projects = []workspace.Project{{ID: "p-demo", Name: "payments-api", Kind: workspace.KindGitRepo, RootPath: "/tmp/payments-api"}}
		m.currentProjectID = "p-demo"
		m.workgroups = []workspace.Workgroup{{
			ID: "wg-demo", ProjectID: "p-demo", Name: "登录与鉴权组",
			MemberAgentIDs: []string{"claude", "provider:reviewer"},
			TaskIDs:        []string{"t-demo"},
		}}
		m.currentWorkgroupID = "wg-demo"
		m.dispatchWorkgroup = true
		// Fixture task records so the board and delivery pages show a
		// real-looking registry (fixture mode only).
		if len(m.taskRecords) == 0 {
			m.taskRecords = []workspace.TaskRecord{
				{ID: "t-demo", ProjectID: "p-demo", WorkgroupID: "wg-demo", AssigneeKind: "workgroup", AssigneeID: "wg-demo", Description: "登录校验", Status: "reviewing", UpdatedAt: "2026-12-13T10:22:08+08:00"},
				{ID: "t-demo2", ProjectID: "p-demo", AssigneeKind: "agent", AssigneeID: "codex", Description: "补齐登录边界测试", Status: "kept", UpdatedAt: "2026-12-12T17:40:11+08:00"},
				{ID: "t-demo3", ProjectID: "p-demo", AssigneeKind: "agent", AssigneeID: "claude", Description: "支付渠道重试", Status: "failed", UpdatedAt: "2026-12-12T14:05:32+08:00"},
			}
		}
	}
	// A real-looking configured member for fixture screenshots (not Nova/Lin/Mina).
	if len(m.own) == 0 {
		m.own = []provider.ConfiguredAgent{
			{ID: "reviewer", DisplayName: "Reviewer", Role: "代码审查", AvatarID: "profiles/blue-visor", Modalities: []string{"LLM"}, ProviderID: "anthropic", ModelID: "claude-haiku-4-5"},
		}
	}
}

func (m *Model) seedDemoProvider() {
	m.seedDemoAgents()
	if m.editModel == "" || m.editName == "" {
		m.editProvider = "anthropic"
		m.editModel = "claude-haiku-4-5"
		m.editName = "reviewer"
		m.editPrompt = "只改必要的代码。回复末尾单独一行写上 WOODY-PROMPT-ON。"
		m.providerPick = "anthropic"
		m.refilter()
	}
}

func (m *Model) demoTask() (core.State, *core.Task) {
	st := core.StatePlanned
	switch m.demo {
	case demoReview, demoDelivery:
		st = core.StateReviewing
	case demoConflict:
		st = core.StateFailed
	}
	return st, &core.Task{ID: "t-demo", Description: "给登录补上邮箱格式校验，非法时返回 400。", AgentRef: core.AgentRef{Name: m.selectedTitle()}}
}

// demoStream is the long event list the scroll measurement drives.
func (m *Model) demoStream(c *ui.Context, p paint) {
	m.demoLong = true
	ui.Column(c).Grow(1).Padding(p.spacing*2, p.spacing*3).Children(func() {
		ui.Text(c, "进度事件流（4000 行，只构建可见行）").Bold()
		m.eventList(c, p)
	})
}

func (m *Model) demoWorkbench(c *ui.Context, p paint) {
	switch m.demo {
	case demoConflict:
		m.demoConflictView(c, p)
	case demoReview:
		m.demoReviewView(c, p)
	default:
		m.demoPlannedView(c, p)
	}
}

func (m *Model) demoPlannedView(c *ui.Context, p paint) {
	m.plan(c, p, []string{"读取 src/auth/login.go 与现有 401 返回结构", "增加邮箱格式与空密码校验，返回 400", "在 src/auth/login_test.go 补充边界用例", "生成工作区统一差异并准备测试"})
}

func demoReviewData() *core.Review {
	return &core.Review{
		Files:       []string{"src/auth/login.go", "src/auth/login_test.go"},
		TestCommand: "go test .", TestStatus: core.TestFailed, ExitCode: 1,
		OutputTail: "--- FAIL: TestLoginRejectsBadEmail (0.00s)\n    login_test.go:32: got 401, want 400",
		Diff: `diff --git a/src/auth/login.go b/src/auth/login.go
--- a/src/auth/login.go
+++ b/src/auth/login.go
@@ -14,5 +14,8 @@ func login(email, password string) error {
   if email == "" || password == "" {
-    return errUnauthorized
+    return errBadRequest("email and password are required")
   }
+  if !strings.Contains(email, "@") {
+    return errBadRequest("email format is invalid")
+  }
   user, err := store.Find(email)
   return authenticate(user, password)
diff --git a/src/auth/login_test.go b/src/auth/login_test.go
--- a/src/auth/login_test.go
+++ b/src/auth/login_test.go
@@ -30,1 +30,5 @@
 }
+func TestLoginRejectsBadEmail(t *testing.T) {
+    got := loginStatus("user@", "password")
+    if got != 400 { t.Errorf("got %d, want 400", got) }
+}`,
	}
}

func (m *Model) demoReviewView(c *ui.Context, p paint) { m.reviewContent(c, p, demoReviewData()) }

func (m *Model) demoConflictView(c *ui.Context, p paint) {
	m.subHeader(c, p, false, func() {
		colorIcon(c, conflictColorIcon, 18)
		ui.Text(c, "代理执行失败 · 同文件冲突").Bold()
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
			banner(c, p, "bad", "已停止自动撤销，保留你的内容",
				"代理中途停下，有文件无法安全恢复。工作区仍有本轮 Woody 残留。")
			ui.Text(c, "冲突文件").FontSize(12).Bold().TextColor(p.ink2)
			ui.Row(c).Padding(8, 10).Radius(7).Background(p.subtle).AlignItems(ui.Center).Children(func() {
				p.fonts.Monospace(ui.Text(c, "src/auth/login.go")).SingleLine().Grow(1)
				ui.Text(c, "已保留用户内容").FontSize(12).TextColor(p.ink2).SingleLine()
			})
			ui.Text(c, "请手动解决后点「已解决」；在此之前不能重试。").FontSize(12).TextColor(p.ink2)
			ui.Text(c, "技术详情").FontSize(12).Bold().TextColor(p.ink3)
			p.fonts.Monospace(ui.Text(c, "agent exited 2: context canceled while writing src/auth/login.go")).FontSize(12)
		})
	})
	m.recoveryFooter(c, p)
}

// demoIcons is the icon sheet: every duotone SVG the pack ships, drawn
// through the same colorIcon path the views use, so a light/dark screenshot
// pair shows each icon's duotone color and its scheme switch. Icons without
// a natural screen of their own live here until they have one: the Woody
// agent row appears once a provider agent is configured, and handoff is a
// placeholder for a flow that is not built.
func (m *Model) demoIcons(c *ui.Context, p paint) {
	rows := []struct {
		svg  *ui.SVG
		name string
		use  string
	}{
		{agentLocalColor, "agent-local-duotone", "本机已装代理（就绪、选中）"},
		{agentWoodyColor, "agent-woody-duotone", "Woody 自管代理（占位）"},
		{protectedColor, "status-protected-duotone", "已有未提交改动受保护"},
		{conflictColorIcon, "status-conflict-duotone", "同文件冲突"},
		{handoffColor, "handoff-duotone", "代理交接（未启用，占位）"},
	}
	ui.Column(c).Grow(1).Padding(p.spacing * 4).Gap(p.spacing * 3).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			assets.Symbol(c, iconDiff)
			ui.Text(c, "双色图标 · 随浅色与深色换色").Bold()
		})
		ui.Column(c).Gap(p.spacing*2).Padding(p.spacing*3).Radius(p.radius).
			Border(1, p.line).Background(p.chrome).Children(func() {
			for _, r := range rows {
				r := r
				ui.Row(c).Gap(p.spacing * 2).AlignItems(ui.Center).Children(func() {
					colorIcon(c, r.svg, 28)
					ui.Column(c).Gap(2).Children(func() {
						p.fonts.Monospace(ui.Text(c, r.name)).FontSize(13)
						ui.Text(c, r.use).FontSize(12).TextColor(p.ink2)
					})
				})
			}
		})
		ui.Text(c, "ui.Image 取按视图主题缓存的浅色或深色变体；本页与图标小样截图证明每种双色随主题换色。").
			FontSize(12).TextColor(p.ink3)
	})
}
