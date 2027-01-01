package main

// Source comes from the selected Woody commit. The two test suites are
// independent: only the visible suite ever enters an agent checkout.
type task struct {
	id, goal, dir, visible, hidden string
	sources                        []string
	jobs                           []change
	mutation                       *change
	probe                          string // second, independent hidden suite exercising the inter-file contract
}
type change struct{ file, old, new string }

func cases() []task {
	return []task{
		{
			id: "window", dir: "internal/modelopts", sources: []string{"controls.go"},
			goal:     "Fix Controls.Allows. Local models must accept both endpoints of the range [MinLocal, LocalMax]. Preserve auto mode and the two discrete cloud tiers. Only edit controls.go.",
			mutation: &change{"controls.go", "n >= MinLocal && n <= p.LocalMax", "n > MinLocal && n < p.LocalMax"},
			jobs:     []change{{"controls.go", "n > MinLocal && n < p.LocalMax", "n >= MinLocal && n <= p.LocalMax"}},
			visible: `package modelopts
import "testing"
func TestPublic(t *testing.T){p:=Controls{LocalMax:8192};if !p.Allows(MinLocal)||!p.Allows(8192){t.Fatal("both local bounds are inclusive")}}`,
			hidden: `package modelopts
import "testing"
func TestAcceptance(t *testing.T){
 for _,n:=range []int{2048,4096,16384}{
 p:=Controls{LocalMax:n}; if !p.Allows(1024)||!p.Allows(n)||!p.Allows(n-1)||p.Allows(1023)||p.Allows(n+1)||!p.Allows(0){t.Fatal("local bounds")}}
 cloud:=Controls{Standard:400000,Extended:1000000};if !cloud.Allows(400000)||!cloud.Allows(1000000)||cloud.Allows(500000)||!cloud.Allows(0){t.Fatal("cloud tiers")}
}`,
		},
		{
			id: "uv", dir: "internal/agent", sources: []string{"project.go"},
			goal: "Extend ProjectChecks in project.go so a Python project with a regular uv.lock suggests uv run pytest instead of python -m pytest. Preserve other ecosystems, ordering, and Python fallback. A lock alone is insufficient.",
			jobs: []change{{"project.go", `options = append(options, "python -m pytest")`, `if has("uv.lock") {
            options = append(options, "uv run pytest")
        } else {
            options = append(options, "python -m pytest")
        }`}},
			visible: `package agent
import("os";"path/filepath";"testing";"slices")
func TestPublic(t *testing.T){d:=t.TempDir();for _,n:=range []string{"uv.lock","pyproject.toml"}{if e:=os.WriteFile(filepath.Join(d,n),nil,0600);e!=nil{t.Fatal(e)}};if !slices.Equal(ProjectChecks(d),[]string{"uv run pytest"}){t.Fatal("missing uv")}}`,
			hidden: `package agent
import("os";"path/filepath";"testing";"slices")
func TestAcceptance(t *testing.T){
 for _,n:=range []string{"requirements.txt","pytest.ini","pyproject.toml"}{
 d:=t.TempDir(); put:=func(name string){if e:=os.WriteFile(filepath.Join(d,name),nil,0600);e!=nil{t.Fatal(e)}}
 put("uv.lock");if len(ProjectChecks(d))!=0{t.Fatal("lock alone")}
 put("package.json");put(n);if !slices.Equal(ProjectChecks(d),[]string{"npm test","uv run pytest"}){t.Fatal("mixed project")}
 if e:=os.Remove(filepath.Join(d,"uv.lock"));e!=nil{t.Fatal(e)}
 if e:=os.Mkdir(filepath.Join(d,"uv.lock"),0700);e!=nil{t.Fatal(e)}
 if !slices.Equal(ProjectChecks(d),[]string{"npm test","python -m pytest"}){t.Fatal("python fallback")}
 }
}`,
		},
		{
			id: "handoff", dir: "internal/agent", sources: []string{"project.go", "verification.go", "../redact/redact.go"},
			goal: "Use a shared default for uncached Go tests. First define const DefaultCheck = \"go test -count=1 ./...\" in project.go and use it as the first Go suggestion. Then use DefaultCheck for an empty Verification.Label in verification.go. Preserve explicit commands and Skip.",
			jobs: []change{
				{"project.go", `options = append(options, "go test ./...",`, `options = append(options, DefaultCheck,`},
				{"verification.go", `return "go test ./..."`, `return DefaultCheck`},
			},
			visible: `package agent
import "testing"
func TestPublic(t *testing.T){if (Verification{}).Label()!="go test -count=1 ./..."{t.Fatal("default command")}}`,
			hidden: `package agent
import("testing";"os";"path/filepath")
func TestAcceptance(t *testing.T){
 d:=t.TempDir();if e:=os.WriteFile(filepath.Join(d,"go.mod"),nil,0600);e!=nil{t.Fatal(e)}
 v:=Verification{};opts:=ProjectChecks(d)
 if len(opts)<2||opts[0]!="go test -count=1 ./..."||opts[0]!=v.Label(){t.Fatal("inconsistent defaults")}
 v.Command="  go test . ";if v.Label()!="go test ."{t.Fatal("saved override")};v.Skip=true;if v.Label()!=""{t.Fatal("skip")}
}`,
		},
		relayCase(), catalogCase(),
	}
}
