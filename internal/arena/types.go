// Package arena evaluates bounded engineering runs on disposable project snapshots.
package arena

// All amounts are integer micro-USD. Keys identify frozen member + model + endpoint
// configurations. They never contain raw provider, task or repository data.
type Route struct {
	ViaCLI        bool   `json:",omitempty"` // prefer the simpler execution path when otherwise tied
	Key, Strategy string // sha256 lowercase hex, direct (1 call) or repair (2 calls)
	Calls, Limit  int    // max calls, worst-case micro-USD
}
type Record struct {
	TaskKind                     string `json:",omitempty"` // empty only on legacy API trials
	Harness                      string `json:",omitempty"` // empty for the direct API route
	ID, Family, State            string // rand.Text(), go/python/node, running/passed/failed/invalid/cancelled/interrupted
	Route                        Route
	At                           int64
	Calls, Repairs, Millis, Cost int
	Estimated                    bool
}
type Stats struct {
	Matching                            int // comparable runs matching the current engineering task kind
	Runs, Passed, Repairs, Millis, Cost int // totals for comparable runs
	Estimated                           bool
	Score                               int // 0-100
}
type Choice struct {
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
	Key, Name, Harness, Strategy string
	Strongest, Confidence        string
	Stats                        Stats
	Matching                     int
	Recent                       []bool
}

type Preview struct {
	Harness, HarnessImage           string
	Name, Test, Image, Family, Mode string
	Alternatives                    []Choice
	Files                           []string
	Choice                          Choice
}
type Run struct {
	HarnessImage                              string
	Record                                    Record
	Stage, Name, Before, After, Diff, Problem string
}
type View struct {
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
	Harness                                    string // empty for auto, api for direct, or a supported CLI
	Kind, Token, Mode, Member, Strategy, Image string
	Files                                      []string
}
