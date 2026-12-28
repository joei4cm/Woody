package assets

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var CloudIcon = Icon("cloud")

// Quote the upper bound. Files and host model revisions are checked again
// at execution time, so a predicted hit cannot promise a free run.
func CloudReview(c *ui.Context, r workflow.Routine, ordinal func(int) int) {
	providers, count, upload := r.CloudNodes()
	for i := 0; i < len(r.Steps); i++ {
		if r.TrialPair(i) {
			ui.Text(c, fmt.Sprintf("%s  ·  %02d + %02d", locale.T(c, "并行试片"), ordinal(i)+1, ordinal(i+1)+1)).FontSize(13).FontWeight(550).TextColor(c.Theme().Accent)
			i++
		}
	}
	CloudNotice(c, strings.Join(providers, " + "), count, upload, r.UploadEnd())
}
func CloudNotice(c *ui.Context, providers string, count int, upload, end bool) {
	if count == 0 {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	theme := c.Theme()
	Enter(c, ui.Column(c)).Gap(5).Padding(10, 12).Radius(9).Background(theme.Warning.Alpha(.09)).Children(func() {
		ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
			Symbol(c, CloudIcon).TextColor(theme.Warning)
			ui.Text(c, providers).FontSize(14).FontWeight(600)
			ui.Text(c, fmt.Sprintf(tr("最多 %d 次云端生成"), count)).FontSize(13).TextColor(theme.TextMuted)
		})
		ui.Text(c, tr("未命中缓存时会发送提示词并可能扣费。停止等待不会取消云端任务。")).FontSize(13).LineHeight(1.45)
		if end {
			ui.Text(c, tr("首尾帧将上传到 Higgsfield")).FontSize(13).FontWeight(550)
		} else if upload {
			ui.Text(c, tr("首帧将上传到 Higgsfield")).FontSize(13).FontWeight(550)
		}
	})
}

// A nil choice leaves the existing per-node review intact. Setting a lower
// cap explicitly opts into a persistent attempt budget on the host.
func BudgetPicker(c *ui.Context, r workflow.Routine, limit **int, touch bool) {
	_, count, _ := r.CloudNodes()
	if count == 0 {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	h := float32(32)
	if touch {
		h = 44
	}
	t := c.Theme()
	value := count
	if *limit != nil {
		value = **limit
	}
	ui.Row(c).Height(h).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tr("云端调用上限")).FontSize(13).SingleLine().Shrink(1)
		if touch {
			ui.Spacer(c)
		}
		step := func(delta int, label string) bool {
			next := value + delta
			b := Control(c).Size(h, h).Center().Radius(7).Label(fmt.Sprintf("%s %d", tr("云端调用上限"), next)).Disabled(next < 0 || next > count)
			fg := Selection(c, b, b, false)
			b.Children(func() { ui.Text(c, label).FontSize(18).TextColor(fg) })
			return b.Clicked() && next >= 0 && next <= count
		}
		if step(-1, "−") {
			value--
			*limit = &value
		}
		ui.Text(c, fmt.Sprintf("%02d / %02d", value, count)).FontFeatures("tnum").FontSize(13).FontWeight(600).TextColor(t.Accent)
		if step(1, "+") {
			value++
			*limit = &value
		}
	})
	if *limit != nil {
		ui.Text(c, tr("按提交次数计，缓存和查询不占用。额度不足时暂停。")).FontSize(12).TextColor(t.TextMuted)
	}
}

func BudgetStatus(c *ui.Context, b workflow.CloudBudget) {
	if !b.Enabled {
		return
	}
	label := locale.T(c, "云端调用上限")
	if b.Blocked {
		label = locale.T(c, "调用上限不足，请重新预览")
	}
	ui.Text(c, fmt.Sprintf("%s  ·  %d / %d", label, b.Used, b.Limit)).FontSize(12).TextColor(c.Theme().Warning)
}
