package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
)

var iconPanels = assets.Icon("panels")

type paneSet struct {
	Left, Secondary, Editor, Output, Footer assets.Pane
}
type workLayout struct {
	sets map[string]*paneSet
	open bool
	err  string
}

func (m *Model) layoutKey() string {
	switch m.page {
	case pageResearch:
		return "会话"
	case pageOverview:
		return "项目概览"
	case pageProvider:
		return "成员设置"
	case pageBoard:
		return "协作板"
	case pageDelivery:
		return "交付物"
	}
	if m.sessionState() == core.StateReviewing || m.demo == demoReview {
		return "审查"
	}
	return "项目对话"
}

func (m *Model) panels() *paneSet {
	return m.panelSet(m.layoutKey())
}

func (m *Model) panelSet(k string) *paneSet {
	if m.layout.sets[k] == nil {
		m.layout.sets[k] = &paneSet{}
	}
	return m.layout.sets[k]
}

func (m *Model) layoutPath() string {
	return filepath.Join(filepath.Dir(m.appearancePath), "panels.json")
}

func (m *Model) loadLayout() {
	b, _ := os.ReadFile(m.layoutPath())
	if json.Unmarshal(b, &m.layout.sets) != nil || m.layout.sets == nil {
		m.layout.sets = map[string]*paneSet{}
	}
}

func (m *Model) saveLayout() {
	if m.demo != demoNone {
		return
	}
	m.layout.err = ""
	if savePreference(m.layoutPath(), m.layout.sets) != nil {
		m.layout.err = "无法保存布局，仅在当前窗口生效"
	}
}

func (m *Model) layoutDialog(c *ui.Context, p paint) {
	if !m.layout.open {
		return
	}
	w, h := c.Size()
	a := m.panels()
	ui.DialogBase(c, &m.layout.open, func(bg, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(bg, panel, p, 406)
		ui.Text(c, locale.T(c, m.layoutKey())+locale.T(c, " · 布局")).FontSize(17).Bold()
		ui.Text(c, locale.T(c, "拖动分隔线或用加减键调节，尺寸单位为 dp。")).FontSize(12).TextColor(p.ink2)
		ui.Scroll(c).MaxHeight(h * .53).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				l, d, r := frameFor(w)
				switch m.page {
				case pageOverview:
					a.Left.Controls(c, locale.T(c, "项目列表"), 218, 174, w*.34, 24, m.saveLayout)
					a.Secondary.Controls(c, locale.T(c, "任务摘要"), 268, 214, 375, 24, m.saveLayout)
				case pageResearch:
					a.Left.Controls(c, locale.T(c, "会话列表"), min(218, w*.205), 156, w*.28, 24, m.saveLayout)
					a.Secondary.Controls(c, locale.T(c, "项目资料"), min(252, w*.236), 208, w*.34, 24, m.saveLayout)
				case pageProvider:
					a.Left.Controls(c, locale.T(c, "成员与目录"), w*r, 300, w-418, 24, m.saveLayout)
				case pageDM:
					a.Left.Controls(c, locale.T(c, "成员栏"), l, 182, rosterLimit(w), 24, m.saveLayout)
					if !canCompose(m.sessionState()) && m.repoPath != "" || m.demo != demoNone {
						a.Secondary.Controls(c, locale.T(c, "任务摘要"), d, 224, summaryLimit(w, m.leftSize(w)), 24, m.saveLayout)
					}
					if m.layoutKey() == "审查" {
						a.Output.Controls(c, locale.T(c, "测试输出"), 134, 80, h*.4, 24, m.saveLayout)
					}
				}
				if m.page == pageResearch || m.page == pageDM && canCompose(m.sessionState()) {
					m.habits.Controls(c, false)
					a.Editor.Controls(c, locale.T(c, "输入区"), 92, 80, h*.38, 24, m.saveLayout)
				}
				if m.page == pageBoard && m.boardDetail != "" {
					a.Output.Controls(c, locale.T(c, "任务详情"), 146, 100, h*.4, 24, m.saveLayout)
				}
				if m.page != pageResearch && m.page != pageOverview {
					a.Footer.Controls(c, locale.T(c, "底部操作栏"), m.currentDensity().footerHeight(), m.currentDensity().footerHeight(), 92, 8, m.saveLayout)
				}
			})
		})
		if m.layout.err != "" {
			ui.Text(c, locale.T(c, m.layout.err)).TextColor(p.red)
		}
		ui.Row(c).Gap(8).Children(func() {
			m.actionButton(c, p, locale.T(c, "恢复默认布局"), iconRetry, false, false, func() { *a = paneSet{}; m.focusMode = false; m.saveLayout() })
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "完成"), iconReady, true, false, func() { m.layout.open = false })
		})
	})
}

func rosterLimit(w float32) float32        { return min(390, w*.31) }
func summaryLimit(w, left float32) float32 { return min(500, w-left-432) }
func (m *Model) leftSize(w float32) float32 {
	l, _, _ := frameFor(w)
	if m.focusMode {
		return 0
	}
	return m.panels().Left.Extent(l, 182, rosterLimit(w))
}

func (m *Model) showEditor(c *ui.Context, p paint) bool {
	a := m.panels()
	if !a.Editor.Hidden {
		return true
	}
	ui.Row(c).Height(32).Center().Gap(12).Children(func() {
		if glyph(c, p, iconPrompt, locale.T(c, "展开输入区"), locale.T(c, "展开输入区 · Ctrl J"), false, false, true) {
			a.Editor.Hidden = false
			m.saveLayout()
		}
		if m.page == pageDM && m.waiting != nil {
			m.actionButton(c, p, locale.T(c, "停止请求"), iconStop, false, false, m.waiting)
		}
	})
	return false
}

func (m *Model) editorSize(c *ui.Context, auto float32) float32 {
	_, h := c.Size()
	return m.panels().Editor.Extent(auto, 80, h*.38)
}

func (m *Model) editorGrip(c *ui.Context, height float32) {
	_, h := c.Size()
	m.panels().Editor.Grip(c, locale.T(c, "输入区"), false, -1, height, 80, h*.38, m.saveLayout)
}

func (m *Model) rosterGrip(c *ui.Context, width float32) {
	w, _ := c.Size()
	m.panels().Left.Grip(c, locale.T(c, "成员栏"), true, 1, width, 182, rosterLimit(w), m.saveLayout)
}

func (m *Model) toggleBar(side bool) {
	a := m.panels()
	bar := &a.Footer
	if side {
		if m.page == pageBoard || m.page == pageDelivery {
			return
		}
		m.focusMode = false
		bar = &a.Left
	} else if m.page == pageResearch || m.page == pageDM && canCompose(m.sessionState()) {
		bar = &a.Editor
	} else if m.page == pageOverview {
		return
	}
	bar.Hidden = !bar.Hidden
	m.saveLayout()
}

// Project mode returns to the last surface for this checkout. The explicit
// overview shortcut remains a stable destination, even during a run.
func (m *Model) projectDestination() page {
	if m.page == pageResearch && m.repoPath != "" && m.repoPath == m.projectRepo {
		return m.projectPage
	}
	return pageOverview
}

func (m *Model) viewSwitcher(c *ui.Context, p paint) {
	project := m.projectDestination()
	width, _ := c.Size()
	detailed := width >= 1350 || (m.page == pageResearch || m.repoPath == "") && width >= 880
	hint := locale.T(c, "项目概览 · Ctrl 5")
	if project != pageOverview {
		hint = m.currentProjectName() + " · " + locale.T(c, map[page]string{pageDM: "项目对话", pageBoard: "协作板", pageDelivery: "交付物"}[project])
	}
	ui.Row(c).Role(ui.RoleTabList).Gap(2).Radius(8).Padding(2).Background(p.ink.Alpha(.045)).Children(func() {
		for _, v := range []struct {
			title string
			dest  page
			hint  string
		}{{locale.T(c, "会话"), pageResearch, locale.T(c, "跨项目会话 · Ctrl 4")}, {locale.T(c, "项目"), project, hint}} {
			selected := (v.dest == pageResearch) == (m.page == pageResearch) && !(m.page == pageDM && m.repoPath == "")
			b := assets.Control(c).Role(ui.RoleTab).AccessSelected(selected).Label(v.title+locale.T(c, "视图")).Height(24).MinWidth(45).Padding(0, 7).Radius(6).Center().Gap(5).Tooltip(v.hint)
			col := p.ink2
			if selected {
				b.Background(p.canvas).Shadow(0, 1, 3, 0, ui.RGBA(15, 18, 34, .1))
				col = p.ink
			} else if b.Hovered() {
				b.Background(p.active)
			}
			b.Children(func() {
				if detailed {
					icon := iconDM
					if v.dest != pageResearch {
						icon = iconRepo
					}
					assets.TabInk(c, b, selected, icon, col)
				}
				ui.Text(c, v.title).FontSize(13).SingleLine().FontWeight(500).TextColor(col)
				if n := m.research.current; !selected && v.dest == pageResearch && n != nil && n.draft != "" {
					ui.Box(c).Size(5, 5).Radius(3).Background(p.brand)
				}
			})
			if b.Clicked() {
				m.page = v.dest
				m.projectMenuOpen = false
				m.commandOpen = false
			}
		}
	})
}

func (m *Model) toggleInspector(c *ui.Context, p paint, name string) *assets.Pane {
	bar := &m.panelSet(name).Secondary
	name = locale.T(c, name)
	label := locale.T(c, "隐藏") + name
	if bar.Hidden {
		label = locale.T(c, "展开") + name
	}
	if glyph(c, p, iconPanels, label, label, !bar.Hidden, false, true) {
		bar.Hidden = !bar.Hidden
		m.saveLayout()
	}
	return bar
}
