package assets

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var stageNames = map[string]string{
	workflow.StageUpload: "正在上传", workflow.StageSubmit: "正在提交",
	workflow.StageWait: "等待结果", workflow.StageQueue: "排队中",
	workflow.StageGenerate: "正在生成", workflow.StageSample: "采样",
	workflow.StageReceive: "正在接收", workflow.StageJoin: "正在合成",
}

func NodeStatus(c *ui.Context, n link.NodeProgress) string {
	if !n.Valid(2*workflow.MaxIdeas + 1) {
		return locale.T(c, "执行中")
	}
	label := locale.T(c, stageNames[n.Stage])
	if n.Total > 0 {
		label += fmt.Sprintf("  %d / %d", n.Value, n.Total)
	}
	return label
}

func NodeTrack(c *ui.Context, n link.NodeProgress) {
	if n.Valid(2*workflow.MaxIdeas+1) && n.Total > 0 {
		StepTrack(c, n.Value, n.Total, false)
	} else {
		Activity(c, c.Theme().Accent)
	}
}

// NodeMeters keeps sample counts separate from the plan's delivered count.
// One independent track per concurrent take. No simulated percentages.
func NodeMeters(c *ui.Context, live [2]link.NodeProgress, steps int) {
	t := c.Theme()
	for i, n := range live {
		if !n.Valid(steps) || i > 0 && n.Ordinal == live[0].Ordinal {
			continue
		}
		key := fmt.Sprintf("%02d", n.Ordinal)
		Enter(c, ui.Column(c).Key("node-meter/"+key)).Gap(6).Radius(9).Background(t.Accent.Alpha(.055)).Padding(9, 10).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Text(c, key).FontSize(12).FontFeatures("tnum").FontWeight(600).TextColor(t.Accent)
				ui.Text(c, n.Provider).SingleLine().Grow(1).Basis(0).FontSize(13).FontWeight(550)
				Change(c, ui.Text(c, NodeStatus(c, n)), n.Stage).FontSize(12).FontFeatures("tnum").FontWeight(550).TextColor(t.Accent).SingleLine().Shrink(1)
			})
			NodeTrack(c, n)
		})
	}
}
