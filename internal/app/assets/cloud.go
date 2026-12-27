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
