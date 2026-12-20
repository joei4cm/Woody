package app

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
)

type projectSwitch struct {
	open                           bool
	path, project, problem, record string
	transfer                       *projectTransfer
}

func (m *Model) requestSwitch(target projectSwitch) {
	if !m.canSwitchRepo() || target.path == "" && target.project == "" {
		return
	}
	if target.path != "" {
		if path, err := filepath.Abs(target.path); err == nil {
			target.path = path
		}
	}
	if target.project == "" && target.path != "" {
		for _, pr := range m.projects {
			if pr.RootPath == target.path {
				if _, ok := m.researchProject(pr.ID); ok {
					target.project = pr.ID
					break
				}
			}
		}
	}
	if m.sharing.host != nil && target.path != m.repoPath {
		target.open = true
		m.switching = target
		return
	}
	m.openTarget(target)
}

// Pausing closes all listeners. Only the original repository may resume
// trusted grants. Explicit Stop Sharing still revokes them and removes data.
func (m *Model) pauseShare() bool {
	if m.sharing.host == nil {
		return true
	}
	if p := m.sharing.pool; p != nil {
		cfg := p.config
		cfg.Paused = true
		if !m.saveContinuity() || p.store.Save("config", cfg) != nil {
			m.switching = projectSwitch{open: true, problem: "无法保存接续进度"}
			return false
		}
		p.config = cfg
	}
	m.endSharing(true)
	return true
}

func (m *Model) switchDialog(c *ui.Context, p paint) {
	s := &m.switching
	if !s.open {
		return
	}
	ui.DialogBase(c, &s.open, func(bg, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(bg, panel, p, 516)
		if s.problem != "" {
			ui.Text(c, locale.T(c, "这个目录打不开")).FontSize(16).Bold()
			ui.Text(c, locale.T(c, s.problem)).TextColor(p.red).MaxLines(4)
			m.actionButton(c, p, locale.T(c, "关闭"), nil, false, false, func() { s.open = false })
			return
		}
		ui.Text(c, locale.T(c, "切换项目")).Bold().FontSize(17)
		name := filepath.Base(s.path)
		for _, pr := range m.projects {
			if pr.ID == s.project {
				name = pr.Name
				break
			}
		}
		ui.Text(c, m.currentProjectName()+"  →  "+name).FontSize(14).FontWeight(500).SingleLine().Tooltip(name)
		if s.path != "" {
			p.fonts.Monospace(ui.Text(c, s.path)).FontSize(12).TextColor(p.ink2).MaxLines(2).Tooltip(s.path)
		}
		if m.sharing.host != nil {
			ui.Text(c, fmt.Sprintf(locale.T(c, "暂停 %d 台设备的连接。重开原项目时恢复长期授权，临时设备需重新配对。"), len(m.sharing.host.Devices()))).FontSize(13)
			names := ""
			for i, d := range m.sharing.host.Devices() {
				if i >= 4 {
					names += " …"
					break
				}
				if i != 0 {
					names += "  ·  "
				}
				names += d.Name
			}
			if names != "" {
				ui.Text(c, names).FontSize(12).TextColor(p.ink2).MaxLines(2)
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(6).Wrap().Children(func() {
			if _, ok := m.researchProject(s.project); ok {
				m.actionButton(c, p, locale.T(c, "只读查看"), iconRepo, false, false, func() {
					if m.research.current == nil {
						m.newNotebook()
					}
					m.page = pageResearch
					m.research.source, m.research.path = s.project, "."
					m.previewExcerpt()
					m.research.browse = true
					s.open = false
				})
			}
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { s.open = false })
			m.actionButton(c, p, locale.T(c, "暂停共享并切换"), iconForward, true, !m.canSwitchRepo(), func() {
				s.open = false
				m.openTarget(*s)
			})
		})
	})
	if !s.open {
		*s = projectSwitch{}
	}
}
