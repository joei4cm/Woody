package app

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
)

// Editing always restores the original prompt, including Markdown fences.
// A private turn is editable. A room post has the shared message actions.
func (m *Model) question(c *ui.Context, p paint, r *room, msg post, latest bool) ui.Element {
	row := ui.Row(c).AlignItems(ui.Center).Gap(8)
	row.Children(func() {
		ui.Box(c).Grow(1)
		show := row.Hovered() || row.FocusWithin()
		if r != nil {
			m.messageActions(c, p, r, msg, latest || show)
			ui.Text(c, msg.At.Local().Format("15:04")).FontSize(11).TextColor(p.ink3)
		} else if glyph(c, p, iconComposeNote, locale.T(c, "重新编辑"), locale.T(c, "将问题放回输入框"), false, m.waiting != nil || strings.TrimSpace(m.draft) != "", show) {
			m.draft = msg.Text
			m.thread().mode = askMode
			if msg.Phase == "plan" {
				m.thread().mode = planMode
			}
			m.focusDraft = true
		}
		width := float32(78)
		if r != nil {
			width = 68
		}
		p.fonts.Prompt(c, msg.Text, msg.Quote, width)
	})
	return row
}

func (m *Model) answer(c *ui.Context, p paint, r *room, msg post, latest bool, question, files string) ui.Element {
	mediaOnly := mediaPlaceholder(msg.Text, files)
	row := ui.Row(c).AlignItems(ui.Start).Gap(9)
	row.Children(func() {
		cfg, cli := m.binding(msg.ID)
		m.avatarBadge(c, p, cfg.AvatarID, msg.ID, 23, avatarInitial(msg.Name), p.brand)
		tools := func(visible bool) {
			if glyph(c, p, iconDuplicate, locale.T(c, "复制回答"), locale.T(c, "复制全文"), false, false, visible) {
				c.WriteClipboard(msg.Text)
			}
			if r == nil && latest && m.canRegenerate() && glyph(c, p, iconRetry, locale.T(c, "重新生成"), locale.T(c, "重新生成"), false, false, visible) {
				m.regenerate()
			}
			m.messageActions(c, p, r, msg, visible)
			if latest && m.demo == demoNone && glyph(c, p, iconFlow, locale.T(c, "转到工作流"), locale.T(c, "转到工作流"), false, false, visible) {
				m.openCreative(msg.Text)
			}
			if r == nil && (cli != "" || cfg.Route.Edit) && glyph(c, p, iconPlay, locale.T(c, "转为执行"), locale.T(c, "转为可编辑的执行方案"), false, m.waiting != nil, visible) {
				m.useTurn(turn{Question: question, Answer: msg.Text, Plan: msg.Phase == "plan"})
			}
		}
		ui.Column(c).Basis(0).Grow(1).Gap(2).Children(func() {
			var summary string
			if r == nil && latest {
				summary = m.thread().summary()
			}
			var expanded bool
			ui.Row(c).Height(26).AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Text(c, msg.Name).FontWeight(600).FontSize(14).TextColor(p.ink).SingleLine().Shrink(1).Tooltip(msg.Name)
				switch msg.Phase {
				case "idea":
					pill(c, locale.T(c, "提案"), p.brand, p.active, p.active)
				case "synthesis":
					pill(c, locale.T(c, "汇总"), p.green, p.greenBg, p.greenBg)
				case "plan":
					pill(c, locale.T(c, "方案"), p.brand, p.active, p.active)
				}
				expanded = assets.SummaryToggle(c, summary, false)
				if !msg.At.IsZero() {
					ui.Text(c, msg.At.Local().Format("15:04")).FontSize(11).TextColor(p.ink3)
				}
				if !latest && !msg.Failed && !mediaOnly {
					ui.Row(c).Gap(2).Children(func() { tools(row.Hovered() || row.FocusWithin()) })
				}
			})
			bubble := ui.Column(c).MaxWidthPercent(100).AlignSelf(ui.Start).Gap(7)
			if msg.Failed {
				bubble.Padding(8, 12).Radius(8).Background(p.redBg).Border(1, p.redEdge)
			}
			bubble.Children(func() {
				assets.SummaryBody(c, summary, expanded)
				assets.QuoteStrip(c, msg.Quote, p.ink2)
				if msg.Failed {
					ui.Text(c, msg.Text).FontSize(14).TextColor(p.red).Selectable()
					return
				}
				if mediaOnly {
					return
				}
				if msg.Phase == "synthesis" && (strings.Contains(msg.Text, "任务 · ") || strings.Contains(msg.Text, "Task · @")) {
					m.synthesisBody(c, p, msg.Text)
				} else {
					p.fonts.Answer(c, msg.Text, false)
				}
			})
			m.mediaCards(c, p, files)
			if (latest && !msg.Failed && !mediaOnly) || msg.Usage != "" {
				ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
					if latest && !msg.Failed && !mediaOnly {
						tools(true)
					}
					if msg.Usage != "" {
						ui.Box(c).Width(6)
						ui.Text(c, assets.UsageLabel(c, msg.Usage)).SingleLine().Shrink(1).FontSize(11).TextColor(p.ink3).Tooltip(msg.Usage)
					}
				})
			}
		})
	})
	return row
}

// Render task lines in order. Always pass the original message to the
// review flow, even if the model deviated from the suggested format.
func (m *Model) synthesisBody(c *ui.Context, p paint, body string) {
	lines := strings.Split(body, "\n")
	start, number := 0, 0
	for i, line := range lines {
		task, ok := taskLine(line)
		if !ok {
			continue
		}
		if prose := strings.TrimSpace(strings.Join(lines[start:i], "\n")); prose != "" {
			p.fonts.Answer(c, prose, false)
		}
		start = i + 1
		number++
		fields := strings.Split(task, " · ")
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(21, 21).Radius(7).Background(p.active).Center().Children(func() { ui.Text(c, strconv.Itoa(number)).FontSize(12).Bold().TextColor(p.brand) })
			if len(fields) == 3 && strings.HasPrefix(fields[0], "@") {
				ui.Text(c, fields[0]).FontSize(13).Bold().TextColor(p.brand).MaxWidth(112).Tooltip(fields[0]).SingleLine()
				ui.Text(c, fields[1]).Shrink(1).FontSize(14).Selectable()
				if !noDependency(fields[2]) {
					ui.Text(c, locale.T(c, "依赖 ")+fields[2]).MaxWidth(88).SingleLine().Tooltip(fields[2]).FontSize(12).TextColor(p.ink2)
				}
			} else {
				ui.Text(c, task).FontSize(14).Selectable().Shrink(1)
			}
		})
	}
	if tail := strings.TrimSpace(strings.Join(lines[start:], "\n")); tail != "" {
		p.fonts.Answer(c, tail, false)
	}
	ui.Row(c).Children(func() {
		m.actionButton(c, p, locale.T(c, "核对分工"), iconFlow, false, !m.canSwitchRepo(), func() { m.roomTask(body) })
	})
}

func responding(c *ui.Context, p paint, name, text string) {
	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			mark := assets.Symbol(c, iconAgentWoody).TextColor(p.brand)
			phase := assets.Cycle(c, mark, 1600*time.Millisecond, text == "")
			if phase > 0 {
				mark.Translate(0, -1.6*float32(math.Sin(math.Pi*float64(phase))))
			}
			ui.Text(c, name).Bold().FontSize(13).TextColor(p.brand).SingleLine().Grow(1)

		})
		if text != "" {
			ui.Column(c).PaddingLeft(32).Children(func() { p.fonts.Answer(c, text, true) })
		}
	})
}
