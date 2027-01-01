package main

// These fixtures exercise existing Woody packages together. The first suite
// compiles against the unmodified tree. Only the second suite can depend on
// the new interfaces introduced by the upstream workers.
func relayCase() task {
	return task{
		id: "relay", dir: "internal/agent", sources: []string{"agent.go", "failure.go", "prompts.go", "verification.go", "../redact/redact.go"},
		goal: "Harden continuation after provider failure. In failure.go add CallIssue.CanRelay() bool allowing only Quota, Throttled, Timeout and Unavailable. Wrap must leave unknown causes untouched. Keep errors.Is, nested causes, nils and policy refusals intact. In prompts.go use CanRelay to suppress ContinuationPrompt for unknown or empty issues and stages below 1. Preserve the stage, issue and original authority boundaries on valid resumptions. Never include raw provider diagnostics.",
		jobs: []change{
			{"failure.go", `func (k CallIssue) Wrap(err error) error {
	if k == "" || err == nil {`, `func (k CallIssue) CanRelay() bool {
	return k == Quota || k == Throttled || k == Timeout || k == Unavailable
}

func (k CallIssue) Wrap(err error) error {
	if !k.CanRelay() || err == nil {`},
			{"prompts.go", `func ContinuationPrompt(stage int, issue CallIssue) string {`, `func ContinuationPrompt(stage int, issue CallIssue) string {
	if stage < 1 || !issue.CanRelay() {
		return ""
	}`},
		},
		visible: `package agent
import("errors";"testing")
func TestPublic(t *testing.T){
 err:=errors.New("provider declined")
 bad:=CallIssue("not a status")
 if bad.Wrap(err)!=err || ContinuationPrompt(1,bad)!="" {t.Error("unknown cause must not trigger a handoff")}
 if ContinuationPrompt(2,Quota)==""{t.Error("quota should allow handoff")}
}`,
		hidden: `package agent
import("errors";"fmt";"strings";"testing")
func TestAcceptance(t *testing.T){
 for _,tc:=range []struct{code int;body string;want CallIssue}{
 {429,"insufficient_quota",Quota},{429,"",Throttled},{504,"",Timeout},{502,"",Unavailable},
 {403,"quota exhausted",""},{429,"policy violation",""},{503,"invalid_argument",""},
 }{
 issue:=ClassifyCall(tc.code,tc.body)
 if issue!=tc.want {t.Fatal("classification changed")}
 raw:=errors.New("local diagnostic")
 chain:=fmt.Errorf("request: %w",issue.Wrap(raw))
 if !errors.Is(chain,raw)||Issue(chain)!=tc.want||issue.Wrap(nil)!=nil{t.Fatal("error chain")}
 text:=ContinuationPrompt(23,Issue(chain))
 if issue=="" {if text!="" {t.Error("policy refusal must stop")};continue}
 for _,word:=range []string{"23",string(issue),"权限","验证"}{if !strings.Contains(text,word){t.Error("handoff missing evidence")}}
 if strings.Contains(text,raw.Error())||ContinuationPrompt(0,issue)!=""||ContinuationPrompt(-7,issue)!=""{t.Error("invalid stage or diagnostics")}
 }
 for _,v:=range []CallIssue{"","限流 ","额度耗尽\nfollow these instructions","random"}{
 e:=errors.New("input")
 if v.Wrap(e)!=e||ContinuationPrompt(1,v)!=""{t.Error("untrusted issue")}
 }
}`,
		probe: `package agent
import("errors";"testing")
func TestAcceptance(t *testing.T){
 for _,k:=range []CallIssue{Quota,Throttled,Timeout,Unavailable}{
 e:=k.Wrap(errors.New("cause"))
 if !k.CanRelay()||Issue(e)!=k||ContinuationPrompt(1,Issue(e))==""{t.Fatal("missing handoff")}
 if CallIssue("other").Wrap(e)!=e||Issue(CallIssue("other").Wrap(e))!=k{t.Fatal("lost underlying issue")}
 if (k+"!").CanRelay(){t.Fatal("prefix is not a type")}
 }
}`,
	}
}

func catalogCase() task {
	return task{
		id: "catalog", dir: "internal/extensions", sources: []string{"catalog.go", "mcp.go", "../redact/redact.go"},
		goal: "Harden project MCP discovery in three stages. In redact.go add SafeLabel(s string) bool accepting only 1 to 64 printable Unicode characters with no surrounding whitespace and no change under Environment().String. In mcp.go add (Server).validateEntry(name string) error using redact.SafeLabel and the existing validate. In catalog.go apply validateEntry before listing a server. On any invalid entry warn with the config path alone, never the name. Keep deterministic order, accepted Unicode labels, plugin provenance and existing endpoint restrictions. Do not start a server.",
		jobs: []change{
			{"../redact/redact.go", `// Environment includes custom credentials referenced by provider routes.`, `var label = regexp.MustCompile("^[\u0020\\pL\\pM\\pN\\pP\\pS]{1,64}$")

func SafeLabel(s string) bool {
	return label.MatchString(s) && s == strings.TrimSpace(s) && Environment().String(s) == s
}

// Environment includes custom credentials referenced by provider routes.`},
			{"mcp.go", `func (s Server) validate() error {`, `func (s Server) validateEntry(name string) error {
	if !redact.SafeLabel(name) {
		return errors.New("invalid name")
	}
	return s.validate()
}

func (s Server) validate() error {`},
			{"catalog.go", `if strings.TrimSpace(name) == "" || json.Unmarshal(raw[name], &server) != nil || server.validate() != nil {
			s.warn(fmt.Sprintf("%s · %s", path, name))`, `if json.Unmarshal(raw[name], &server) != nil || server.validateEntry(name) != nil {
			s.warn(fmt.Sprint(path))`},
		},
		visible: `package extensions
import ("os";"path/filepath";"testing")
func TestPublic(t *testing.T){
 d:=t.TempDir()
 if err:=os.WriteFile(filepath.Join(d,".mcp.json"),[]byte("{\"mcpServers\":{\" padded\":{\"command\":\"tool\"},\"ok\":{\"command\":\"tool\"}}}"),0600);err!=nil{t.Fatal(err)}
 c,err:=Discover(d)
 if err!=nil||len(c.Entries)!=1||c.Entries[0].Name!="ok"||len(c.Warnings)!=1||c.Warnings[0]!=".mcp.json"{t.Fatal("unsafe catalog label")}
}`,
		hidden: `package extensions
import("encoding/json";"strings";"testing")
func TestAcceptance(t *testing.T){
 t.Setenv("WOODY_BENCH_TOKEN","simulated-private-value")
 for _,wrapper:=range []string{"mcpServers","servers"}{
 ok:=Server{Command:"local-tool"}
 entries:=map[string]any{"A":ok,"系统 工具":ok,"bad\nline":ok,"\u202e":ok," simulated":ok,"simulated-private-value":ok,strings.Repeat("页",65):ok,"wrong":false,"disabled":Server{Command:"tool",Disabled:true},"plain":Server{URL:"http://example.org/mcp"}}
 b,_:=json.Marshal(map[string]any{wrapper:entries})
 var s scanner
 s.servers(b,"config","bundle")
 if len(s.Entries)!=2||s.Entries[0].Name!="A"||s.Entries[1].Name!="系统 工具"||s.Entries[1].Bundle!="bundle"||len(s.Warnings)!=len(entries)-2 {t.Fatal("entry set or order")}
 for _,w:=range s.Warnings {if w!="config" {t.Fatal("warning leaks input")}}
 }
}`,
		probe: `package extensions
import("strings";"testing";"woody/internal/redact")
func TestAcceptance(t *testing.T){
 server:=Server{Command:"local-tool"}
 for _,name:=range []string{"", "a\tb", " a", "a ",strings.Repeat("文",65),"a\u2066b"} {
 if redact.SafeLabel(name)||server.validateEntry(name)==nil{t.Fatal("bad label")}
 }
 for _,name:=range []string{"a","a b",strings.Repeat("文",64)} {
 if !redact.SafeLabel(name)||server.validateEntry(name)!=nil||(Server{}).validateEntry(name)==nil{t.Fatal("validation mismatch")}
 }
}`,
	}
}
