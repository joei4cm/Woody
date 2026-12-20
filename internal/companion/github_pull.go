package companion

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

func (m *Model) gitPull(c *ui.Context, h *host) {
	g := h.hub
	v := g.view
	f := g.form()
	if g.tab == "" {
		g.tab = "discussion"
	}
	hubTitle(c, v)
	ui.Row(c).Gap(4).Padding(10, 4).Children(func() {
		for i, s := range []string{"discussion", "files", "ci"} {
			label := []string{locale.T(c, "讨论"), fmt.Sprintf("%s · %d", locale.T(c, "文件变更"), v.Count), "CI"}[i]
			if choice(c, label, g.tab == s) && !g.locked() {
				g.tab = s
				if s == "ci" {
					m.hubAction(h, "checks", 0)
				}
			}
		}
	})
	line(c)
	switch g.tab {
	case "files":
		section(c, "files"+g.key(), func() {
			for i, file := range v.Files {
				b := assets.Control(c.Key(i)).Label(file.Path).MinHeight(48).AlignItems(ui.Center).Gap(7)
				b.Children(func() {
					assets.Inline(c, branch).TextColor(c.Theme().TextMuted)
					ui.Text(c, file.Path).FontSize(13).Basis(0).Grow(1).Selectable()
					ui.Text(c, fmt.Sprintf("+%d", file.Added)).TextColor(c.Theme().Success).FontSize(12)
					ui.Text(c, fmt.Sprintf("−%d", file.Removed)).TextColor(c.Theme().Danger).FontSize(12)
				})
				if b.Clicked() && !g.locked() {
					n := i + 1
					if n == v.File {
						n = 0
					}
					m.hubAction(h, "file", n)
				}
				if v.File == i+1 {
					if v.Patch != "" {
						m.diff(c, v.Patch)
					} else {
						muted(c, locale.T(c, "请在 GitHub 查看完整内容"))
					}
				}
				line(c)
			}
			if len(v.Files) < v.Count {
				if len(v.Files) > 0 && len(v.Files)%100 == 0 && len(v.Files) < 3000 {
					if m.button(c, locale.T(c, "加载更多"), false, g.locked()) {
						m.hubAction(h, "files", 0)
					}
				} else {
					muted(c, locale.T(c, "请在 GitHub 查看完整内容"))
				}
			}
		})
	case "ci":
		section(c, "ci"+g.key(), func() {
			showEvidence(c, v, nil)
			checkRows(c, v)
			width, _ := c.Size()
			if v.Repair && gitActionRow(c, reply, fmt.Sprintf("Issue #%d  ·  %s", v.Issue, locale.T(c, "审查返修")), g.locked()) {
				g.tab = ""
				m.hubAction(h, "repair", 0)
			}
			if len(v.Readers) > 0 {
				title(c, locale.T(c, "代码审查"))
				draft := func() {
					if m.button(c, locale.T(c, "生成审查草稿"), false, g.locked() || f.body != "") {
						m.exchange(h, link.GitHubRequest{Action: "review", Reader: f.reader})
					}
				}
				if width >= 760 {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Basis(0).Children(func() { hubPicker(c, v.Readers, &f.reader) })
						draft()
					})
				} else {
					hubPicker(c, v.Readers, &f.reader)
					draft()
				}
			}
			if v.CanApprove && gitActionRow(c, ready, locale.T(c, "CI 通过后批准此版本"), g.locked() || !v.CanAuto || f.body != "") {
				m.hubAction(h, "auto", 0)
			}
			if v.State == "open" {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Children(func() {
						if v.Gate != "" {
							muted(c, locale.T(c, v.Gate))
						}
					})
					if m.button(c, locale.T(c, "压缩并合并"), true, g.locked() || !v.CanMerge) {
						m.hubAction(h, "merge", 0)
					}
				})
			}
		})
	default:
		section(c, "discussion"+g.key(), func() {
			if v.Body != "" {
				m.typePicker.Active.Answer(c, v.Body, false)
			}
		})
		ui.Column(c).Gap(6).Padding(12, 6).Children(func() {
			if v.CanApprove {
				ui.Row(c).Gap(3).Children(func() {
					for _, a := range []string{"comment", "approve", "changes"} {
						if choice(c, hubActionName(c, a), f.mode == a) {
							f.mode = a
						}
					}
				})
			} else {
				f.mode = "comment"
			}
			_, height := c.Size()
			ui.TextArea(c, &f.body).Height(min(112, height*.14)).Placeholder(locale.T(c, "评论"))
		})
		hubBar(c, func() {
			muted(c, hubActionName(c, f.mode))
			ui.Box(c).Grow(1)
			if m.button(c, locale.T(c, "预览"), true, g.locked() || (strings.TrimSpace(f.body) == "" && f.mode != "approve")) {
				m.exchange(h, link.GitHubRequest{Action: f.mode, Body: f.body})
			}
		})
	}
}
func checkRows(c *ui.Context, v link.GitHubView) {
	t := c.Theme()
	passed := 0
	for _, x := range v.Checks {
		if x.State == "success" {
			passed++
		}
	}
	if len(v.Checks) > 0 {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, fmt.Sprintf("CI   %d / %d", passed, len(v.Checks))).FontSize(14).FontWeight(600)
			ui.Row(c).Grow(1).Basis(0).Gap(3).Children(func() {
				for _, v := range v.Checks {
					ui.Box(c).Grow(1).Basis(0).Height(4).Radius(2).Background(checkColor(c, v.State))
				}
			})
		})
	}
	if len(v.Checks) == 0 {
		muted(c, locale.T(c, "CI 未通过或证据不完整"))
	}
	for i, check := range v.Checks {
		color := checkColor(c, check.State)
		state := check.State
		switch state {
		case "success":

			state = locale.T(c, "通过")
		case "in_progress", "queued", "waiting", "pending", "requested":

			state = locale.T(c, "进行中")
		}
		ui.Row(c.Key(i)).MinHeight(40).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(8, 8).Radius(4).Background(color)
			ui.Text(c, check.Name).Grow(1).Basis(0).FontSize(13)
			ui.Text(c, state).FontSize(12).TextColor(color)
			if check.URL != "" && glyph(c, copyIcon, locale.T(c, "复制"), false, false) {
				c.WriteClipboard(check.URL)
			}
		})
		if check.Summary != "" {
			ui.Text(c, check.Summary).Selectable().FontSize(12).TextColor(t.TextMuted)
		}
	}
	line(c)
}

func checkColor(c *ui.Context, state string) ui.Color {
	switch state {
	case "success":
		return c.Theme().Success
	case "in_progress", "queued", "waiting", "pending", "requested":
		return c.Theme().Warning
	default:
		return c.Theme().Danger
	}
}
func gitActionRow(c *ui.Context, icon *ui.SVG, name string, disabled bool) bool {
	t := c.Theme()
	b := assets.Control(c).Label(name).Gap(8).Padding(11, 10).MinHeight(48).Radius(8).AlignItems(ui.Center).Disabled(disabled)
	fg := t.Accent
	if disabled {
		fg = t.TextMuted
	}
	b.Children(func() {
		face := assets.Feedback(c, ui.Box(c).Absolute().ZIndex(-1).IgnoreInput(true).Top(8).Bottom(8).Left(0).Right(0).Radius(8).Background(t.SurfaceHover))
		if b.Pressed() || b.Hovered() {
			face.Background(t.SurfacePressed)
		}
		assets.PressIcon(c, b, icon).TextColor(fg)
		ui.Text(c, name).FontSize(13).FontWeight(550).TextColor(fg).Basis(0).Grow(1)
		assets.Inline(c, nextIcon).TextColor(t.TextMuted)
	})
	return b.Clicked() && !disabled
}
