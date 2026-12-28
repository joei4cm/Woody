package assets

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var SweepIcon = Icon("duplicate")

func SweepPanel(c *ui.Context, touch bool, x *workflow.Sweep, model string, capacity int) bool {
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	axes := workflow.SweepAxes(model)
	if capacity < 2 || !slices.Contains(axes, x.Axis) {
		ui.Text(c, tr("请检查工作流")).FontSize(13).TextColor(t.Warning)
		return false
	}
	h := float32(30)
	if touch {
		h = 44
	}
	apply := false
	Enter(c, ui.Column(c)).Gap(10).Padding(10).Background(t.Surface).Border(1, t.Border).Radius(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			Symbol(c, SweepIcon).TextColor(t.Accent)
			ui.Text(c, tr("批量试验")).FontSize(14).FontWeight(600).Grow(1).Basis(0)
			ui.Text(c, fmt.Sprintf("+%d", x.Count)).TextColor(t.Accent).FontSize(14).FontWeight(600)
		})
		ui.Text(c, model).SingleLine().Tooltip(model).TextColor(t.TextMuted).FontSize(12)
		ui.Row(c).Gap(4).Wrap().Children(func() {
			for _, axis := range axes {
				name := axis
				if axis == "s" {
					name = tr("时长")
				}
				if axis == "px" {
					name = tr("分辨率")
				}
				b := Control(c).Height(h).MinWidth(h).Padding(0, 8).Center().Radius(7).Label(name)
				fg := Selection(c, b, b, x.Axis == axis)
				b.Children(func() { ui.Text(c, name).FontSize(13).TextColor(fg) })
				if b.Clicked() {
					*x = workflow.NewSweep(axis, workflow.Sampling{Seed: x.Seed})
				}
			}
		})
		slider := func(k string, v *int, lo, hi int) {
			*v = max(lo, min(*v, hi))
			if lo == hi {
				return
			}
			val := float64(*v)
			label := tr(k)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, label).FontSize(12).TextColor(t.TextMuted).Width(72).SingleLine().Tooltip(label)
				ui.StepSlider(c, &val, float64(lo), float64(hi), 1).Label(label).Height(h).Grow(1).Basis(0)
				*v = int(val)
				number := fmt.Sprint(*v)
				if x.Axis == "CFG" && k != "副本数量" {
					number = fmt.Sprintf("%.1f", val/10)
				}
				ui.Text(c, number).Width(32).FontFeatures("tnum").FontSize(12)
			})
		}
		slider("副本数量", &x.Count, 2, min(x.Max()-x.Min()+1, capacity))
		slider("起点", &x.Start, x.Min(), x.Max()-(x.Count-1))
		slider("间隔", &x.Stride, 1, (x.Max()-x.Start)/(x.Count-1))
		ui.Column(c).Gap(5).Padding(9).Background(t.Accent.Alpha(.055)).Radius(8).Children(func() {
			for i, v := range x.Labels() {
				ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
					ui.Text(c, string(rune('A'+i))).FontSize(12).FontWeight(600).TextColor(t.Accent)
					ui.Box(c).Grow(1).Basis(0).Height(4).Radius(2).Background(t.Border).Children(func() {
						ui.Box(c).WidthPercent(100 * float32(x.Start+i*x.Stride) / float32(x.Max())).Height(4).Radius(2).Background(t.Accent)
					})
					ui.Text(c, v).FontSize(13).FontFeatures("tnum").FontWeight(550)
				})
			}
			if x.Axis != "Seed" && !workflow.IsCloud(model) {
				ui.Text(c, fmt.Sprintf("Seed  %d", x.Seed)).FontSize(12).TextColor(t.TextMuted)
			}
		})
		ui.Text(c, tr("仅添加副本，不改变剪辑顺序")).TextColor(t.TextMuted).FontSize(12)
		label := tr("应用到画布")
		b := Control(c).Label(label).Height(h + 2).Radius(8).Center().Background(t.Accent.Alpha(.12))
		b.Children(func() { ui.Text(c, label).TextColor(t.Accent).FontSize(14).FontWeight(550) })
		apply = b.Clicked()
	})
	return apply
}
