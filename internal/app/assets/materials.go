package assets

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

var MaterialIcon = Icon("pin")
var materialArt, materialClip, materialSave = Icon("palette"), Icon("play"), Icon("save")

type MaterialPanel struct {
	Open     bool
	Selected link.Output
	Picture  ui.ImageSource
	Frames   Reel
	Player   ReelPlayer
	Pending  bool
	Note     string
	filter   string
	confirm  bool
}

// The preview belongs to one published handle. Removing and re-adding the
// same bytes is a new grant and must not inherit playback or confirmation.
func (p *MaterialPanel) Select(o link.Output) {
	*p = MaterialPanel{Open: true, Selected: o, filter: p.filter}
}
func (p *MaterialPanel) Recheck(items []link.Output) {
	if p.Selected.ID != "" && !slices.Contains(items, p.Selected) {
		open := p.Open
		p.Select(link.Output{})
		p.Open = open
	}
}
func (p *MaterialPanel) Tabs(c *ui.Context, touch bool) bool {
	h := float32(30)
	if touch {
		h = 44
	}
	ui.Row(c).Gap(3).Radius(9).Background(c.Theme().Background).Padding(3).Children(func() {
		for i, key := range []string{"组件库", "共享素材"} {
			label := locale.T(c, key)
			b := Control(c).Label(label).Height(h).Center().Grow(1).Basis(0).Radius(7)
			fg := Selection(c, b, b, p.Open == (i == 1))
			b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(fg).SingleLine() })
			if b.Clicked() {
				p.Open = i == 1
				p.Player.Stop()
			}
		}
	})
	return p.Open
}

type MaterialActions struct {
	Touch, Busy, Cloud      bool
	Close                   func()
	Load, Save, Use, Remove func(link.Output)
	Extract                 func(link.Output, int)
}

func (p *MaterialPanel) Panel(c *ui.Context, items []link.Output, a MaterialActions) {
	p.Recheck(items)
	t := c.Theme()
	tr := func(s string) string { return locale.T(c, s) }
	h := float32(30)
	if a.Touch {
		h = 44
	}
	button := func(key string, ic *ui.SVG, active, disabled bool) bool {
		b := Control(c).Height(h).Radius(7).Padding(0, 9).Center().Label(tr(key)).Tooltip(tr(key)).Disabled(disabled)
		if ic != nil {
			b.Width(h).Padding(0)
		}
		fg := Selection(c, b, b, active)
		b.Children(func() {
			if ic != nil {
				PressIcon(c, b, ic).TextColor(fg)
			} else {
				ui.Text(c, tr(key)).TextColor(fg).FontSize(13).FontWeight(550).SingleLine()
			}
		})
		return !disabled && b.Clicked()
	}
	Enter(c, ui.Column(c)).Padding(9).Gap(7).Radius(11).Border(1, t.Border).Background(t.Surface).Children(func() {
		ui.Row(c).Gap(3).Wrap().AlignItems(ui.Center).Children(func() {
			for _, f := range []string{"", "png", "mp4", "wav"} {
				label := strings.ToUpper(f)
				if f == "" {
					label = "全部"
				}
				if button(label, nil, p.filter == f, false) && p.filter != f {
					p.filter = f
					if f != "" && p.Selected.Format != f {
						p.Select(link.Output{})
					}
				}
			}
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d / 32", len(items))).FontSize(12).SingleLine().TextColor(t.TextMuted)
			if button("关闭", shelfCancel, false, false) {
				p.Player.Stop()
				a.Close()
			}
		})
		if len(items) == 0 {
			ui.Column(c).AlignItems(ui.Center).Padding(20, 6).Gap(8).Children(func() {
				Heading(c, MaterialIcon).TextColor(t.Accent)
				ui.Text(c, tr("尚无共享素材")).FontSize(14).FontWeight(550)
				ui.Text(c, tr("从节点结果或交付物添加 PNG 或 MP4")+" · WAV").TextColor(t.TextMuted).FontSize(12)
			})
			return
		}
		if len(items) == 32 {
			ui.Text(c, tr("共享素材已满")).TextColor(t.Warning).FontSize(12)
		}
		o := p.Selected
		if o.ID != "" {
			Change(c, ui.Column(c).Gap(6), o.ID).Children(func() {
				if o.Format == "wav" {
					ui.Text(c, tr("在合成短片的音轨中选择 WAV")).FontSize(13).TextColor(t.TextMuted)
				} else {
					ui.Box(c).Height(162).Radius(8).Center().Clip().Background(t.Accent.Alpha(.06)).Children(func() {
						if p.Pending {
							Activity(c, t.Accent)
						} else if p.Picture != nil {
							ui.Image(c, p.Player.At(p.Frames, p.Picture)).Fill().Fit(ui.Contain)
						} else if button("预览", nil, true, false) {
							a.Load(o)
						}
					})
				}
				if p.Frames != nil {
					p.Player.Controls(c, a.Touch)
				}
				if p.Note != "" {
					ui.Text(c, tr(p.Note)).TextColor(t.Warning).FontSize(12)
				}
				if p.confirm {
					ui.Text(c, tr("已下载或用于共享画布的副本会保留。")).TextColor(t.Warning).FontSize(12)
					ui.Row(c).Wrap().Gap(5).Children(func() {
						if button("取消", nil, false, false) {
							p.confirm = false
						}
						if button("停止共享", nil, true, a.Busy) {
							p.confirm = false
							a.Remove(o)
						}
					})
				} else {
					if o.Format == "png" && a.Cloud {
						ui.Text(c, tr("请选择图片模型")).TextColor(t.TextMuted).FontSize(12)
					}
					ui.Row(c).Wrap().Gap(4).AlignItems(ui.Center).Children(func() {
						if o.Format == "png" && button("设为参考图", nil, true, a.Busy || p.Picture == nil || a.Cloud) {
							a.Use(o)
						}
						if o.Format == "mp4" && button("提取当前帧", nil, true, p.Frames == nil || a.Busy || len(items) >= 32) {
							p.Player.Stop()
							a.Extract(o, int(p.Player.pos))
						}
						ui.Spacer(c)
						if button("下载", materialSave, false, a.Busy) {
							a.Save(o)
						}
						if button("停止共享", shelfDrop, false, a.Busy) {
							p.Player.Stop()
							p.confirm = true
						}
					})
				}
			})
		}
		found := false
		for _, item := range items {
			if !item.Valid() || p.filter != "" && p.filter != item.Format {
				continue
			}
			found = true
			label := strings.ToUpper(item.Format) + "  ·  " + item.Created.Local().Format("01-02 15:04") + "  ·  " + item.ID[:4]
			b := Control(c.Key(item.ID)).Label(label).Height(h+6).Radius(8).Padding(0, 9).Gap(8).AlignItems(ui.Center)
			fg := Selection(c, b, b, item == o)
			b.Children(func() {
				ic := materialArt
				if item.Format == "wav" {
					ic = MaterialIcon
				} else if item.Format == "mp4" {
					ic = materialClip
				}
				PressIcon(c, b, ic).TextColor(fg)
				ui.Text(c, label).FontSize(12).FontFeatures("tnum").SingleLine().Grow(1).Basis(0).TextColor(fg)
				size := fmt.Sprintf("%.1f MB", float64(item.Size)/1e6)
				if item.Size < 1000000 {
					size = fmt.Sprintf("%d KB", max(1, item.Size/1000))
				}
				ui.Text(c, size).FontSize(11).TextColor(t.TextMuted)
			})
			if b.Clicked() && item != o {
				p.Select(item)
				a.Load(item)
			}
		}
		if !found {
			ui.Text(c, tr("没有匹配项")).TextColor(t.TextMuted).FontSize(13)
		}
	})
}
