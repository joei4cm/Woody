package app

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/locale"
)

func (m *Model) studioButtons(c *ui.Context, p paint) {
	for _, tool := range []struct {
		key, label string
		icon       *ui.SVG
	}{
		{"files", locale.T(c, "文件变更"), iconRepo}, {"history", locale.T(c, "工作时间线"), iconHistory}, {"review", locale.T(c, "独立复核"), iconScan},
	} {
		active := m.panel == tool.key
		if glyph(c, p, tool.icon, tool.label, tool.label, active || tool.key == "review" && m.inspection != nil, false, true) {
			m.loopConsent = ""
			m.recheckConsent = nil
			m.chooseForReport = ""
			m.panel = tool.key
			if active {
				m.panel = ""
			}
		}
	}
	if m.practice != nil && glyph(c, p, assets.Experiment, locale.T(c, "项目经验"), locale.T(c, "项目经验"), m.trialRunning(), false, true) {
		m.openPreferences(settingsLearning)
	}
	label := locale.T(c, "并排差异")
	if glyph(c, p, iconLayout, label, label, m.sideBySide, false, true) {
		m.sideBySide = !m.sideBySide
	}
}

func (m *Model) studioPanel(c *ui.Context, p paint, r *core.Review) {
	if m.readDiff != r.Diff || m.read == nil {
		m.folded = map[string]bool{}
		m.read = map[string]bool{}
		m.readDiff = r.Diff
	}
	if m.panel == "" || r.Stale {
		return
	}
	_, height := c.Size()
	limit := min(240, height*.30)
	if m.panel == "history" {
		limit = min(226, height*.24)
	}
	if m.panel == "review" && m.inspection != nil && m.inspection.view.RetryID != "" {
		limit = min(308, height*.34)
	}
	assets.Enter(c, ui.Column(c).Padding(4, 12).Gap(4).Background(p.subtle)).Children(func() {
		ui.Scroll(c).Key(m.panel).MaxHeight(limit).Children(func() {
			ui.Column(c).Gap(5).Padding(4).Children(func() {
				switch m.panel {
				case "files":
					count := 0
					for _, f := range r.Files {
						if m.read[f] {
							count++
						}
					}
					ui.Text(c, fmt.Sprintf("%s   %d / %d", locale.T(c, "已读"), count, len(r.Files))).FontSize(12).TextColor(p.ink2)
					assets.StepTrack(c, count, len(r.Files), false)
					last := ""
					for _, name := range r.Files {
						dir := path.Dir(name)
						if dir != last && dir != "." {
							branch := assets.Control(c).MinHeight(28).AlignItems(ui.Center).Gap(6).Padding(0, 6).Label(dir + "/")
							branch.Children(func() {
								angle := float32(0)
								if m.folded[dir] {
									angle = -90
								}
								if !c.Preferences().ReduceMotion {
									angle = branch.Animate("dir", angle, assets.ChangeTime)
								}
								assets.Inline(c, iconDown).Rotate(angle).TextColor(p.ink3)
								ui.Text(c, dir+"/").FontSize(12).TextColor(p.ink2).SingleLine()
							})
							if branch.Clicked() {
								m.folded[dir] = !m.folded[dir]
							}
						}
						last = dir
						if m.folded[dir] {
							continue
						}
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							checked := m.read[name]
							if glyph(c, p, iconCheck, locale.T(c, "已读")+" · "+name, locale.T(c, "已读"), checked, false, true) {
								m.read[name] = !checked
							}
							b := assets.Control(c).Label(name).Tooltip(name).Height(28).Radius(6).Grow(1).Basis(0).Padding(0, 6).AlignItems(ui.Center)
							if b.Hovered() || m.diffFile == name {
								b.Background(p.active)
							}
							b.Children(func() { ui.Text(c, path.Base(name)).FontSize(13).SingleLine().Grow(1) })
							if b.Clicked() {
								m.roundOnly = false
								m.diffFile = name
								m.navigator.reveal = name
								m.panel = ""
							}
						})
					}
				case "history":
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						assets.Symbol(c, iconHistory).TextColor(p.brand)
						ui.Text(c, locale.T(c, "工作时间线")).FontWeight(600).FontSize(13).Basis(0).Grow(1)
						if glyph(c, p, iconClose, locale.T(c, "收起")+" · "+locale.T(c, "工作时间线"), locale.T(c, "收起"), false, false, true) {
							m.panel = ""
						}
					})
					assets.TaskCost(c, m.taskUsage())
					assets.Timeline(c, m.timeline(), &m.timelineRow, false)
				case "review":
					m.inspector(c, p, r)
				}
			})
		})
	})
}

func (m *Model) inspector(c *ui.Context, p paint, r *core.Review) {
	view := m.reviewReport()
	if view != nil && view.RetryID != "" && view.RetryID != m.chooseForReport && m.recheckConsent == nil && m.loopConsent == "" {
		assets.Enter(c, ui.Column(c).Gap(5).Padding(7, 10).Radius(8).Background(p.canvas).Border(1, p.line)).Children(func() {
			assets.ReaderTracks(c, view)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, assets.RetryNotice)).FontSize(12).TextColor(p.ink2).Basis(0).Grow(1)
				m.actionButton(c, p, locale.T(c, "选择成员"), nil, false, false, func() { m.chooseForReport = view.RetryID })
				m.actionButton(c, p, locale.T(c, "重试失败批次"), iconRetry, true, r.TestStatus == core.TestRunning, func() {
					m.actionError = ""
					if err := m.retryInspection(view.RetryID); err != nil {
						m.actionError = err.Error()
					}
				})
			})
		})
	} else if view != nil && view.Running {
		m.actionButton(c, p, locale.T(c, "停止复核"), iconStop, false, false, m.stopInspection)
	} else {
		task := m.session.Task()
		ids := slices.DeleteFunc(m.reviewReaderIDs(), func(id string) bool { return !m.independent(id, task) })
		if len(ids) == 0 {
			ui.Text(c, locale.T(c, "请配置另一位可只读复核的成员。")).FontSize(13).TextColor(p.ink2)
		} else {
			if !slices.Contains(ids, m.reader) {
				m.reader = ids[0]
			}
			v := m.session.Live()
			var extra []string
			if m.secondReaderID == m.reader || !slices.Contains(ids, m.secondReaderID) {
				m.secondReaderID = ""
			}
			names := scrub(m.agentDisplayName(m.reader))
			if m.secondReaderID != "" {
				extra = []string{m.secondReaderID}
				names += " · " + scrub(m.agentDisplayName(m.secondReaderID))
			}
			token := v.Phase + "|" + m.reader + "|" + m.secondReaderID
			can := m.canCycle(v)
			if loop := m.cycleView(); loop != nil && loop.CanRecheck && m.recheckConsent == m.cycle {
				assets.Enter(c, ui.Column(c).Gap(6).Padding(8, 10).Radius(9).Background(p.canvas).Border(1, p.line)).Children(func() {
					ui.Text(c, loop.Reviewer).FontSize(13).FontWeight(600)
					ui.Text(c, locale.T(c, assets.RecheckNotice)).FontSize(12).TextColor(p.ink2)
					p.fonts.Monospace(ui.Text(c, scrub(r.TestCommand)).FontSize(12))
					ui.Row(c).Gap(6).Children(func() {
						m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { m.recheckConsent = nil })
						m.actionButton(c, p, locale.Confirm(c, "复测并复核"), iconPlay, true, false, func() {
							m.recheckConsent = nil
							if err := m.recheckLoop(); err != nil {
								m.actionError = err.Error()
							}
						})
					})
				})
			} else if can && m.loopConsent == token {
				assets.Enter(c, ui.Column(c).Gap(5).Padding(8, 10).Radius(9).Background(p.canvas).Border(1, p.line)).Children(func() {
					ui.Text(c, scrub(task.AgentRef.Name)+"   →   "+names).FontSize(13).FontWeight(600)
					if m.batch != nil {
						ui.Text(c, locale.T(c, assets.OwnerNotice)).FontSize(12).TextColor(p.ink2)
					}
					ui.Text(c, locale.T(c, assets.BatchNotice)).FontSize(12).TextColor(p.ink2)
					ui.Text(c, locale.T(c, assets.RepairNotice)).FontSize(12).TextColor(p.ink2)
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						p.fonts.Monospace(ui.Text(c, scrub(r.TestCommand)).FontSize(12).Basis(0).Grow(1))
						m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { m.loopConsent = "" })
						m.actionButton(c, p, locale.Confirm(c, "自动返修"), iconPlay, true, false, func() {
							m.loopConsent = ""
							m.actionError = ""
							if err := m.startCycle(m.reader, c.Locale(), extra...); err != nil {
								m.actionError = err.Error()
							}
						})
					})
				})
			} else {
				picker := func() {
					choose(c, m.reader, m.memberOptions(ids), func(id string) { m.reader = id; m.loopConsent = "" })
				}
				width, _ := c.Size()
				if len(ids) > 1 {
					options := []option{{"", locale.T(c, "第二位审查成员（可选）")}}
					for _, opt := range m.memberOptions(ids) {
						if opt.key != m.reader {
							options = append(options, opt)
						}
					}
					ui.Row(c).Height(32).Gap(6).Children(func() {
						ui.Row(c).Basis(0).Grow(1).Children(picker)
						ui.Row(c).Basis(0).Grow(1).Children(func() {
							choose(c, m.secondReaderID, options, func(id string) { m.secondReaderID = id; m.loopConsent = "" })
						})
					})
				} else if width < 1150 {
					ui.Row(c).Height(32).Children(picker)
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if width >= 1150 && len(ids) == 1 {
						ui.Row(c).Grow(1).Basis(0).Height(32).Children(picker)
					}
					m.actionButton(c, p, locale.T(c, "复核差异与风险"), iconScan, false, r.TestStatus == core.TestRunning, func() {
						m.actionError = ""
						m.loopConsent = ""
						if err := m.inspectReview(m.reader, c.Locale(), extra...); err != nil {
							m.actionError = err.Error()
						}
					})
					if can {
						m.actionButton(c, p, locale.T(c, "自动返修"), iconPlay, false, false, func() { m.loopConsent = token })
					}
				})
				ui.Text(c, locale.T(c, assets.BatchNotice)).FontSize(12).TextColor(p.ink2)
			}
		}
	}
	if m.actionError != "" {
		ui.Text(c, locale.T(c, m.actionError)).TextColor(p.red).FontSize(12)
	}
	assets.IssueHistory(c, m.cycleView(), false)
	assets.Findings(c, view, false, func(f link.Finding) {
		m.roundOnly = false
		m.panel = ""
		m.diffFile = f.File
		m.navigator.reveal = f.File
		d := &m.sharing
		d.patchFile, d.patchRound = f.File, false
		d.patchRows = &ui.ListState{}
		d.patchRows.ScrollTo(f.Row-1, ui.Start)
		d.patchPoint = assets.ReadingPoint{Jump: f.Row}
	}, func(f link.Finding) {
		m.feedback = strings.TrimSpace(m.feedback + "\n" + assets.FindingDraft(c, f))
		m.openFeedback("")
	})
}

// One probe per host, regardless of the number of devices polling. Confirm
// the inexpensive signal against the full snapshot before invalidating it.
func (m *Model) probeReview(r *core.Review) {
	if r.Stale || r.TestStatus == core.TestRunning || m.probingReview || time.Now().Before(m.nextReviewProbe) {
		return
	}
	m.probingReview = true
	session := m.session
	go func() {
		drift := session.ReviewDrift()
		m.mu.Lock()
		defer m.mu.Unlock()
		m.probingReview = false
		m.nextReviewProbe = time.Now().Add(5 * time.Second)
		if drift && session == m.session && session.CheckReview() == core.ErrReviewChanged {
			m.confirmKeep, m.confirmRevert, m.includeLog = false, false, false
			m.stopInspection()
			m.finishCycle(m.cycle, "审查已变化，请重新核对")
			m.poke()
		}
	}()
}
