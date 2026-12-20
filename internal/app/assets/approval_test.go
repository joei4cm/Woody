package assets

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const exampleEdit = "[{\"Path\":\"ledger.go\"}]\n" + `{"file_path":"ledger.go","old_string":"old","new_string":"new\nsecond","replace_all":true}`

func TestApprovalReplacement(t *testing.T) {
	e, ok := previewReplacement(exampleEdit)
	if !ok || e.path != "ledger.go" || !e.all || e.before != "old" || e.after != "new\nsecond" {
		t.Fatal(e, ok)
	}
	if _, ok := previewReplacement("null\n" + `{"path":"a","oldString":"drop","newString":""}`); !ok {
		t.Fatal("literal deletion")
	}
	for _, input := range []string{
		"", exampleEdit + "{}", strings.Replace(exampleEdit, "ledger", "wrong", 1),
		strings.Replace(exampleEdit, "old_string", "unexpected", 1),
		strings.Replace(exampleEdit, "new_string", "oldString", 1),
		strings.Replace(exampleEdit, "true", "1", 1),
		strings.Replace(exampleEdit, "true", `true,"command":"other"`, 1),
		strings.Replace(exampleEdit, "true", `true,"path":"other"`, 1),
		strings.Replace(exampleEdit, "true", `true,"old_string":"other"`, 1),
		strings.Replace(exampleEdit, "true", `true,"replaceAll":false`, 1),
		strings.Replace(exampleEdit, "second", `\u202e`, 1),
		strings.Replace(exampleEdit, "second", strings.Repeat(`\n`, 260), 1),
		strings.Replace(exampleEdit, "second", strings.Repeat("x", 33000), 1),
		strings.Replace(exampleEdit, `"old"`, "null", 1),
		strings.Replace(exampleEdit, `"old"`, "{}", 1),
		strings.Replace(exampleEdit, `"old"`, "[]", 1),
	} {
		if _, ok := previewReplacement(input); ok {
			t.Errorf("ambiguous preview %.110q", input)
		}
	}
}

func TestApprovalArguments(t *testing.T) {
	var fonts Typefaces
	id, kind := "one", "edit"
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { fonts.ToolInput(c, id, kind, exampleEdit, true) })
	}, 360, 800)
	tt.Frame()
	if !tt.HasText("ledger.go") || !tt.HasText("替换全部匹配项") || tt.HasText(exampleEdit) {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("JSON 参数"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(exampleEdit) {
		t.Fatal("missing original", tt.Texts())
	}
	id = "two"
	tt.Frame()
	if tt.HasText(exampleEdit) {
		t.Fatal("expanded state crossed requests")
	}
	kind = "execute"
	tt.Frame()
	if !tt.HasText(exampleEdit) || tt.HasText("替换全部匹配项") {
		t.Fatal("execution disguised as edit")
	}
}
