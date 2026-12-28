package companion

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/redact"
)

func (e *canvasEditor) storyPanel(c *ui.Context, h *host, m *Model) {
	v := h.view.Work.Studio
	if v == nil || !fullAccess(h) {
		return
	}
	if v.Planner == "" && v.Story == nil && v.Active != "storyboard" {
		if h.studio.draft != "" {
			ui.Text(c, h.studio.draft).MaxLines(2).FontSize(14).TextColor(c.Theme().TextMuted)
		}
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	t := c.Theme()
	busy := h.busy || h.outstanding != nil || h.view.Receipt == nil
	assets.Enter(c, ui.Column(c)).Gap(7).Radius(12).Border(1, t.Border).Padding(12).Background(t.Surface).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			assets.Inline(c, editorJoin).TextColor(t.Accent)
			ui.Text(c, tr("智能编排")).FontWeight(600).FontSize(15)
			ui.Spacer(c)
			ui.Text(c, v.PlannerName).FontSize(12).TextColor(t.TextMuted).SingleLine().Shrink(1)
		})
		if v.Active == "storyboard" {
			muted(c, tr("执行中"))
			assets.Activity(c, t.Accent)
			if e.storyID != "" && m.button(c, tr("停止"), false, busy) {
				m.studioSend(h, link.Operation{Mode: "pause", Node: e.storyID})
			}
			return
		}
		if p := v.Story; p != nil && p.Version == e.storyID && e.storyID != "" && p.Graph.ValidDraft() && len(p.Graph.Nodes) > 0 {
			ord := map[int]int{}
			for i, n := range p.Graph.Nodes {
				ord[n.ID] = i + 1
				title := editorTitle(c, n.Tool)
				label := fmt.Sprintf("%02d  %s", i+1, title)
				model := n.Model
				if n.Tool == "shot" {
					model = p.Graph.Image
				}
				var from []string
				for _, id := range n.Inputs {
					from = append(from, fmt.Sprintf("%02d", ord[id]))
				}
				text := n.Sampling.Continuity.Prompt(n.Text)
				if n.Tool == "join" {
					text = strings.Join(from, "  →  ")
				}
				b := assets.Control(c.Key(n.ID)).Label(label).Gap(8).AlignItems(ui.Center).MinHeight(44).Padding(0, 8).Radius(8)
				expanded := ui.Local(b, "reveal", func() bool { return false })
				fg := assets.Selection(c, b, b, *expanded)
				b.Children(func() {
					ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(fg)
					ui.Text(c, text).FontSize(12).TextColor(t.TextMuted).SingleLine().Grow(1).Basis(0)
					assets.Inline(c, nextIcon).TextColor(t.TextMuted)
				})
				if b.Clicked() {
					*expanded = !*expanded
				}
				if *expanded {
					assets.Enter(c, ui.Column(c)).Padding(8).Gap(6).Children(func() {
						if model != "" {
							ui.Text(c, model).FontSize(12).TextColor(t.Accent)
						}
						if n.Tool == "video" && len(from) > 0 {
							ui.Text(c, strings.Join(from, " + ")+"  →  "+fmt.Sprintf("%02d", i+1)).FontSize(12).TextColor(t.TextMuted)
						}
						ui.Text(c, text).FontSize(14).Selectable()
					})
				}
			}
			dismiss := func() { m.studioSend(h, link.Operation{Mode: "story-dismiss", Node: p.Version}); e.storyID = "" }
			ui.Row(c).Gap(6).Wrap().Children(func() {
				if m.button(c, tr("取消"), false, busy) {
					dismiss()
				}
				if m.action(c, tr("应用到画布"), editorJoin, true, busy) && len(e.graph.Nodes) == 0 {
					dismiss()
					*e = canvasEditor{graph: p.Graph.Clone()}
				}
			})
			return
		}
		brief := &h.studio.draft
		ui.TextAreaBase(c.Key("story-brief"), brief).Label(tr("草稿")).Height(80).FontSize(14).LineHeight(1.4).Padding(9).Background(t.Background).Radius(8).Placeholder(tr("写下想法，或粘贴材料…"))
		text := strings.TrimSpace(*brief)
		invalid := len(text) > 18000 || redact.Environment().String(text) != text
		if invalid {
			muted(c, tr("请缩短内容并移除凭据"))
		}
		muted(c, tr("仅发送草稿，生成前需确认"))
		if m.action(c, tr("让 Agent 规划"), editorJoin, true, busy || v.Active != "" || v.Planner == "" || invalid || text == "") {
			e.storyID = rand.Text()
			m.studioSend(h, link.Operation{Mode: "storyboard", Target: v.Planner, Text: text, Node: e.storyID})
		}
	})
}
