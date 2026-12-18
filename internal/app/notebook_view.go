package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
)

// Keep scope next to the send button. These controls change the payload,
// never the stored conversation or the list of selected references.
func (m *Model) noteContext(c *ui.Context, p paint, n *notebook, h float32) {
	panel := assets.Enter(c, ui.Column(c).Key(n).Radius(12).Gap(9).Border(1, p.line).Background(p.canvas).Padding(12))
	panel.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
			for _, opt := range []struct {
				name string
				only bool
			}{{locale.T(c, "仅本条消息"), true}, {locale.T(c, "带上历史和引用"), false}} {
				b := assets.Control(c).Height(29).Padding(0, 9).Radius(7).Gap(5).Shrink(1).AlignItems(ui.Center).Label(opt.name)
				ink := p.ink2
				if opt.only == n.isolated {
					b.Background(p.active)
					ink = p.brand
				} else if b.Hovered() {
					b.Background(p.hover)
				}
				b.Children(func() {
					if opt.only == n.isolated {
						assets.Inline(c, iconKeep).TextColor(ink)
					}
					ui.Text(c, opt.name).FontSize(12).SingleLine().Shrink(1).TextColor(ink)
				})
				if b.Clicked() {
					n.isolated = opt.only
				}
			}
			ui.Spacer(c)
			if glyph(c, p, iconClose, locale.T(c, "关闭"), locale.T(c, "关闭"), false, false, true) {
				n.inspect = false
			}
		})
		type preview struct {
			draft, member, tag string
			only               bool
			turns              int
			refs               []excerpt
			body               []rune
			problem            string
			page               int
		}
		s := ui.Local(panel, "request", func() preview { return preview{} })
		if s.body == nil && s.problem == "" || s.draft != n.draft || s.only != n.isolated || s.member != n.member || s.tag != c.Locale() || s.turns != len(n.turns) || !slices.Equal(s.refs, n.refs) {
			*s = preview{draft: n.draft, member: n.member, tag: c.Locale(), only: n.isolated, turns: len(n.turns), refs: slices.Clone(n.refs)}
			_, _, err := n.prompt(strings.TrimSpace(n.draft))
			if err != nil {
				s.problem = err.Error()
			} else {
				s.body = []rune(n.previewMessage(c))
			}
		}
		if s.problem != "" {
			ui.Text(c, locale.T(c, s.problem)).TextColor(p.red).FontSize(12)
			return
		}
		const size = 1200
		pages := (len(s.body) + size - 1) / size
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			assets.Inline(c, iconSend).TextColor(p.ink3)
			ui.Text(c, locale.T(c, "发送范围")+" · "+m.agentDisplayName(n.member)).SingleLine().FontSize(12).Grow(1).Basis(0).TextColor(p.ink2)
			if pages > 1 {
				if glyph(c, p, iconBack, locale.T(c, "上一页"), locale.T(c, "上一页"), false, s.page == 0, true) {
					s.page--
				}
				ui.Text(c, fmt.Sprintf("%d / %d", s.page+1, pages)).FontSize(12).TextColor(p.ink3)
				if glyph(c, p, iconForward, locale.T(c, "下一页"), locale.T(c, "下一页"), false, s.page == pages-1, true) {
					s.page++
				}
			}
		})
		ui.Scroll(c).Key(s.page).MaxHeight(min(126, h*.15)).Children(func() {
			ui.Text(c, string(s.body[s.page*size:min(len(s.body), (s.page+1)*size)])).Selectable().FontSize(13).LineHeight(1.45)
		})
	})
}

func (m *Model) noteDialog(c *ui.Context, p paint) {
	l, n := &m.research.library, m.research.current
	if !l.open {
		return
	}
	w, h := c.Size()
	ui.DialogBase(c, &l.open, func(bg, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(bg, panel, p, min(540, w-32))
		ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
			assets.Heading(c, iconHistory).TextColor(p.brand)
			ui.Text(c, locale.T(c, "本机会话")).Grow(1).FontWeight(600).FontSize(17)
			if glyph(c, p, iconClose, locale.T(c, "关闭"), locale.T(c, "关闭"), false, false, true) {
				l.open = false
			}
		})
		ui.Column(c).Gap(10).Padding(14).Radius(10).Background(p.subtle).Children(func() {
			ui.Text(c, locale.T(c, "手动保存对话和草稿到本机明文文件，不含引用附件。恢复后默认只发送新消息。")).FontSize(13).LineHeight(1.45).TextColor(p.ink2)
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, notebookTitle(n, c.Locale())).FontSize(13).Grow(1).Basis(0).SingleLine()
				if l.saved {
					assets.Enter(c, ui.Row(c).Gap(6).AlignItems(ui.Center)).Children(func() {
						assets.Symbol(c, iconKeep).TextColor(p.brand)
						ui.Text(c, locale.T(c, "已保存到本机")).FontSize(13).TextColor(p.brand)
					})
				} else {
					m.actionButton(c, p, locale.T(c, "保存到本机"), iconSave, true, n.cancel != nil || l.deleting != "" || len(n.turns) == 0 && strings.TrimSpace(n.draft) == "", func() {
						if len(l.entries) >= libraryLimit {
							l.problem = "本机存档已满，请先删除旧存档"
							return
						}
						if err := m.archiveNote(n); err != nil {
							l.problem = "本机保存失败，请检查磁盘权限"
							return
						}
						m.openNotes()
						l.saved = true
					})
				}
			})
		})
		if l.problem != "" {
			ui.Text(c, locale.T(c, l.problem)).TextColor(p.red).FontSize(13)
		}
		if len(l.entries) == 0 {
			ui.Text(c, locale.T(c, "会话仅在当前窗口保留")).TextColor(p.ink3).FontSize(13)
			return
		}
		ui.Scroll(c).MaxHeight(max(92, h*.46)).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				for _, entry := range l.entries {
					row := ui.Row(c).Key(entry.id).Gap(6).AlignItems(ui.Center)
					assets.Change(c, row, l.deleting == entry.id).Children(func() {
						if l.deleting == entry.id {
							ui.Column(c).Gap(4).Grow(1).Basis(0).Children(func() {
								ui.Text(c, entry.title).SingleLine().FontSize(13)
								ui.Text(c, locale.T(c, "只删除本机存档，当前窗口内容保留。")).FontSize(12).TextColor(p.red)
							})
							m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { l.deleting = "" })
							m.actionButton(c, p, locale.T(c, "删除存档"), iconTrash, false, false, func() {
								if m.useNote(entry.id, true) != nil {
									l.problem = "无法移除本机记录"
									return
								}
								m.openNotes()
							})
							return
						}
						b := assets.Control(c).Label(entry.title).Tooltip(locale.T(c, "恢复进度")).Grow(1).Basis(0).Height(58).Padding(0, 10).Radius(9).Gap(10).AlignItems(ui.Center).Disabled(l.deleting != "")
						if b.Hovered() {
							b.Background(p.active)
						}
						b.Children(func() {
							assets.PressIcon(c, b, iconDM).TextColor(p.brand)
							ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
								ui.Text(c, entry.title).SingleLine().FontSize(14).FontWeight(500)
								ui.Text(c, entry.saved.Local().Format("2006-01-02  15:04:05")).FontSize(12).TextColor(p.ink3)
							})
							assets.Inline(c, iconForward).TextColor(p.ink3)
						})
						if b.Clicked() && m.useNote(entry.id, false) != nil {
							l.problem = "本机记录不可读"
						}
						if glyph(c, p, iconTrash, locale.T(c, "删除存档"), locale.T(c, "删除存档"), false, l.deleting != "", true) {
							l.deleting = entry.id
						}
					})
				}
			})
		})
	})
}

// Show user content in reading order, without the transport's quoting
// syntax or the model-facing instructions. Scope is shared with prompt.
func (n *notebook) previewMessage(c *ui.Context) string {
	history, refs := n.context()
	var parts []string
	for _, t := range history {
		parts = append(parts, locale.T(c, "对话")+"  ·  "+t.question, t.name+"  ·  "+t.answer)
	}
	for _, r := range refs {
		parts = append(parts, r.name+" / "+r.path+"\n"+r.body)
	}
	q := strings.TrimSpace(n.draft)
	if q == "" {
		q = locale.T(c, "会话草稿")
	}
	parts = append(parts, q)
	return scrub(strings.Join(parts, "\n\n"))
}
