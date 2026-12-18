package link

import "context"

// GitHub is requested on demand. Neither the common snapshot nor pairing
// grants include a repository client, host paths or GitHub credentials.
type GitHubRequest struct {
	Revision, Action                          string
	Number                                    int
	Title, Body, Base, Reader, Feedback, Test string
	Jobs                                      []Assignment
	Fallback, Draft                           bool
}
type Assignment struct {
	Member, Scope, Goal string
	After               bool
	Backups             []string `json:",omitempty"`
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
	err = request(ctx, c.Endpoint, "github", c.token, cmd, &v)
	return
}
