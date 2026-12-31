// Package arena evaluates bounded engineering runs on disposable project snapshots.
package arena

// All amounts are integer micro-USD. Keys identify frozen member + model + endpoint
// configurations. They never contain raw provider, task or repository data.
type Route struct {
	Key, Strategy string // sha256 lowercase hex, direct (1 call) or repair (2 calls)
	Calls, Limit  int    // max calls, worst-case micro-USD
}
type Record struct {
	ID, Family, State            string // rand.Text(), go/python/node, running/passed/failed/invalid/cancelled/interrupted
	Route                        Route
	At                           int64
	Calls, Repairs, Millis, Cost int
	Estimated                    bool
}
type Stats struct {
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
type Preview struct {
	Name, Test, Image, Family, Mode string
	Alternatives                    []Choice
	Files                           []string
	Choice                          Choice
}
type Run struct {
	Record                                    Record
	Stage, Name, Before, After, Diff, Problem string
}
type View struct {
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
	Kind, Token, Mode, Member, Strategy, Image string
	Files                                      []string
}
