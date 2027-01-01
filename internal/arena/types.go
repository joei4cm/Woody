// Package arena evaluates bounded engineering runs on disposable project snapshots.
package arena

// Autonomous runs reserve all executor turns and one separate reviewer
// request together, even when the agent finishes early.
const (
	AgentTurns    = 5
	RevisionTurns = 2
	MinQuality    = 70
)

// All amounts are integer micro-USD. Keys identify frozen member + model + endpoint
// configurations. They never contain raw provider, task or repository data.
type Route struct {
	RevisionOf    string `json:",omitempty"`
	ViaCLI        bool   `json:",omitempty"` // prefer the simpler execution path when otherwise tied
	Key, Strategy string // sha256 lowercase hex, then direct, repair or autonomous
	Reviewer      string `json:",omitempty"` // independent reviewer route key, autonomous only
	Calls, Limit  int    // max calls, worst-case micro-USD
}
type Record struct {
	// RelayFrom binds an explicit change of executor to its original route.
	RelayFrom                    string `json:",omitempty"`
	Tools                        int    `json:",omitempty"`
	Reviewed                     bool   `json:",omitempty"`
	Quality                      int    `json:",omitempty"`
	Approved                     bool   `json:",omitempty"`
	TaskKind                     string `json:",omitempty"` // empty only on legacy API trials
	Harness                      string `json:",omitempty"` // empty for the direct API route
	ID, Family, State            string // rand.Text(), go/python/node, running/passed/failed/invalid/cancelled/interrupted
	Route                        Route
	At                           int64
	Calls, Repairs, Millis, Cost int
	Estimated                    bool
}
type Stats struct {
	Tools, Reviewed, Quality, Approved  int // totals; quality is summed over completed reviews only
	Matching                            int // comparable runs matching the current engineering task kind
	Runs, Passed, Repairs, Millis, Cost int // totals for comparable runs
	Estimated                           bool
	Score                               int // 0-100
}
type Choice struct {
	Why   Explanation
	Route Route
	Stats Stats
}
type Ledger struct {
	Revision uint64
	Records  []Record
}
type Candidate struct {
	ID, Name string // stable hashed route key, endpoint host + agent + model
}

// Profile is a host-computed projection. Names come from current members,
// never from the private journal. Recent is oldest first, up to eight trials.
type Profile struct {
	Revisions, Recovered         int
	Reviewer                     string // reviewer route key
	Key, Name, Harness, Strategy string
	Strongest, Confidence        string
	Stats                        Stats
	Matching                     int
	Recent                       []bool
}

type Preview struct {
	Reviewer                        string // display name
	Harness, HarnessImage           string
	Name, Test, Image, Family, Mode string
	Alternatives                    []Choice
	Files                           []string
	Choice                          Choice
}

// Event is temporary progress for this run. Never persist model output,
// reviewer findings or source paths in the project capability ledger.
type Event struct {
	Kind, Detail string
	Millis       int
}

// PriorReview is ephemeral. The ledger keeps only the two linked records.
type PriorReview struct {
	Name, Harness                         string
	Quality, Calls, Repairs, Cost, Millis int
	Estimated                             bool
	Findings                              []string
}
type Run struct {
	Prior                                     *PriorReview `json:",omitempty"`
	Amendment                                 string       `json:",omitempty"`
	Reviewer                                  string       // display name
	Findings                                  []string
	Events                                    []Event
	HarnessImage                              string
	Record                                    Record
	Stage, Name, Before, After, Diff, Problem string
}

// Relay is an offer, never a debit. Its route key binds the exact executor,
// provider, model and optional isolated CLI digest.
type Relay struct {
	Choice                      Choice
	Name, Harness, HarnessImage string
	Recommended                 bool
	Attempts, Recovered         int
}
type View struct {
	Relays                     []Relay `json:",omitempty"`
	RevisionLimit              int     `json:",omitempty"`
	Autonomous                 bool    // host supports the autonomous protocol
	Rival                      *Run
	RivalImage                 string
	RivalFiles                 []string
	TaskKind                   string
	Profiles                   []Profile
	Harnesses                  []string
	MemberHarness              map[string]string
	Scope                      string
	Token, Goal, Test, Problem string
	Ready, Busy                bool
	UsedCalls, UsedCost        int
	Members                    []Candidate
	Files                      []string
	Preview                    *Preview
	Run                        *Run
}
type Action struct {
	AllowAutonomous                            bool   `json:",omitempty"` // explicit opt-in for automatic selection by capable clients
	Reviewer                                   string `json:",omitempty"` // optional reviewer route key
	Harness                                    string // empty for auto, api for direct, or a supported CLI
	Kind, Token, Mode, Member, Strategy, Image string
	Files                                      []string
}
