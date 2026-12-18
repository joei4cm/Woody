package link

import "time"

// An alert can reach a lock screen. Keep task text and filenames out of it.
type Alert struct {
	ID, State string
	When      time.Time
	Issue     int
}

func (a Alert) Label() string {
	switch a.State {
	case "approval":
		return "工具审批"
	case "reviewing":
		return "待验收"
	case "cancelled":
		return "已停止"
	case "ready":
		return "已完成"
	case "interrupted":
		return "请重新核对任务"
	default:
		return "失败"
	}
}
