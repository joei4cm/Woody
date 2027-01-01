package link

import (
	"woody/internal/arena"
	"woody/internal/conductor"
	"woody/internal/learning"
	"woody/internal/modelopts"
	"woody/internal/workflow"
)

// Only projected for a full grant, separately from the read-only task view.
// ChatOptions contains only user-facing choices. A source is an ID, never
// a credential, URL, executable path or command line.
type ChatOptions struct {
	Window                              int `json:",omitempty"`
	Source, Output, Effort, Temperature string
	Context                             string `json:",omitempty"` // legacy senders only, never accepted as a limit
	NoStream                            bool
}
type ContextUsage struct {
	Used, Size int
	Reported   bool
}

// DraftLimit bounds plain text copied from a device, in UTF-8 bytes.
const DraftLimit = 6000

// DraftOffer is projected only into the recipient's authenticated snapshot.
type DraftOffer struct {
	ID, Member, Text string
}

// RepairLoop is display-only. No model output or user instructions are
// accepted from the client when starting a cycle.
type RepairLoop struct {
	Issues                          []ReviewIssue `json:",omitempty"`
	Pending, CheckOnly, CanRecheck  bool          `json:",omitempty"`
	Reviewer, Writer, Stage, Reason string
	Round, Found, Remaining         int
	Active, Stopping                bool
}

// ReviewIssue holds a historical label only. Jump and quote always require
// a Finding with coordinates validated against the current patch.
type ReviewIssue struct {
	ID, First, Last, Line  int
	File, Reason, Severity string
	Open                   bool
}

const MaxRepairs = 2

// TaskUsage covers provider calls observed on this host for this run.
// Missing usage is not treated as a zero-cost invocation.
type TaskUsage struct {
	Calls, Reported, Priced, Tokens int
	Cost                            float64
}

type Workbench struct {
	Crew          []conductor.Agent `json:",omitempty"`
	Arena         *arena.View       `json:",omitempty"`
	Learning      *learning.View    `json:",omitempty"`
	Borrowed      bool              `json:",omitempty"`
	Studio        *StudioView       `json:",omitempty"`
	TaskUsage     *TaskUsage        `json:",omitempty"`
	ReplySummary  string            `json:",omitempty"`
	CanRegenerate bool              `json:",omitempty"`
	Loop          *RepairLoop       `json:",omitempty"`
	Timeline      []TimelineItem    `json:",omitempty"`
	// Display names only. Empty on older hosts.
	ConfiguredLSP, TextOnlyLanguages string      `json:",omitempty"`
	CanCode, ScopedCode, AutoRepair  bool        `json:",omitempty"`
	MediaInputs                      bool        `json:",omitempty"`
	SupportsPositions                bool        `json:",omitempty"`
	Position                         *Position   `json:",omitempty"`
	PositionID, PlanID               string      `json:",omitempty"`
	MessageBase                      int         `json:",omitempty"`
	DeviceLabel                      string      `json:",omitempty"`
	Offer                            *DraftOffer `json:",omitempty"`
	TakenDraft                       string      `json:",omitempty"`
	// Empty for older hosts. The pending text stays on the receiving desktop.
	DraftInbox                                                               string `json:",omitempty"`
	Push                                                                     PushStatus
	PermissionGoal                                                           string       `json:",omitempty"`
	CurrentTask                                                              string       `json:",omitempty"`
	Alerts                                                                   []Alert      `json:",omitempty"`
	Cluster                                                                  *Cluster     `json:",omitempty"`
	Routes                                                                   []Assignment `json:",omitempty"`
	Node                                                                     string       `json:",omitempty"`
	Permission                                                               *ToolRequest `json:",omitempty"`
	PermissionMillis                                                         int64        `json:",omitempty"`
	GitHub                                                                   bool         `json:",omitempty"`
	Controls                                                                 modelopts.Controls
	Codex                                                                    modelopts.Catalog `json:",omitempty"`
	Window                                                                   ContextUsage
	Chat                                                                     ChatOptions
	Scene                                                                    string `json:",omitempty"`
	SkipTests                                                                bool
	Conflicts                                                                []string
	Presets                                                                  []Preset
	Revision, Member, Group, Problem, Usage, Model                           string
	Truncated, Ready, Waiting, Conflict, HasDraft, CanChat, CanWrite, InRoom bool
	Members                                                                  []Member
	Groups                                                                   []Group
	Messages                                                                 []Message
	Tasks                                                                    []Task
	Review                                                                   *Review
	Aside, AsideQuestion                                                     string
	Asking, SavedChat, SavedReview                                           bool
	Extensions                                                               []Extension
	Tools                                                                    []Tool
	Service, Result                                                          string
	Calling                                                                  bool
}
type Preset struct{ ID, Name string }
type Member struct {
	Lendable bool `json:",omitempty"`
	// Only the ACP policy category is shared. The client cannot set host policy.
	ToolPolicy                                                            string `json:",omitempty"`
	Controls                                                              modelopts.Controls
	WindowSize                                                            int    `json:",omitempty"`
	ACP                                                                   bool   `json:",omitempty"`
	AvatarID                                                              string `json:",omitempty"`
	CLI, Edit, NoStream, Locked                                           bool
	ID, Name, Role, Specialty, Personality, Skills, Prompt, Source, Model string
	Managed, Disabled, Writer, Reader                                     bool
}
type Group struct {
	ID, Name string
	Members  []string
}
type Message struct {
	Media                     string `json:",omitempty"`
	Anchor                    string `json:",omitempty"`
	Phase                     string `json:",omitempty"`
	Failed                    bool   `json:",omitempty"`
	Name, Text, Quote, Member string
	Mine, Pending, Proposal   bool
}
type Task struct {
	Issue, Pull            int `json:",omitempty"`
	ID, Goal, Owner, State string
	Parts                  []Part
}
type Part struct {
	Node, Peer                                string `json:",omitempty"`
	Member, Goal, Scope, Status, Kind, Backup string
	After                                     []int
}

// ChangePoint identifies a single hunk. File indexes Review.Files, Line is
// the new source line (negative for a deletion in the original). Row is
// one-based in the displayed diff page. Trace means cited by failed output.
type ChangePoint struct {
	StartPage, StartRow                   int `json:",omitempty"`
	File, Line, Added, Removed, Page, Row int
	Trace                                 bool `json:",omitempty"`
}

type Review struct {
	TeamRepair                              bool          `json:",omitempty"`
	History                                 *Inspection   `json:",omitempty"`
	NeedsRiskAck                            bool          `json:",omitempty"`
	CanLoop                                 bool          `json:",omitempty"`
	CanInspect                              bool          `json:",omitempty"`
	Reviewers                               []string      `json:",omitempty"`
	Inspection                              *Inspection   `json:",omitempty"`
	Stale                                   bool          `json:",omitempty"`
	Changes, RoundChanges                   []ChangePoint `json:",omitempty"`
	PatchID                                 string        `json:",omitempty"`
	RoundPages                              int           `json:",omitempty"`
	Pages                                   int           `json:",omitempty"`
	Hunks                                   map[string][]string
	Round                                   int
	Diff, RoundDiff, Output, Answer, Notice string
	Files                                   []string
	Partial, CanRetest                      bool
}
type Extension struct{ ID, Name, Kind, Content, Address string }
type Tool struct{ Name, Description, Schema string }

// The host resolves member and tool IDs from its own configuration.
type Operation struct {
	Arena                                                  *arena.Action        `json:",omitempty"`
	Learning                                               *learning.Action     `json:",omitempty"`
	Audition                                               workflow.TrialChoice `json:",omitzero"`
	Reference                                              *ReferenceCard       `json:",omitempty"`
	MaterialFrame                                          int                  `json:",omitempty"`
	CloudLimit                                             int                  `json:",omitempty"`
	CloudApproved                                          bool                 `json:",omitempty"`
	OriginID, OriginVersion, OriginMeta                    string               `json:",omitempty"`
	MergeChoices                                           map[int]bool         `json:",omitempty"`
	CanvasNode                                             int                  `json:",omitempty"`
	CanvasVersion, Meta                                    string               `json:",omitempty"`
	Pinned                                                 bool                 `json:",omitempty"`
	Canvas                                                 *CanvasSlot          `json:",omitempty"`
	Media                                                  string               `json:",omitempty"`
	AcceptRisk                                             bool                 `json:",omitempty"`
	ScopedCode, AutoRepair                                 bool                 `json:",omitempty"`
	Position                                               *Position            `json:",omitempty"`
	Node, Peer                                             string               `json:",omitempty"`
	Chat                                                   ChatOptions
	Revision, Kind, Target, Text, Mode, Quote, Path, Model string
	Members                                                []string
	Profile                                                *Member
	Parts                                                  []Part
	Failover, Confirmed                                    bool
	Hunk                                                   int
}

var Actions = map[string]string{
	"arena": "工程试跑",
	"lend":  "共享成员", "steer": "追加指令",
	"workflow":    "工作流",
	"learning":    "项目经验",
	"recheckLoop": "复测并复核", "reviewLoop": "自动返修", "stopLoop": "停止返修",
	"retryInspection": "重试失败批次", "inspectReview": "独立复核", "stopInspection": "停止复核",
	"protectEdits": "保护外部编辑", "stopTest": "停止验证",
	"position":  "跨设备接续",
	"takeDraft": "接收桌面草稿",
	"handoff":   "交给桌面继续",
	"allowOnce": "仅允许一次", "denyOnce": "拒绝",
	"resolve": "标记冲突已处理", "tests": "更新项目测试",
	"select": "切换成员", "room": "进入群聊", "group": "创建工作组",
	"send": "发送消息", "discuss": "群聊讨论", "aside": "旁问", "stop": "停止回复", "branch": "分支任务",
	"team": "编排协作", "revise": "继续修改", "redraft": "返回草稿", "keep": "保留变更", "revert": "回退变更", "previous": "回到上一轮", "partial": "局部审查", "retest": "重新验证",
	"member": "保存成员", "delete": "删除成员", "save": "保存进度", "restore": "恢复进度",
	"scan": "扫描扩展", "list": "读取工具", "call": "调用工具", "cancelTool": "停止工具",
}

// TimelineItem is safe display metadata from the host. No model reasoning,
// command output, credentials or approval arguments are included.
type TimelineItem struct {
	Name, Status, Detail string
	At, Duration         int64
}

type Finding struct {
	By                       string `json:",omitempty"`
	ReportedAgain            bool   `json:",omitempty"`
	IssueID, FirstRound      int    `json:",omitempty"`
	File                     string
	Line, Row, Page, PageRow int
	Severity, Reason, Fix    string
}

// Bits are indexed by the original batch number, starting at zero.
// A pending bit has neither an accepted response nor an error.
type ReaderProgress struct {
	Name         string
	Done, Failed uint8
}

type Inspection struct {
	Progress                                    []ReaderProgress `json:",omitempty"`
	RetryID                                     string           `json:",omitempty"`
	Historical                                  bool             `json:",omitempty"`
	Total, Covered, Batches, Completed, Readers int
	Missing                                     []string `json:",omitempty"`

	Name             string
	Running, Partial bool
	Error            string    `json:",omitempty"`
	Findings         []Finding `json:",omitempty"`
}

// InspectOnly distinguishes a read from a grant to rerun project tests.
func (l RepairLoop) InspectOnly() bool {
	return l.CheckOnly && l.Stage == "inspect"
}

func (l RepairLoop) AlertState() string {
	if l.Pending {
		return "review-pending"
	}
	if l.Remaining > 0 {
		return "review-findings"
	}
	return "reviewing"
}
func (r *Inspection) Risk() bool {
	if r == nil {
		return false
	}
	if r.Historical || r.Partial || r.Running || r.Error != "" {
		return true
	}
	for _, f := range r.Findings {
		if f.Severity == "high" {
			return true
		}
	}
	return false
}
