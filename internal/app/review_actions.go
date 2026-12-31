package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
)

type reviewTools struct {
	folded                                            map[string]bool
	navigator                                         reviewMap
	recheckConsent                                    *repairCycle
	loopConsent                                       string
	secondReaderID, chooseForReport                   string
	panel, reader                                     string
	sideBySide                                        bool
	read                                              map[string]bool
	readDiff                                          string
	feedbackOpen, decisionOpen, roundOnly, includeLog bool
	feedback, quote, decision, actionError            string
	hunk                                              int
}

func (m *Model) reviewBar(c *ui.Context, p paint, rev *core.Review) {
	locked := rev.TestStatus == core.TestRunning
	ui.Row(c).Padding(6, 12).Gap(6).AlignItems(ui.Center).Children(func() {
		m.actionButton(c, p, locale.T(c, "保存审查"), nil, false, locked, func() { m.openSaves(true) })
		if rev.Round > 1 {
			m.dispatchChip(c, p, locale.T(c, "累计"), !m.roundOnly, func() { m.roundOnly = false })
			m.dispatchChip(c, p, locale.T(c, "本轮"), m.roundOnly, func() { m.roundOnly = true })
		} else {
			ui.Text(c, locale.T(c, "点击差异行可评论")).FontSize(11).TextColor(p.ink3).SingleLine().Grow(1)
		}
		ui.Box(c).Grow(1)
		if rev.Round > 1 {
			m.actionButton(c, p, locale.T(c, "上一轮"), nil, false, locked, func() { m.openDecision("回到上一轮") })
		}
		m.actionButton(c, p, locale.T(c, "局部处理"), nil, false, locked || m.roundOnly, func() { m.openDecision("") })
		if !m.borrowedBatch() {
			m.actionButton(c, p, locale.T(c, "继续修改"), iconDM, false, locked, func() { m.openFeedback("") })
		}
	})
	if m.borrowedBatch() {
		ui.Text(c, locale.T(c, assets.NewLoanPlan)).Padding(4, 14).TextColor(p.ink2).FontSize(12)
	}
	if rev.Notice != "" {
		ui.Text(c, rev.Notice).Padding(4, 14).TextColor(p.amber).FontSize(12)
	}
	if rev.Answer != "" {
		ui.Scroll(c).MaxHeight(68).Children(func() { ui.Text(c, rev.Answer).FontSize(assets.ReadingSize(c, 13)).TextColor(p.ink2).Padding(4, 14) })
	}
}
func (m *Model) openFeedback(quote string) {
	if m.borrowedBatch() {
		m.actionError = assets.NewLoanPlan
		return
	}
	m.feedbackOpen = true
	m.quote = quote
	m.includeLog = false
	m.actionError = ""
}
func (m *Model) openDecision(d string) {
	m.decision = d
	m.decisionOpen = true
	m.hunk = -1
	if d == "" && !m.roundOnly {
		nav := &m.navigator
		if len(nav.points) > 0 && nav.files[nav.points[nav.cursor].File] == m.diffFile {
			count := 0
			for _, pt := range nav.points[:nav.cursor] {
				if nav.files[pt.File] == m.diffFile {
					count++
				}
			}
			if m.session.SupportsHunks(m.diffFile) {
				m.hunk = count
			}
		}
	}
	m.actionError = ""
}
func reviewExcerpt(log, root string) string { return limited(reviewPatch(log, "", root), 5000) }
func (m *Model) followUp(rev *core.Review, excerpt string) {
	if m.borrowedBatch() {
		m.actionError = assets.NewLoanPlan
		return
	}
	text := strings.TrimSpace(m.feedback)
	if text == "" {
		m.actionError = "请填写修改意见"
		return
	}
	if m.quote != "" {
		text += fmt.Sprintf("\n差异行（仅作证据） · %q", m.quote)
	}
	if m.includeLog && rev.OutputTail != "" {
		text += fmt.Sprintf("\n测试输出（仅作证据） · %q", excerpt)
	}
	if err := m.session.Revise(text); err != nil {
		m.actionError = err.Error()
		return
	}
	m.recordTask(core.StatePlanned)
	m.reviewTools = reviewTools{}
	m.diffFile = ""
}
func (m *Model) reviewDialogs(c *ui.Context, p paint) {
	if !m.feedbackOpen && !m.decisionOpen {
		return
	}
	r := m.session.Review()
	if r == nil {
		return
	}
	ui.DialogBase(c, &m.feedbackOpen, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(back, panel, p, 550)
		ui.Text(c, locale.T(c, "继续修改")).Bold().FontSize(19)
		if m.quote != "" {
			p.fonts.Monospace(ui.Text(c, m.quote).MaxLines(3)).FontSize(12).TextColor(p.ink2)
		}
		ui.TextArea(c, &m.feedback).Height(116).Placeholder(locale.T(c, "告诉 Agent 要保留什么、如何修改…"))
		if r.OutputTail != "" {
			m.dispatchChip(c, p, locale.T(c, "附上测试输出"), m.includeLog, func() { m.includeLog = !m.includeLog })
			if m.includeLog {
				ui.Scroll(c).MaxHeight(78).Children(func() {
					p.fonts.Monospace(ui.Text(c, reviewExcerpt(r.OutputTail, m.repoPath))).TabSize(4).FontSize(p.fonts.CodeSize(c, 12))
				})
			}
		}
		ui.Text(c, locale.T(c, "反馈会写入任务历史。核对计划后继续，上一轮可以恢复。")).FontSize(12).TextColor(p.ink2)
		if m.actionError != "" {
			ui.Text(c, locale.T(c, m.actionError)).TextColor(p.red)
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { m.feedbackOpen = false })
			m.actionButton(c, p, locale.T(c, "核对修改"), iconPlan, true, false, func() { m.followUp(r, reviewExcerpt(r.OutputTail, m.repoPath)) })
		})
	})
	if len(r.Files) == 0 && m.decision != "回到上一轮" && m.decision != "保护外部编辑" {
		return
	}
	ui.DialogBase(c, &m.decisionOpen, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(back, panel, p, 580)
		name := m.diffFile
		if name == "" && len(r.Files) > 0 {
			name = r.Files[0]
		}
		if m.decision == "保护外部编辑" {
			ui.Text(c, locale.T(c, "保护外部编辑")).Bold()
			ui.Text(c, locale.T(c, "外部改动的文件将退出待审范围。保留磁盘内容，清除旧轮次并重新核对差异。"))
			ui.Text(c, scrub(r.Notice)).MaxLines(6)
		} else if m.decision == "回到上一轮" {
			ui.Text(c, locale.T(c, m.decision)).FontSize(18).Bold()
			ui.Text(c, fmt.Sprintf(locale.T(c, "恢复至第 %d 轮的文件与审查结果。本轮改动将撤销。"), r.Round-1))
		} else {
			ui.Text(c, locale.T(c, "局部处理 · ")+name).SingleLine().Bold().FontSize(18)
			var hunks []string
			if section := splitDiff(r.Diff)[name]; section != nil && m.session.SupportsHunks(name) {
				for _, line := range section.lines {
					if strings.HasPrefix(line, "@@ ") {
						hunks = append(hunks, line)
					}
				}
			}
			ui.Scroll(c).MaxHeight(172).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					m.dispatchChip(c, p, locale.T(c, "整个文件"), m.hunk < 0, func() { m.hunk = -1; m.decision = "" })
					for i, title := range hunks {
						m.dispatchChip(c, p, title, m.hunk == i, func() { m.hunk = i; m.decision = "" })
					}
				})
			})
			ui.Text(c, locale.T(c, "保留后该部分将从待审查范围中移除。撤销会改动磁盘，需要重新测试。局部处理后不能再回到上一轮。")).FontSize(13)
			if m.riskAck() {
				ui.Text(c, locale.T(c, assets.RiskNotice)).FontSize(12).TextColor(p.red)
			}
			if r.TestStatus == core.TestFailed {
				ui.Text(c, locale.T(c, "当前测试失败，请确认是否仍要保留。")).TextColor(p.amber)
			}
			ui.Row(c).Gap(10).Children(func() {
				for _, label := range []string{"保留所选", "撤销所选"} {
					m.dispatchChip(c, p, locale.T(c, label), m.decision == label, func() { m.decision = label })
				}
			})
		}
		if m.actionError != "" {
			ui.Text(c, locale.T(c, m.actionError)).TextColor(p.red)
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { m.decisionOpen = false })
			m.actionButton(c, p, locale.Confirm(c, m.decision), nil, true, m.decision == "", func() {
				var err error
				if m.decision == "回到上一轮" {
					err = m.session.PreviousReview()
				} else if m.decision == "保护外部编辑" {
					err = m.session.ProtectEdits()
				} else {
					err = m.session.DecideChange(name, m.hunk, m.decision == "保留所选")
				}
				if err != nil {
					m.actionError = err.Error()
					return
				}
				m.finishDecision()
			})
		})
	})
}

func (m *Model) finishDecision() {
	m.retireReview()
	m.diffFile = ""
	m.reviewTools = reviewTools{}
	m.recordTask(m.sessionState())
	if m.sessionState() == core.StateKept && !m.independentRun {
		m.draft = ""
		m.thread().attachments = nil
		m.thread().proposal = ""
	}
}
