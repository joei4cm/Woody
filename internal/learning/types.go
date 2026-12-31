// Package learning holds the project-scoped, advisory part of Woody's runtime.
// Policies, tools, credentials and arbitrary text never belong to a skill.
package learning

type Skill struct{ ID, Title, Detail string }
type Record struct {
	ID, Kind, State, Skill         string // host-issued run id, kind, outcome and applied method
	At                             int64  // Unix seconds
	Files, Findings, Calls, Millis int
	Baseline                       string `json:",omitempty"` // trial only
	BaseFindings                   int    `json:",omitempty"`
	Eligible                       bool   `json:",omitempty"`
}
type Version struct {
	Number          int
	Skill, Evidence string // empty Skill disables it. Evidence identifies a completed trial
	At              int64
}
type Ledger struct {
	Quota    []Charge `json:"-"`
	Revision uint64
	Records  []Record  // newest first
	Versions []Version // newest first
}
type Reader struct{ ID, Name string }
type Budget struct {
	Calls, InputBytes, OutputTokens, Seconds int // totals across all calls
}
type Finding struct {
	File, Severity, Reason, Fix string
	Line                        int
}
type Arm struct {
	Skill         string // empty = standard review
	Findings      []Finding
	Calls, Millis int
}
type Trial struct {
	ID, Reader, State, Mode string // Reader is display name, state running/done/failed/cancelled
	A, B                    Arm
	Budget                  Budget
	Files, Calls, Millis    int
}
type View struct {
	Used      int
	Busy      bool
	Token     string // changes with project, review identity, ledger revision, member config or trial
	Ledger    Ledger
	Readers   []Reader // independent API members, only for a current testable review
	Skills    []Skill
	Suggested string // skill id
	Trial     *Trial
	Problem   string
}
type Action struct {
	Token, Kind, Reader, Skill, Mode string // run, cancel, adopt, rollback, disable, clear
	Version                          int
}
