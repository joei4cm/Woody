package link

import "time"

// An alert can reach a lock screen. Keep task text and filenames out of it.
type Alert struct {
	// Receipt is projected only for authorized workbench snapshots.
	Receipt   *Activity `json:",omitempty"`
	Task      string    `json:",omitempty"`
	Request   string    `json:",omitempty"`
	Peer      bool      `json:",omitempty"`
	ID, State string
	When      time.Time
	Issue     int
}

func (a Alert) Label() string {
	switch a.State {
	case "planned":
		return "待确认"
	case "approval":
		return "工具审批"
	case "review-pending":
		return "待复核"
	case "review-findings":
		return "待审查"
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
