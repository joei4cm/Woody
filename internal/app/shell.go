package app

import (
	_ "embed"
	"fmt"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
	"woody/internal/perf"
	"woody/internal/workspace"
)

//go:embed assets/landscape.svg
var landscapeSVG []byte

var landscape = ui.MustParseSVG(landscapeSVG)

func (m *Model) header(c *ui.Context, p paint) {
	w, _ := c.Size()
	_, info := m.session.Repo()
	branch, dirty := info.Branch, info.DirtyFilesCount
	name := m.currentProjectName()
	if m.demo != demoNone {
		name, branch, dirty = "payments-api", "main", 2
	}
	if m.repoPath == "" && m.demo == demoNone {
		name = "打开项目"
		branch, dirty = "", 0
	}
	st, cancelling := m.session.State()
	busy := st == core.StatePlanning || st == core.StateRunning || cancelling
	white, mint := ui.Hex("#FFFFFF"), ui.Hex("#B6D9CF")
	ui.Row(c).Height(m.currentDensity().headerHeight()).Padding(0, 16).Gap(10).AlignItems(ui.Center).Background(ui.Hex("#103933")).Children(func() {
		ui.Row(c).Basis(0).Grow(1).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Image(c, brandMarkDark).Size(28, 28)
			ui.Text(c, "Woody").FontSize(18).Bold().TextColor(white)
			ui.Box(c).Size(1, 18).Background(ui.Hex("#41625E"))
			repo := ui.ButtonBase(c).Padding(6, 6).Gap(6).AlignItems(ui.Center).Radius(7).Disabled(!m.canSwitchRepo()).DimDisabled(false).Tooltip(name)
			repo.Children(func() {
				ui.Icon(c, iconRepo).FontSize(15).TextColor(mint)
				ui.Text(c, name).MaxWidth(max(90, w/2-390)).SingleLine().TextColor(white)
				ui.Text(c, "▾").TextColor(mint)
			})
			if repo.Clicked() {
				m.projectMenuOpen = !m.projectMenuOpen
				m.commandOpen = false
			}
			if !m.interactiveDone {
				m.interactiveDone = true
				perf.MarkEnd("window.interactive")
			}
			if branch != "" && w >= 1000 {
				ui.Icon(c, iconBranch).FontSize(14).TextColor(mint)
				ui.Text(c, branch).SingleLine().Font(fontMono).FontSize(12).TextColor(mint).Grow(1)
			}
		})
		nav := func(label string, icon *ui.SVG, active bool, fn func()) {
			btn := ui.ButtonBase(c).Height(32).Radius(8).Gap(6).Padding(0, 12).AlignItems(ui.Center)
			fg := mint
			if active {
				btn.Background(ui.Hex("#CEFAE8"))
				fg = ui.Hex("#103933")
			} else if btn.Hovered() {
				btn.Background(ui.Hex("#29554C"))
				fg = white
			}
			btn.Children(func() {
				ui.Icon(c, icon).FontSize(15).TextColor(fg)
				ui.Text(c, label).FontSize(13).Bold().TextColor(fg).SingleLine()
			})
			if btn.Clicked() {
				m.projectMenuOpen = false
				m.commandOpen = false
				fn()
			}
		}
		nav("对话", iconDM, m.page == pageDM, func() { m.page = pageDM })
		nav("协作板", iconBoard, m.page == pageBoard, func() { m.page = pageBoard })
		nav("交付物", iconCanvas, m.page == pageDelivery, func() { m.page = pageDelivery })
		ui.Row(c).Basis(0).Grow(1).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1)
			if m.fixture || m.demo != demoNone {
				pill(c, "演示", ui.Hex("#FFDA97"), ui.Hex("#50452C"), ui.Hex("#50452C"))
			}
			if busy || dirty > 0 {
				label := fmt.Sprintf("%d 个改动受保护", dirty)
				if w < 1120 {
					label = fmt.Sprintf("保护 %d 项", dirty)
				}
				if busy {
					label = "执行中"
				}
				statusDot(c, ui.Hex("#FFC275"))
				ui.Text(c, label).FontSize(12).TextColor(mint).SingleLine()
			}
			if m.page == pageDM && (m.repoPath != "" || m.demo != demoNone) {
				label := "专注"
				if m.focusMode {
					label = "展开"
				}
				nav(label, iconBoard, m.focusMode, func() { m.focusMode = !m.focusMode })
			}
			command := ui.ButtonBase(c).Height(30).Gap(6).Radius(7).Padding(0, 9).Background(ui.Hex("#29554C")).AlignItems(ui.Center).Label("命令")
			command.Children(func() {
				ui.Icon(c, iconPrompt).TextColor(mint).FontSize(14)
				ui.Text(c, "Ctrl K").Font(fontMono).FontSize(11).TextColor(white).SingleLine()
			})
			if command.Clicked() {
				m.commandOpen = !m.commandOpen
				m.projectMenuOpen = false
			}
		})
	})
}

// The same pane layout serves the live window and the screenshot fixtures.
func (m *Model) panes(c *ui.Context, p paint, main func(*ui.Context, paint)) {
	w, _ := c.Size()
	left, dm, _ := frameFor(w)
	review := m.sessionState() == core.StateReviewing || m.demo == demoReview
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		if !m.focusMode && w >= 940 {
			m.sidebar(c, p, left)
		}
		if !review || !m.focusMode {
			ui.Column(c).Width(dm).Background(p.canvas).Clip().Children(func() { m.composer(c, p) })
			ui.Box(c).Width(1).Background(p.line)
		}
		ui.Column(c).Basis(0).Grow(1).Background(p.canvas).Clip().Children(func() { main(c, p) })
	})
}
func (m *Model) sidebar(c *ui.Context, p paint, left float32) {
	ui.Column(c).Width(left - 1).Background(p.chrome).Children(func() { m.roster(c, p) })
	ui.Box(c).Width(1).Background(p.line)
}

func (m *Model) openPage(c *ui.Context, p paint) {
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(60, 20).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Width(628).Radius(22).Clip().Background(p.elevated).Border(1, p.line).Shadow(0, 12, 36, 0, ui.RGBA(15, 58, 46, .07)).Children(func() {
				ui.Column(c).Height(168).Padding(30, 32).Gap(6).Background(p.active).Children(func() {
					ui.Image(c, landscape).Size(420, 144).Absolute().Bottom(0).Right(0)
					brandMark(c, 40)
					ui.Text(c, "Woody").Bold().FontSize(32)
					ui.Text(c, "Agent 开发工作台").FontSize(14).TextColor(p.ink2)
				})
				ui.Column(c).Gap(14).Padding(28, 32).Children(func() {
					ui.Text(c, "从一个代码仓库开始").FontSize(21).Bold()
					ui.Text(c, "选定执行成员，确认计划后再改代码。审查差异和测试结果后，由你决定保留或撤销。").TextColor(p.ink2)
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						m.actionButton(c, p, "选择仓库目录…", iconRepo, true, m.opening, m.pickRepo)
						ui.Text(c, "Ctrl O").Font(fontMono).FontSize(12).TextColor(p.ink3)
						ui.Box(c).Grow(1)
						m.actionButton(c, p, "成员与设置", iconSettings, false, false, func() { m.page = pageProvider })
					})
					if m.opening {
						ui.Text(c, "正在建立工作区快照…").TextColor(p.brand)
					}
					if m.repoError != "" {
						banner(c, p, "bad", "这个目录打不开", m.repoError)
					}
					shown := 0
					for i := len(m.projects) - 1; i >= 0 && shown < 4; i-- {
						proj := m.projects[i]
						if proj.Kind != workspace.KindGitRepo {
							continue
						}
						if shown == 0 {
							ui.Box(c).Height(1).Background(p.line)
							sectionLabel(c, p, "已登记的仓库")
						}
						shown++
						b := ui.ButtonBase(c).Gap(10).Height(36).Radius(8).Padding(0, 8).AlignItems(ui.Center).Disabled(m.opening)
						if b.Hovered() {
							b.Background(p.hover)
						}
						b.Children(func() {
							ui.Icon(c, iconRepo).TextColor(p.brand)
							ui.Text(c, proj.Name).SingleLine().Bold().MaxWidth(200)
							ui.Text(c, proj.RootPath).FontSize(12).TextColor(p.ink3).SingleLine().Grow(1)
						})
						if b.Clicked() {
							m.SelectProject(proj.ID)
						}
					}
				})
			})
		})
	})
}
