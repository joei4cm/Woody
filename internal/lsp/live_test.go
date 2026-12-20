package lsp

import (
	"os"
	"strings"
	"testing"
)

// Opt-in smoke tests with pinned external tools, never installed by Woody.
func TestLive(t *testing.T) {
	if os.Getenv("WOODY_TEST_LSP") != "1" {
		t.Skip("requires local language servers")
	}
	for _, tc := range []struct{ name, src, other, def string }{
		{"main.ts", "import {twice} from './util';\nconst v = '🐎'; twice(1);", "util.ts", "export function twice(i:number){return i+i}"},
		{"main.js", "import {twice} from './util';\nconst v = '🐎'; twice(1);", "util.js", "export function twice(i){return i+i}"},
		{"main.py", "from util import twice\nv = '🐎'; twice(1)", "util.py", "def twice(i): return i+i"},
		{"main.rs", "mod util;\nfn main(){let _ = \"🐎\"; util::twice(1);}", "util.rs", "pub fn twice(i:i32)->i32{i+i}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, e := Query(t.Context(), map[string][]byte{tc.name: []byte(tc.src), tc.other: []byte(tc.def)}, tc.name, "twice", 2)
			t.Log(got, e)
			if e != nil || !strings.Contains(got, "def "+tc.other+":1:") || !strings.Contains(got, "ref "+tc.name+":2:") {
				t.Fail()
			}
		})
	}
}

func TestLiveDiagnostics(t *testing.T) {
	if os.Getenv("WOODY_TEST_LSP") != "1" {
		t.Skip("requires local language servers")
	}
	for _, tc := range []struct{ name, source string }{
		{"bad.ts", "const value: number = 'wrong';"},
		{"bad.py", "value: int = 'wrong'"},
		{"main.rs", "fn main() { let x = ; }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, e := Query(t.Context(), map[string][]byte{tc.name: []byte(tc.source)}, tc.name, "", 0)
			t.Log(got, e)
			if e != nil || !strings.Contains(got, "error "+tc.name+":1:") {
				t.Fail()
			}
		})
	}
}
