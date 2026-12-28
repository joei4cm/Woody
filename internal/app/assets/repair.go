package assets

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var repairText = map[workflow.FaultCode]string{
	workflow.FaultMemory:      "显存不足。先释放其他 GPU 任务，再单独运行此节点。",
	workflow.FaultLoRA:        "模型或权重不可用。刷新模型列表，核对节点的选择。",
	workflow.FaultModel:       "模型或权重不可用。刷新模型列表，核对节点的选择。",
	workflow.FaultExtension:   "检查 ComfyUI 缺失的节点和依赖，重启后刷新连接。",
	workflow.FaultLocal:       "检查主机上的 ComfyUI 是否正在运行。",
	workflow.FaultQueue:       "生成失败，请检查模型与节点",
	workflow.FaultAuth:        "请检查云端授权",
	workflow.FaultQuota:       "核对余额和限流窗口，恢复后再继续。",
	workflow.FaultTools:       "检查 TapNow 工具、画幅和任务查询权限。",
	workflow.FaultCloud:       "请在服务商处核对生成结果",
	workflow.FaultMedia:       "结果校验失败。请核对源文件的格式和完整性。",
	workflow.FaultFrame:       "输入已变化。请恢复原文件或重新选择参考图。",
	workflow.FaultAudio:       "检查原声是否存在，或重新选择共享 WAV。",
	workflow.FaultEditor:      "请检查 FFmpeg 和 FFprobe",
	workflow.FaultStorage:     "保存失败，请检查目录权限",
	workflow.FaultPlan:        "请检查工作流",
	workflow.FaultInterrupted: "执行曾中断，请先核对外部操作再重试。",
	workflow.FaultDelivery:    "请核对任务",
}

// RepairCard uses local evidence immediately. A separate, clearly labeled
// request can ask for a second opinion, which is plain text with no actions.
func RepairCard(c *ui.Context, report link.Repair, steps int, uncertain, touch bool, planner string, busy bool, review func(), apply func()) (open bool) {
	if !report.Incident.Valid(steps) {
		return
	}
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	h := float32(29)
	if touch {
		h = 46
	}
	panel := Enter(c, ui.Column(c).Key(report.Incident.ID))
	panel.Gap(7).Padding(11).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(4).Background(t.Warning)
			ui.Text(c, tr("生成诊断")).FontSize(14).FontWeight(600).Grow(1).Basis(0)
			if planner != "" && !report.Checking && report.Advice == "" {
				label := "Agent · " + tr("复核")
				b := Control(c).Label(label).Height(h).Radius(7).Center().Padding(0, 10).Disabled(busy)
				fg := Selection(c, b, b, true)
				b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(fg) })
				if b.Clicked() && !busy {
					review()
				}
			}
		})
		for _, f := range report.Incident.Findings {
			if f.Code == "" {
				continue
			}
			label := f.Provider
			if f.Code == workflow.FaultLoRA {
				label += "  ·  LoRA"
			}
			if f.Node != 0 {
				label = fmt.Sprintf("%02d   %s", f.Node, f.Provider)
			}
			if f.Receipt {
				label += "   ·   " + tr("已有回执，继续时查询原任务")
			}
			ui.Text(c, label).FontFeatures("tnum").FontWeight(550).FontSize(12).TextColor(t.Accent)
			ui.Text(c, tr(repairText[f.Code])).FontSize(13).LineHeight(1.45)
		}
		if uncertain {
			ui.Text(c, tr("请先核对队列，重试可能重复执行")).FontSize(13).TextColor(t.Warning)
		}
		switch {
		case report.Checking:
			Activity(c, t.Accent)
		case report.Advice != "":
			ui.Box(c).Height(1).Background(t.Border)
			ui.Text(c, "Agent · "+tr("复核")).FontSize(12).TextColor(t.Accent).FontWeight(600)
			ui.Text(c, report.Advice).FontSize(13).LineHeight(1.5).Selectable()
		case report.Unavailable:
			ui.Text(c, tr("复核不可用，已保留本地诊断")).FontSize(12).TextColor(t.TextMuted)
		case planner != "":
			ui.Text(c, planner+" · "+tr("复核仅发送故障类型、进度和修复选项")).FontSize(12).TextColor(t.TextMuted)
		}
		if apply != nil && !report.Checking && report.Remedy.Kind != "" && report.Remedy.Node == report.Incident.Findings[0].Node {
			open = remedyPreview(c, panel, report, h, busy, apply)
		}
	})
	return open
}

// The host supplies an enum and numbers. Neither button labels nor the
// confirmation callback are taken from model text.
func remedyPreview(c *ui.Context, panel ui.Element, report link.Repair, h float32, busy bool, apply func()) bool {
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	p := report.Remedy
	var delta, trade string
	switch p.Kind {
	case workflow.ReduceFrame:
		delta = fmt.Sprintf("%d × %d  →  %d × %d", p.Width, p.Height, p.Width/2, p.Height/2)
		trade = tr("降低分辨率，细节会减少")
	case workflow.SkipLoRA:
		delta = "LoRA  →  " + tr("关闭")
		trade = tr("停用 LoRA，外观可能变化")
	case workflow.SilentCut:
		delta = fmt.Sprintf("%s  %d  →  0", tr("音轨"), p.Tracks)
		trade = tr("静音导出，保留原片和配音文件")
	default:
		return false
	}
	expanded := ui.Local(panel, "fix/"+report.Incident.ID, func() bool { return false })
	label := tr("修复方案")
	b := Control(c).Height(h).Label(label).Gap(7).Padding(0, 8).AlignItems(ui.Center).Radius(7).Background(t.Accent.Mix(t.Surface, .92))
	if b.Clicked() {
		*expanded = !*expanded
	}
	b.Children(func() {
		angle := float32(0)
		if *expanded {
			angle = 90
		}
		if !c.Preferences().ReduceMotion {
			angle = b.Animate("show", angle, ChangeTime)
		}
		Inline(c, nextChange).Rotate(angle).TextColor(t.Accent)
		if report.Suggested {
			label = "Agent · " + label
		}
		ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(t.Accent).Grow(1).Basis(0)
		ui.Text(c, fmt.Sprintf("%02d", p.Node)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
	})
	if !*expanded {
		return false
	}
	Enter(c, ui.Column(c)).Gap(5).Padding(2, 6).Children(func() {
		ui.Text(c, delta).FontFeatures("tnum").FontSize(15).FontWeight(600)
		ui.Text(c, trade).FontSize(13)
		ui.Text(c, tr("仅本机执行，保留已完成结果，不改画布")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
			for i, label := range []string{tr("取消"), tr("确认修复并执行")} {
				b := Control(c).Height(h).Label(label).Disabled(busy).Radius(7).Center().Padding(0, 10)
				fg := Selection(c, b, b, i == 1)
				b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(fg) })
				if b.Clicked() && !busy {
					*expanded = false
					if i == 1 {
						apply()
					}
				}
			}
		})
	})
	return true
}
