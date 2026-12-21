package link

import "time"

// An alert can reach a lock screen. Keep task text and filenames out of it.
type Alert struct {
	// Receipt is projected only for authorized workbench snapshots.
	Decision  string    `json:",omitempty"`
	Shared    bool      `json:",omitempty"`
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
	case "personal":
		return "工作流已完成"
	case "personal-failed":
		return "请检查工作流"
	case "planned":
		return "待确认"
	case "approval":
		switch a.Decision {
		case "allowOnce":
			return "已允许一次"
		case "denyOnce":
			return "已拒绝"
		case "expired":
			return "审批已失效"
		case "closed":
			return "已处理"
		}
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
