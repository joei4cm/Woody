package app

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Keep user text literal, including code and the exact line breaks of a prompt.
// A private turn is editable. A room post has the shared message actions.
func (m *Model) question(c *ui.Context, p paint, r *room, msg post, latest bool) {
	row := ui.Row(c).AlignItems(ui.Center).Gap(8)
	row.Children(func() {
		ui.Box(c).Grow(1)
		show := row.Hovered() || row.FocusWithin()
		if r != nil {
			m.messageActions(c, p, r, msg, latest || show)
			ui.Text(c, msg.At.Local().Format("15:04")).FontSize(11).TextColor(p.ink3)
		} else if glyph(c, p, iconRetry, "重新编辑", "将问题放回输入框", false, m.waiting != nil || strings.TrimSpace(m.draft) != "", show) {
			m.draft = msg.Text
			m.thread().mode = askMode
			if msg.Phase == "plan" {
				m.thread().mode = planMode
			}
			m.focusDraft = true
		}
		bubble := ui.Column(c).MaxWidthPercent(76).Gap(8).Padding(11, 17).Radius(18, 18, 5, 18).
			Gradient(p.primaryBg, p.primaryBg.Mix(p.primaryHover, .65), 18)
		if _, h := c.Size(); h < 700 {
			bubble.Padding(8, 15)
		}
		if r != nil {
			bubble.MaxWidthPercent(68).Shrink(1)
		}
		bubble.Children(func() {
			quoteStrip(c, msg.Quote, p.onPrimary)
			ui.Text(c, msg.Text).FontSize(15).LineHeight(1.35).TextColor(p.onPrimary).Selectable()
		})
	})
}

func quoteStrip(c *ui.Context, text string, color ui.Color) {
	if text == "" {
		return
	}
	ui.Row(c).Gap(9).AlignItems(ui.Stretch).Children(func() {
		ui.Box(c).Width(3).Radius(2).Background(color.Alpha(.55))
		ui.Text(c, text).FontSize(13).LineHeight(1.35).TextColor(color).Tooltip(text).SingleLine().Shrink(1)
	})
}

// Literal multi-line output (logs, paths, prose) must retain its newlines.
var markdownMarks = regexp.MustCompile(`(?m)\x60|\*|__|~~|\]\(|^ {0,3}(#{1,6} |[-+>] |[0-9]+[.)] |---|\|)`)

// Short prose hugs its contents. Markdown blocks get a bounded reading
// column. Leave image loading unset so model output cannot fetch resources.
func answerBody(c *ui.Context, p paint, text string, stream bool) {
	if !markdownMarks.MatchString(text) {
		ui.Text(c, text).FontSize(15).LineHeight(1.4).TextColor(p.ink).Selectable()
		return
	}
	theme := markdown.Theme{
		Font: fontUI, CodeFont: fontMono, FontSize: 15, LineHeight: 1.4, BlockSpacing: .55,
		Text: p.ink, Strong: p.ink, Muted: p.ink2, Link: p.brand, QuoteBar: p.brand, QuoteText: p.ink2,
		Code: p.brand, CodeBackground: p.active, CodeBlockBackground: p.canvas, CodeBlockBorder: p.line, CodeBlockRadius: 10,
	}
	for i := range theme.Headings {
		theme.Headings[i] = markdown.HeadingStyle{Size: max(1.0, 1.24-float32(i)*.08), Weight: 650, Top: .6, Bottom: .35}
	}
	opts := markdown.Options{Theme: &theme, WrapCode: true}
	if stream {
		markdown.Stream(c, text, &opts)
	} else {
		markdown.View(c, text, &opts)
	}
}

func (m *Model) answer(c *ui.Context, p paint, r *room, msg post, latest bool, question string) {
	row := ui.Row(c).AlignItems(ui.Start).Gap(10)
	row.Children(func() {
		cfg, cli := m.binding(msg.ID)
		m.avatarBadge(c, p, cfg.AvatarID, msg.ID, 32, avatarInitial(msg.Name), p.brand)
		tools := func(visible bool) {
			if glyph(c, p, iconDuplicate, "复制回答", "复制全文", false, false, visible) {
				c.WriteClipboard(msg.Text)
			}
			m.messageActions(c, p, r, msg, visible)
			if r == nil && (cli != "" || cfg.Route.Edit) && glyph(c, p, iconPlay, "转为执行", "转为可编辑的执行方案", false, m.waiting != nil, visible) {
				m.useTurn(turn{Question: question, Answer: msg.Text, Plan: msg.Phase == "plan"})
			}
		}
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Row(c).Height(30).AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Text(c, msg.Name).Bold().FontSize(13).TextColor(p.ink).SingleLine().Shrink(1).Tooltip(msg.Name)
				switch msg.Phase {
				case "idea":
					pill(c, "提案", p.brand, p.active, p.active)
				case "synthesis":
					pill(c, "汇总", p.green, p.greenBg, p.greenBg)
				case "plan":
					pill(c, "方案", p.brand, p.active, p.active)
				}
				if !msg.At.IsZero() {
					ui.Text(c, msg.At.Local().Format("15:04")).FontSize(11).TextColor(p.ink3)
				}
				if !latest && !msg.Failed {
					ui.Row(c).Gap(2).Children(func() { tools(row.Hovered() || row.FocusWithin()) })
				}
			})
			bubble := ui.Column(c).MaxWidthPercent(94).AlignSelf(ui.Start).Gap(9).Padding(12, 16).Radius(5, 17, 17, 17).
				Background(p.canvas.Mix(p.subtle, .55)).Border(1, p.line)
			if _, h := c.Size(); h < 700 {
				bubble.Padding(8, 14)
			}
			if msg.Failed {
				bubble.Background(p.redBg).Border(1, p.redEdge)
			}
			bubble.Children(func() {
				quoteStrip(c, msg.Quote, p.ink2)
				if msg.Failed {
					ui.Text(c, msg.Text).FontSize(14).TextColor(p.red).Selectable()
					return
				}
				if msg.Phase == "synthesis" && strings.Contains(msg.Text, "任务 · ") {
					m.synthesisBody(c, p, msg.Text)
				} else {
					answerBody(c, p, msg.Text, false)
				}
			})
			if (latest && !msg.Failed) || msg.Usage != "" {
				ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
					if latest && !msg.Failed {
						tools(true)
					}
					if msg.Usage != "" {
						ui.Box(c).Width(6)
						ui.Text(c, msg.Usage).SingleLine().Shrink(1).FontSize(11).TextColor(p.ink3).Tooltip(msg.Usage)
					}
				})
			}
		})
	})
}

// Render task lines in order. Always pass the original message to the
// review flow, even if the model deviated from the suggested format.
func (m *Model) synthesisBody(c *ui.Context, p paint, body string) {
	lines := strings.Split(body, "\n")
	start, number := 0, 0
	for i, line := range lines {
		task, ok := strings.CutPrefix(strings.TrimSpace(line), "任务 · ")
		if !ok {
			continue
		}
		if prose := strings.TrimSpace(strings.Join(lines[start:i], "\n")); prose != "" {
			answerBody(c, p, prose, false)
		}
		start = i + 1
		number++
		fields := strings.Split(task, " · ")
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(21, 21).Radius(7).Background(p.active).Center().Children(func() { ui.Text(c, strconv.Itoa(number)).FontSize(12).Bold().TextColor(p.brand) })
			if len(fields) == 3 && strings.HasPrefix(fields[0], "@") {
				ui.Text(c, fields[0]).FontSize(13).Bold().TextColor(p.brand).MaxWidth(112).Tooltip(fields[0]).SingleLine()
				ui.Text(c, fields[1]).Shrink(1).FontSize(14).Selectable()
				if fields[2] != "无" {
					ui.Text(c, "依赖 "+fields[2]).MaxWidth(88).SingleLine().Tooltip(fields[2]).FontSize(12).TextColor(p.ink2)
				}
			} else {
				ui.Text(c, task).FontSize(14).Selectable().Shrink(1)
			}
		})
	}
	if tail := strings.TrimSpace(strings.Join(lines[start:], "\n")); tail != "" {
		answerBody(c, p, tail, false)
	}
	ui.Row(c).Children(func() {
		m.actionButton(c, p, "核对分工", iconFlow, false, !m.canSwitchRepo(), func() { m.roomTask(body) })
	})
}

func responding(c *ui.Context, p paint, name, text string) {
	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, iconAgentWoody).FontSize(18).TextColor(p.brand)
			ui.Text(c, name).Bold().FontSize(13).TextColor(p.brand).SingleLine().Grow(1)

		})
		if text != "" {
			ui.Column(c).Padding(12, 16).Radius(5, 17, 17, 17).Background(p.canvas.Mix(p.subtle, .55)).Children(func() { answerBody(c, p, text, true) })
		}
	})
}
