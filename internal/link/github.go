package link

import "context"

// GitHub is requested on demand. Neither the common snapshot nor pairing
// grants include a repository client, host paths or GitHub credentials.
// Dispatch carries the approved task, a manifest of its dependencies and
// an optional handoff. A worker never receives the coordinator credential.
type Dispatch struct {
	Mode                                      string
	Input                                     Artifact
	Context                                   string
	ID, Node, Member, Repo, Base, Scope, Goal string
}

type PeerResult struct {
	Output             Artifact
	Note               string
	Preview            string
	Signature          []byte `json:",omitempty"`
	ID, State, Problem string
	Patch              []byte
}

type Evidence struct {
	Criterion, Member, Scope, Host string
	Files                          []string
	Required, Accepted             bool
}

type GitHubRequest struct {
	Ticket                                    *WriteTicket `json:",omitempty"`
	Chunk                                     *Chunk       `json:",omitempty"`
	Dispatch                                  *Dispatch    `json:",omitempty"`
	Result                                    *PeerResult  `json:",omitempty"`
	Checked                                   []bool       `json:",omitempty"`
	Revision, Action                          string
	Number                                    int
	Title, Body, Base, Reader, Feedback, Test string
	Jobs                                      []Assignment
	Fallback, Draft                           bool
}
type Assignment struct {
	Index                int       `json:",omitempty"`
	Criteria, Node, Peer string    `json:",omitempty"`
	Dispatch             *Dispatch `json:",omitempty"`
	Member, Scope, Goal  string
	After                bool
	Backups              []string `json:",omitempty"`
}
type Ticket struct {
	Number        int
	Title, Author string
	Draft         bool
}
type Check struct{ Name, State, URL, Summary string }
type Change struct {
	Path           string
	Added, Removed int
}
type ToolRequest struct{ ID, Kind, Title, Input string }
type GitHubView struct {
	DiffPages                                                       int         `json:",omitempty"`
	Chunk                                                           *Chunk      `json:",omitempty"`
	RunID                                                           string      `json:",omitempty"`
	Result                                                          *PeerResult `json:",omitempty"`
	Evidence                                                        []Evidence  `json:",omitempty"`
	Reviewed, Passed                                                bool
	Revision, Repo, Login, Branch, Base, SHA                        string
	Busy, Cancelable, Issues, More, Fallback                        bool
	Page                                                            int
	Rows                                                            []Ticket
	Error, Notice, Preview, PreviewText, Gate                       string
	Item                                                            Ticket
	Body, State, Phase, Head, Target, Commit, Tree, Test, Directory string
	Issue, Pull                                                     int
	Writers, Readers                                                []Preset
	Jobs                                                            []Assignment
	Stages                                                          []string
	Patch, Summary, Feedback, Draft                                 string
	Files                                                           []Change
	Count, File                                                     int
	Checks                                                          []Check
	CI, CanApprove, CanAuto, CanMerge, Repair                       bool
	Tool                                                            *ToolRequest
}

func (c Client) GitHub(ctx context.Context, cmd GitHubRequest) (v GitHubView, err error) {
	path := "github"
	if cmd.Action == "transfer" || cmd.Action == "peer-start" || cmd.Action == "work-receive" || cmd.Action == "receive" {
		path = "result"
	}
	err = c.call(ctx, path, cmd, &v)
	return
}
