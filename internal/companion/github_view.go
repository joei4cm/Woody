package companion

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

func (m *Model) gitPage(c *ui.Context, h *host) {
	g := h.hub
	if g == nil {
		h.enterGitHub(0)
		g = h.hub
	}
	v, t := g.view, c.Theme()
	width, _ := viewport(c)
	split := m.split
	if !g.sending {
		switch {
		case v.Busy || v.Revision == "" || g.next.IsZero():
			if time.Now().After(g.next) {
				m.hubAction(h, "", 0)
			}
			c.After(450 * time.Millisecond)
		case g.discard && v.Preview != "":
			m.hubAction(h, "dismiss", 0)
		case g.jump != 0 && v.Repo != "" && v.Error == "":
			n := g.jump
			g.jump = 0
			g.creating, g.tab = "", ""
			kind := "issue"
			if g.jumpPull {
				kind = "pull"
			}
			g.jumpPull = false
			m.hubAction(h, kind, n)
		}
	}
	detail := g.detail || g.creating != "" || v.Preview != "" || v.Cancelable
	ui.Row(c).Height(50).Padding(0, 6).Gap(6).AlignItems(ui.Center).Children(func() {
		if glyph(c, back, locale.T(c, "返回"), false, false) {
			m.backGitHub(h, split)
		}
		assets.ProviderMark(c, "github", m.dark, 21)
		ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
			name := v.Repo
			if name == "" {
				name = "GitHub"
			}
			ui.Text(c, name).FontSize(14).FontWeight(600).SingleLine()
			if v.Login != "" {
				caption := "@" + v.Login + "   ·   " + v.Base
				if !split {
					caption += "   ·   " + strings.TrimPrefix(h.client.ActiveEndpoint(), "https://")
				}
				ui.Text(c, caption).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
			}
		})
		if g.sending || v.Busy {
			ui.Text(c, "···").FontSize(17).TextColor(t.Accent)
		}
		if v.Repo != "" && !g.locked() && g.creating == "" && (split || !detail) {
			label := locale.T(c, "新建 PR")
			if v.Issues {
				label = locale.T(c, "新建 Issue")
			}
			if glyph(c, add, label, false, false) {
				g.creating = "pr"
				if v.Issues {
					g.creating = "create"
				}
			}
		}
		if glyph(c, reload, "GitHub · "+locale.T(c, "刷新"), false, g.locked()) {
			g.problem = ""
			g.creating = ""
			switch {
			case v.Repo == "":
				m.hubAction(h, "pulls", 1)
			case g.detail && v.Issues:
				m.hubAction(h, "issue", v.Item.Number)
			case g.detail && g.tab == "ci":
				m.hubAction(h, "checks", 0)
			case g.detail:
				m.hubAction(h, "pull", v.Item.Number)
			case v.Issues:
				m.hubAction(h, "issues", v.Page)
			default:
				m.hubAction(h, "pulls", v.Page)
			}
		}
	})
	line(c)
	msg := g.problem
	if msg == "" {
		msg = v.Error
	}
	if msg != "" {
		ui.Text(c, locale.T(c, msg)).TextColor(t.Danger).FontSize(13).MaxLines(3).Padding(7, 14).Selectable()
	} else if v.Notice != "" {
		ui.Text(c, locale.T(c, "已完成")+"  ·  "+v.Notice).SingleLine().TextColor(t.Success).FontSize(12).Padding(6, 14).Selectable()
	}
	if v.Repo == "" {
		ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
			assets.ProviderMark(c, "github", m.dark, 32)
			if !g.sending && !v.Busy {
				muted(c, "gh auth login  /  GH_TOKEN  /  GITHUB_TOKEN")
			}
		})
		return
	}
	ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
		if split || !detail {
			rail := ui.Column(c).Background(t.Background)
			if split {
				rail.Width(min(330, width*.33))
			} else {
				rail.Grow(1)
			}
			rail.Children(func() { m.gitInbox(c, h) })
			if split {
				ui.Box(c).Width(1).Background(t.Border)
			}
		}
		if split || detail {
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				switch {
				case v.Preview != "" || v.Cancelable:
					m.gitPreview(c, h)
				case v.Busy:
					ui.Column(c).Grow(1).Center().Children(func() { muted(c, locale.T(c, "检查中…")) })
				case g.creating != "":
					m.gitCreate(c, h, g.creating)
				case v.Item.Number == 0 || !g.detail:
					ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
						assets.Feature(c, branch).TextColor(t.TextMuted)
						muted(c, "Issue   →   Agent   →   PR   →   CI")
					})
				case v.Issues:
					m.gitIssue(c, h)
				default:
					m.gitPull(c, h)
				}
			})
		}
	})
}

func (m *Model) gitInbox(c *ui.Context, h *host) {
	g := h.hub
	v, t := g.view, c.Theme()
	ui.Row(c).Padding(8, 8, 4, 8).Gap(4).Children(func() {
		for k, s := range []string{"Issues", "Pull requests"} {
			if choice(c, s, (k == 0) == v.Issues) && !g.locked() && ((k == 0) != v.Issues || g.detail || g.creating != "") {
				g.detail = false
				g.creating, g.tab, g.filter = "", "", ""
				m.hubAction(h, []string{"issues", "pulls"}[k], 1)
			}
		}
	})
	ui.Column(c).Padding(6, 10).Children(func() {
		ui.TextInput(c, &g.filter).Height(40).Placeholder("#   ·   " + locale.T(c, "标题") + "   ·   @").Capitalize(ui.CapitalizeNone).Autocorrect(false)
	})
	ui.Scroll(c.Key(fmt.Sprint(v.Issues, v.Page))).Grow(1).Children(func() {
		ui.Column(c).Padding(6, 10).Gap(4).Children(func() {
			if len(v.Rows) == 0 && !v.Busy {
				label := locale.T(c, "新建 PR")
				act := "pr"
				if v.Issues {
					label = locale.T(c, "新建 Issue")
					act = "create"
				}
				if m.button(c, "＋ "+label, false, g.locked()) {
					g.creating = act
				}
			}
			for _, row := range v.Rows {
				id := fmt.Sprintf("#%d", row.Number)
				if !strings.Contains(strings.ToLower(id+" "+row.Title+" @"+row.Author), strings.ToLower(g.filter)) {
					continue
				}
				key, act := "PR ", "pull"
				if v.Issues {
					key, act = "Issue ", "issue"
				}
				b := assets.Control(c.Key(id)).Label(key+id).Padding(11, 10).Radius(9).Gap(10).AlignItems(ui.Center).Disabled(g.locked())
				if g.detail && g.creating == "" && v.Item.Number == row.Number {
					b.Background(t.Accent.Alpha(.1))
				} else if b.Hovered() {
					b.Background(t.SurfaceHover)
				} else {
					b.Background(t.Surface)
				}
				b.Children(func() {
					if v.Issues {
						ui.Box(c).Size(13, 13).Radius(7).Border(2, t.Success).Center().Children(func() { ui.Box(c).Size(3, 3).Radius(2).Background(t.Success) })
					} else {
						assets.Inline(c, branch).TextColor(t.Accent)
					}
					ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
						ui.Text(c, row.Title).FontSize(14).LineHeight(1.3).FontWeight(550).MaxLines(2)
						meta := id + "    @" + row.Author
						if row.Draft {
							meta += "   ·   " + locale.T(c, "草稿")
						}
						ui.Text(c, meta).SingleLine().FontSize(12).TextColor(t.TextMuted)
					})
					assets.Inline(c, nextIcon).TextColor(t.TextMuted)
				})
				if b.Clicked() && !g.locked() {
					g.creating, g.tab = "", ""
					m.hubAction(h, act, row.Number)
				}
			}
		})
	})
	if v.More || v.Page > 1 {
		action := "pulls"
		if v.Issues {
			action = "issues"
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if glyph(c, back, "‹", false, v.Page <= 1 || g.locked()) {
				m.hubAction(h, action, v.Page-1)
			}
			ui.Text(c, fmt.Sprint(v.Page)).FontSize(12)
			if glyph(c, nextIcon, "›", false, !v.More || g.locked()) {
				m.hubAction(h, action, v.Page+1)
			}
		})
	}
}

func hubTitle(c *ui.Context, v link.GitHubView) {
	ui.Column(c).Padding(12, 14, 6, 14).Gap(4).Children(func() {
		ui.Text(c, fmt.Sprintf("#%d  %s", v.Item.Number, v.Item.Title)).FontSize(16).FontWeight(600).MaxLines(2).Selectable()
		meta := v.Head + " → " + v.Target
		if v.Commit != "" {
			meta += fmt.Sprintf("    %.10s", v.Commit)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			assets.Inline(c, branch).TextColor(c.Theme().Accent)
			ui.Text(c, meta).Grow(1).Basis(0).SingleLine().FontSize(12).TextColor(c.Theme().TextMuted).Selectable()
		})
	})
}
func hubBar(c *ui.Context, body func()) {
	line(c)
	ui.Row(c).AlignItems(ui.Center).Padding(8, 14).Gap(8).Children(body)
}
func hubPicker(c *ui.Context, people []link.Preset, id *string) {
	var ids, labels []string
	for i, a := range people {
		ids = append(ids, a.ID)
		labels = append(labels, fmt.Sprintf("%d · %s", i+1, a.Name))
	}
	pick(c, id, ids, labels, locale.T(c, "负责成员"))
}
func (m *Model) gitCreate(c *ui.Context, h *host, act string) {
	g := h.hub
	f := g.form()
	section(c, act, func() {
		if act == "create" {
			title(c, locale.T(c, "新建 Issue"))
		} else {
			title(c, locale.T(c, "新建 PR"))
			if act == "pr" {
				muted(c, fmt.Sprintf("%s · %.10s", g.view.Branch, g.view.SHA))
				field(c, locale.T(c, "目标分支"), &f.base)
				ui.Checkbox(c, &f.draft, locale.T(c, "草稿"))
			} else {
				muted(c, g.view.Head+" → "+g.view.Target)
			}
		}
		field(c, locale.T(c, "标题"), &f.title)
		muted(c, locale.T(c, "描述"))
		ui.TextArea(c, &f.body).Height(146)
	})
	hubBar(c, func() {
		if m.button(c, locale.T(c, "取消"), false, g.locked()) {
			g.creating = ""
			g.tab = ""
		}
		ui.Box(c).Grow(1)
		if m.button(c, locale.T(c, "预览"), true, g.locked() || strings.TrimSpace(f.title) == "") {
			m.exchange(h, link.GitHubRequest{Action: act, Title: f.title, Body: f.body, Base: f.base, Draft: f.draft})
		}
	})
}

func (m *Model) backGitHub(h *host, split bool) {
	g := h.hub
	if g == nil {
		h.goTo(task)
		return
	}
	v := g.view
	if v.Preview != "" {
		m.hubAction(h, "dismiss", 0)
	} else if g.returnHistory != "" && g.creating == "" && !v.Cancelable && !v.Busy {
		h.leaveGitHub()
		h.history = g.returnHistory
		g.returnHistory = ""
	} else if g.creating != "" || (!split && g.detail && !v.Busy && !v.Cancelable) {
		g.detail = false
		g.creating, g.tab = "", ""
	} else {
		h.goTo(task)
	}
}
