package assets

import (
	"github.com/egoist/mygo/ui"

	"woody/internal/locale"
)

var (
	accessKey   = Icon("key")
	accessFiles = Icon("diff")
	accessRead  = Icon("show")
	accessPause = Icon("stop")
)

// MemberAccess describes the draft's configured policy, independently of
// availability, login and connection tests. Never imply a CLI is read-only.
func MemberAccess(c *ui.Context, cli, acp, edit, disabled bool, policy string) {
	t := c.Theme()
	icon, color, key := accessRead, t.TextMuted, "只读对话"
	switch {
	case disabled:
		icon, color, key = accessPause, t.Warning, "已停用"
	case cli && acp:
		icon, key = accessKey, "逐次确认"
		switch policy {
		case "scope":
			key, color = "自动批准已授权文件", t.Warning
		case "deny":
			key = "拒绝额外权限"
		case "": // The host asks for each request.
		default:
			key = "工具审批"
		}
	case cli:
		icon, key = runTool, "本机 CLI"
	case edit:
		icon, color, key = accessFiles, t.Accent, "确认后编辑"
	}
	if c.Preferences().HighContrast {
		color = t.Text
	}
	label := locale.T(c, key)
	if cli && acp && !disabled {
		label = "ACP · " + label
	}
	Change(c, Feedback(c, ui.Row(c)).AlignItems(ui.Center).Gap(5).Padding(4, 7).Radius(7).Background(color.Alpha(.085)), key).Children(func() {
		Inline(c, icon).TextColor(color)
		ui.Text(c, label).Tooltip(label).FontSize(LabelSize(c, 12)).TextColor(color).FontWeight(550).Shrink(1)
	})
}
