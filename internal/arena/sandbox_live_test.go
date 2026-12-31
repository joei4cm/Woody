package arena

import (
	"context"
	"errors"
	"maps"
	"os"
	"sync"
	"testing"
	"time"

	"woody/internal/agent"
)

func TestSandboxLive(t *testing.T) {
	name := os.Getenv("WOODY_TEST_IMAGE")
	if name == "" {
		t.Skip("requires a trusted, locally installed Docker Go image")
	}
	id, err := InspectImage(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WOODY_TEST_SECRET", "must-not-be-forwarded")
	files := map[string][]byte{
		"module/go.mod": []byte("module local\ngo 1.22\n"),
		"module/math_test.go": []byte(`package math
import ("testing";"os")
func TestSafety(t *testing.T){
 if os.Getuid()==0 || os.Getenv("WOODY_TEST_SECRET")!=""{t.Fatal()}
 if _,err:=os.Stat("/var/run/docker.sock");!os.IsNotExist(err){t.Fatal()}
 if _,err:=os.Stat("/tmp/isolated");!os.IsNotExist(err){t.Fatal()}
 if err:=os.WriteFile("/tmp/isolated",[]byte("local"),0600);err!=nil{t.Fatal(err)}
 if err:=os.WriteFile("/usr/local/unexpected",[]byte("write"),0600);err==nil{t.Fatal()}
 if Value()!=2{t.Fail()}
}
`),
	}
	v := agent.Verification{Directory: "module", Command: "go test ./..."}
	var wg sync.WaitGroup
	for _, tc := range []struct {
		code string
		pass bool
		want string
	}{{"2", true, "1/1"}, {"3", false, "0/1"}} {
		wg.Go(func() {
			snapshot := maps.Clone(files)
			snapshot["module/math.go"] = []byte("package math\nfunc Value() int{return " + tc.code + "}\n")
			pass, summary, e := Verify(t.Context(), id, snapshot, v)
			if e != nil || pass != tc.pass || summary != tc.want {
				t.Errorf("expected %s got %t %q %v", tc.want, pass, summary, e)
			}
		})
	}
	wg.Wait()
	files["module/math.go"] = []byte("package math\nimport \"time\"\nfunc Value() int {time.Sleep(time.Minute);return 2}\n")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, _, e := Verify(ctx, id, files, v); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
}

func TestSandboxLivePython(t *testing.T) {
	verifyLivePair(t, "WOODY_TEST_PYTHON_IMAGE", "python3 -m unittest discover",
		"test_value.py", `import os, unittest
from value import result

class Check(unittest.TestCase):
    def test_value(self):
        self.assertNotEqual(os.getuid(), 0)
        self.assertNotIn("WOODY_TEST_SECRET", os.environ)
        self.assertEqual(result, 2)
`, "value.py", "result = ")
}

func TestSandboxLiveNode(t *testing.T) {
	verifyLivePair(t, "WOODY_TEST_NODE_IMAGE", "node --test",
		"value.test.mjs", `import test from 'node:test'
import assert from 'node:assert/strict'
import { result } from './value.mjs'

test('value', () => {
  assert.notEqual(process.getuid(), 0)
  assert.equal(process.env.WOODY_TEST_SECRET, undefined)
  assert.equal(result, 2)
})
`, "value.mjs", "export const result = ")
}

func verifyLivePair(t *testing.T, key, command, testFile, suite, sourceFile, prefix string) {
	t.Helper()
	name := os.Getenv(key)
	if name == "" {
		t.Skip("requires local test image in " + key)
	}
	id, err := InspectImage(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WOODY_TEST_SECRET", "must-not-be-forwarded")
	for _, v := range []string{"2", "3"} {
		files := map[string][]byte{testFile: []byte(suite), sourceFile: []byte(prefix + v + "\n")}
		passed, summary, e := Verify(t.Context(), id, files, agent.Verification{Command: command})
		want := "0/1"
		if v == "2" {
			want = "1/1"
		}
		if e != nil || passed != (v == "2") || summary != want {
			t.Fatalf("expected %s got %t %q %v", want, passed, summary, e)
		}
	}
}
