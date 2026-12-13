package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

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
	case demoEmptyWG:
		m.seedDemoEmptyWorkgroup()
		w, _ := c.Size()
		left, dm, _ := frameFor(w)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(left).Background(p.chrome).
				BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.roster(c, p) })
			ui.Column(c).Width(dm).Background(p.canvas).
				BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.demoComposer(c, p) })
			ui.Column(c).Grow(1).Background(p.canvas).Children(func() { m.demoWorkbench(c, p) })
		})
	case demoNewGroup:
		m.seedDemoAgents()
		m.newWorkgroupOpen = true
		m.newWorkgroupName = "登录与鉴权组"
		m.newWorkgroupMembers = map[string]bool{"claude": true, "provider:reviewer": true}
		w, _ := c.Size()
		left, dm, _ := frameFor(w)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(left).Background(p.chrome).
				BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.roster(c, p) })
			ui.Column(c).Width(dm).Background(p.canvas).
				BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.demoComposer(c, p) })
			ui.Column(c).Grow(1).Background(p.canvas).Children(func() { m.demoWorkbench(c, p) })
		})
		m.newWorkgroupDialog(c, p)
	case demoSwitcher:
		m.seedDemoAgents()
		w, _ := c.Size()
		left, dm, _ := frameFor(w)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(left).Background(p.chrome).
				BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.roster(c, p) })
			ui.Column(c).Width(dm).Background(p.canvas).
				BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.demoComposer(c, p) })
			ui.Column(c).Grow(1).Background(p.canvas).Children(func() { m.demoWorkbench(c, p) })
		})
		m.projectMenuOpen = true
		m.projectMenu(c, p)
	default:
		m.seedDemoAgents()
		w, _ := c.Size()
		left, dm, _ := frameFor(w)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(left).Background(p.chrome).
				BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.roster(c, p) })
			ui.Column(c).Width(dm).Background(p.canvas).
				BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.demoComposer(c, p) })
			ui.Column(c).Grow(1).Background(p.canvas).Children(func() { m.demoWorkbench(c, p) })
		})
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

func (m *Model) demoComposer(c *ui.Context, p paint) {
	breadcrumb := "payments-api / 登录与鉴权组"
	m.subHeader(c, p, false, func() {
		ui.Text(c, breadcrumb).Bold().SingleLine().Grow(1)
		ui.Text(c, "2人").FontSize(11).TextColor(p.ink3).SingleLine()
	})
	ui.Row(c).Height(34).Padding(0, columnPadX).Gap(6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		ui.Row(c).Padding(2, 8).Gap(4).Radius(999).Background(p.subtle).Border(1, p.line).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "整组").FontSize(10).TextColor(p.ink3)
			ui.Text(c, "登录校验").FontSize(11).SingleLine()
			ui.Text(c, "规划中").FontSize(10).TextColor(p.ink2).SingleLine()
		})
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(columnPadX, columnPadX).Gap(p.spacing * 1.5).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				statusDot(c, p.amberDot)
				ui.Text(c, "Codex 已安装 · 登录未验证，可直接发送").FontSize(12).TextColor(p.ink3)
			})
			m.demoMessage(c, p, "你", "给登录补上邮箱格式校验，非法时返回 400。", true)
		})
	})
	ui.Column(c).Height(148).Padding(8, 10).Radius(14).Background(p.elevated).
		Absolute().Left(12).Right(12).Bottom(0).
		Border(1, p.control).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.06)).Children(func() {
		ui.Row(c).Height(28).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "派发给：").FontSize(11).TextColor(p.ink3).SingleLine()
			ui.Row(c).Padding(2, 8).Radius(999).Background(p.primaryBg).Children(func() {
				ui.Text(c, "整组：登录与鉴权组 (2人)").FontSize(11).TextColor(p.onPrimary).SingleLine()
			})
			ui.Row(c).Padding(2, 8).Radius(999).Border(1, p.lineStrong).Children(func() {
				ui.Text(c, "个人：Codex").FontSize(11).TextColor(p.ink2).SingleLine()
			})
		})
		ui.Text(c, "给当前 Agent 发一个小改动…").TextColor(p.placeholder).Grow(1)
		ui.Row(c).Height(28).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "⌘↵ 发送").Font(fontMono).FontSize(11).TextColor(p.ink3)
			ui.Box(c).Grow(1)
			ui.PrimaryButton(c, "").Size(28, 28).Radius(999).Label("发送任务").Children(func() {
				ui.Icon(c, iconSend).FontSize(14).TextColor(p.onPrimary)
			})
		})
	})
}

func (m *Model) demoMessage(c *ui.Context, p paint, who, text string, mine bool) {
	if mine {
		ui.Row(c).Children(func() {
			ui.Box(c).Grow(1)
			ui.Column(c).MaxWidth(320).Padding(8, 12).Radius(12).Background(p.infoBg).Children(func() {
				ui.Text(c, text)
				ui.Text(c, "21:48").FontSize(11).FontFeatures("tnum").TextColor(p.ink3).TextAlign(ui.End)
			})
		})
		return
	}
	ui.Column(c).Gap(2).Children(func() {
		ui.Text(c, who).FontSize(11).Bold().TextColor(p.ink2)
		ui.Text(c, text)
	})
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

// demoPlannedView is the plan confirmation the DM shot shows.
func (m *Model) demoPlannedView(c *ui.Context, p paint) {
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconPlan).FontSize(15)
		ui.Text(c, "查看并确认计划").Bold().Grow(1)
		pill(c, "确认前不改文件", p.ink2, p.subtle, p.line)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
			ui.Text(c, "给登录补上邮箱格式校验，非法时返回 400。").TextColor(p.ink2)
			ui.Column(c).Gap(2).Padding(p.spacing * 1.5).Radius(p.radius).Background(p.subtle).Children(func() {
				for i, step := range []string{
					"读取 src/auth/login.go 与现有 401 返回结构",
					"增加邮箱格式与空密码校验，返回 400",
					"在 src/auth/login_test.go 补充边界用例",
					"生成工作区统一差异并准备测试",
				} {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(p.spacing/2, p.spacing).Children(func() {
						ui.Text(c, fmt.Sprintf("%d", i+1)).Font(fontMono).FontFeatures("tnum").TextColor(p.ink3)
						ui.Text(c, step)
					})
				}
			})
		})
	})
	m.footer(c, p, func() {
		ui.Text(c, "基准 = 开工时的整棵工作树快照").FontSize(12).TextColor(p.ink2).Grow(1)
		ui.Button(c, "").Height(m.currentDensity().controlHeight()).Children(func() { iconText(c, iconRetry, "返回修改描述", 13) })
		ui.PrimaryButton(c, "确认并执行").Height(m.currentDensity().controlHeight())
	})
}

func (m *Model) demoReviewView(c *ui.Context, p paint) {
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconDiff).FontSize(15)
		ui.Text(c, "差异审查与测试").Bold().Grow(1)
		m.runTestsButton(c, p, "go test .")
	})
	ui.Row(c).Padding(p.spacing, columnPadX).Children(func() {
		ui.Row(c).Padding(2).Gap(2).Radius(8).Background(p.track).Children(func() {
			ui.Row(c).Padding(4, 8).Gap(6).Radius(6).Background(p.thumb).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "src/auth/login.go").FontSize(12)
				ui.Text(c, "+17").Font(fontMono).FontFeatures("tnum").FontSize(11).TextColor(p.green)
				ui.Text(c, "-2").Font(fontMono).FontFeatures("tnum").FontSize(11).TextColor(p.red)
			})
			ui.Row(c).Padding(4, 8).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "src/auth/login_test.go").FontSize(12).TextColor(p.ink2)
				ui.Text(c, "+9").Font(fontMono).FontFeatures("tnum").FontSize(11).TextColor(p.green)
			})
		})
	})
	lines := []string{
		"--- a/src/auth/login.go",
		"+++ b/src/auth/login.go",
		"@@ -14,6 +14,14 @@ func login(email, password string) error {",
		"   if email == \"\" || password == \"\" {",
		"-    return errUnauthorized",
		"+    return errBadRequest(\"email and password are required\")",
		"   }",
		"+  if !strings.Contains(email, \"@\") {",
		"+    return errBadRequest(\"email format is invalid\")",
		"+  }",
		"   user, err := store.Find(email)",
	}
	lineNumbers := [...]string{"   1", "   2", "   3", "   4", "   5", "   6", "   7", "   8", "   9", "  10", "  11"}
	var state ui.ListState
	ui.List(c, &state, len(lines)).Grow(1).Padding(0, 0, 16, 0).Rows(func(row ui.ListRow) {
		line := lines[row.Index]
		bg, fg, marker := ui.Color{}, p.ink, " "
		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			bg, fg, marker = p.addBg, p.green, "+"
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			bg, fg, marker = p.delBg, p.red, "-"
		case strings.HasPrefix(line, "@@"):
			fg = p.focus
		}
		ui.Row(row.Context).Background(bg).AlignItems(ui.Center).Children(func() {
			ui.Text(row.Context, lineNumbers[row.Index]).Width(diffLineNumWidth).TextAlign(ui.End).
				Font(fontMono).FontFeatures("tnum").FontSize(12).TextColor(p.ink3)
			ui.Text(row.Context, marker).Width(diffSignWidth).TextAlign(ui.Center).Font(fontMono).FontSize(12).TextColor(fg)
			ui.Text(row.Context, strings.TrimPrefix(line, marker)).Padding(0, 0, 0, diffCodePad).Font(fontMono).FontSize(12).TextColor(fg).SingleLine().Grow(1)
		})
	})
	ui.Column(c).Padding(columnPadX, columnPadX, 0, columnPadX).Gap(p.spacing/2).BorderWidth(1, 0, 0, 0).Border(1, p.line).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "测试").Bold()
			ui.Box(c).Grow(1)
			ui.Text(c, "go test ./...").Font(fontMono).FontSize(12).TextColor(p.ink2).SingleLine()
		})
		banner(c, p, "bad", "测试失败（exit_code 1）· 仍在差异审查，不进入失败恢复",
			"--- FAIL: TestLoginRejectsBadEmail (0.00s)\n    login_test.go:32: got 401, want 400")
	})
	m.footer(c, p, func() {
		ui.Text(c, "测试失败仍可显式确认后保留").FontSize(12).TextColor(p.ink2).Grow(1)
		ui.Button(c, "").Height(m.currentDensity().controlHeight()).Children(func() { iconText(c, iconRevert, "撤销改动", 13) })
		ui.PrimaryButton(c, "").Height(m.currentDensity().controlHeight()).Children(func() { iconText(c, iconKeep, "保留改动", 13) })
	})
}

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
				ui.Text(c, "src/auth/login.go").Font(fontMono).SingleLine().Grow(1)
				ui.Text(c, "已保留用户内容").FontSize(12).TextColor(p.ink2).SingleLine()
			})
			ui.Text(c, "请手动解决后点「已解决」；在此之前不能重试。").FontSize(12).TextColor(p.ink2)
			ui.Text(c, "技术详情").FontSize(12).Bold().TextColor(p.ink3)
			ui.Text(c, "agent exited 2: context canceled while writing src/auth/login.go").Font(fontMono).FontSize(12)
		})
	})
	m.footer(c, p, func() {
		msg := "解决冲突前已锁定重试闸门"
		w, _ := c.Size()
		if w == 0 || w < 1120 {
			msg = "解决冲突前锁定重试"
		}
		ui.Text(c, msg).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			retry := ui.Button(c, "").Height(m.currentDensity().controlHeight())
			retry.Disabled(true)
			retry.Tooltip("冲突解决之前不能重试")
			retry.Children(func() { iconText(c, iconRetry, "修改描述后重试", 13) })
			ui.PrimaryButton(c, "").Height(m.currentDensity().controlHeight()).Children(func() { iconText(c, iconReady, "已解决冲突，重新建立基准", 13) })
		})
	})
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
			ui.Icon(c, iconDiff).FontSize(15)
			ui.Text(c, "双色图标 · 随浅色与深色换色").Bold()
		})
		ui.Column(c).Gap(p.spacing*2).Padding(p.spacing*3).Radius(p.radius).
			Border(1, p.line).Background(p.chrome).Children(func() {
			for _, r := range rows {
				r := r
				ui.Row(c).Gap(p.spacing * 2).AlignItems(ui.Center).Children(func() {
					colorIcon(c, r.svg, 28)
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, r.name).Font(fontMono).FontSize(13)
						ui.Text(c, r.use).FontSize(12).TextColor(p.ink2)
					})
				})
			}
		})
		ui.Text(c, "ui.Image 取按视图主题缓存的浅色或深色变体；本页与图标小样截图证明每种双色随主题换色。").
			FontSize(12).TextColor(p.ink3)
	})
}
