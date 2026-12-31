package arena

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"woody/internal/agent"
)

var (
	testTarget   = regexp.MustCompile(`^[a-zA-Z0-9._/+-]+$`)
	testSelector = regexp.MustCompile(`^[A-Za-z0-9_./^$()+*|?\[\]-]+$`)
	errEvidence  = errors.New("missing sandbox test evidence")
)

// SupportsVerification is deliberately narrower than the normal host
// verifier. Neither models nor clients may choose another executable or
// cause flags such as -exec, -o or -toolexec to reach the test runner.
func SupportsVerification(v agent.Verification) bool {
	_, kind, _ := verificationArgs(v)
	return kind != ""
}

func verificationArgs(v agent.Verification) (argv []string, kind, dir string) {
	dir = strings.ReplaceAll(v.Directory, `\`, "/")
	if strings.Contains("/"+dir+"/", "/../") {
		return nil, "", ""
	}
	dir = path.Clean(dir)
	if !safePath(dir) || strings.ContainsAny(v.Command, "\r\n\x00") || len(v.Command) > 1000 {
		return nil, "", ""
	}
	args := strings.Fields(v.Label())
	if len(args) == 0 {
		return nil, "", ""
	}
	switch args[0] {
	case "go":
		if len(args) < 2 || args[1] != "test" {
			return nil, "", ""
		}
		kind = "go"
		argv = []string{"go", "test", "-json", "-count=1", "-p=2"}
		args = args[2:]
	case "python", "python3":
		if len(args) < 3 || args[1] != "-m" || (args[2] != "pytest" && args[2] != "unittest") {
			return nil, "", ""
		}
		kind = args[2]
		argv = []string{args[0], "-m", kind}
		args = args[3:]
	case "pytest":
		kind = "pytest"
		argv = []string{"pytest"}
		args = args[1:]
	case "node":
		if len(args) < 2 || args[1] != "--test" {
			return nil, "", ""
		}
		kind = "node"
		argv = []string{"node", "--test", "--test-reporter=tap"}
		args = args[2:]
	default:
		return nil, "", ""
	}
	for i := 0; i < len(args); i++ {
		s := args[i]
		if kind == "go" {
			switch {
			case s == "-short" || s == "-v" || s == "-count=1" || s == "-failfast":
				argv = append(argv, s)
				continue
			case s == "-run" || strings.HasPrefix(s, "-run="):
				selector := strings.TrimPrefix(s, "-run=")
				if s == "-run" {
					i++
					if i >= len(args) {
						return nil, "", ""
					}
					selector = args[i]
				}
				if strings.HasPrefix(selector, "-") || !testSelector.MatchString(selector) {
					return nil, "", ""
				}
				if _, err := regexp.Compile(selector); err != nil {
					return nil, "", ""
				}
				argv = append(argv, "-run="+selector)
				continue
			}
			if s != "." && !strings.HasPrefix(s, "./") {
				return nil, "", ""
			}
		}
		if (kind == "pytest" || kind == "unittest") && (s == "-v" || s == "-q") {
			argv = append(argv, s)
			continue
		}
		if !testTarget.MatchString(s) || strings.HasPrefix(s, "-") || !safePath(strings.TrimSuffix(strings.TrimPrefix(s, "./"), "/")) {
			return nil, "", ""
		}
		argv = append(argv, s)
	}
	return argv, kind, dir
}

var (
	pytestLine   = regexp.MustCompile(`(?m)^=*[ ]*((?:[0-9]+ [a-zA-Z]+(?:, )?)+) in [0-9.]+s[ =]*$`)
	pytestPart   = regexp.MustCompile(`([0-9]+) (passed|failed|errors?)\b`)
	unittestLine = regexp.MustCompile(`(?m)^Ran ([0-9]+) tests? in [0-9.]+s\s+(OK|FAILED)(?: \(([^)]*)\))?$`)
	unittestPart = regexp.MustCompile(`(errors|failures|skipped|expected failures|unexpected successes)=([0-9]+)`)
	nodePass     = regexp.MustCompile(`(?m)^# pass ([0-9]+)$`)
	nodeFail     = regexp.MustCompile(`(?m)^# fail ([0-9]+)$`)
)

func number(b []byte) int {
	n, e := strconv.Atoi(string(b))
	if e != nil || n > 1_000_000 {
		return -1
	}
	return n
}

// Only bounded, parsed counts may leave this package. A zero exit code
// without positive test evidence (including all-skipped suites) never wins.
func summarize(kind string, out []byte, code int) (bool, string, error) {
	if code != 0 && code != 1 {
		return false, "", errDocker
	}
	passed, failed := 0, 0
	switch kind {
	case "go":
		var suite, buildFailure bool
		for row := range bytes.Lines(out) {
			var event struct{ Action, Test, Package string }
			if json.Unmarshal(row, &event) != nil {
				return false, "", errEvidence
			}
			if event.Action == "build-fail" {
				buildFailure = true
			}
			if event.Package == "" {
				continue
			}
			if event.Test == "" {
				if event.Action == "pass" {
					suite = true
				}
				continue
			}
			switch event.Action {
			case "pass":
				passed++
			case "fail":
				failed++
			}
		}
		if code == 1 && buildFailure && failed == 0 {
			return false, "0/0", nil
		}
		if code == 0 && !suite {
			return false, "", errEvidence
		}
	case "pytest":
		lines := pytestLine.FindAllSubmatch(out, -1)
		if len(lines) != 1 {
			return false, "", errEvidence
		}
		for _, part := range pytestPart.FindAllSubmatch(lines[0][1], -1) {
			n := number(part[1])
			if n < 0 {
				return false, "", errEvidence
			}
			if string(part[2]) == "passed" {
				passed += n
			} else {
				failed += n
			}
		}
	case "unittest":
		lines := unittestLine.FindAllSubmatch(out, -1)
		if len(lines) != 1 {
			return false, "", errEvidence
		}
		passed = number(lines[0][1])
		for _, part := range unittestPart.FindAllSubmatch(lines[0][3], -1) {
			n := number(part[2])
			if n < 0 {
				return false, "", errEvidence
			}
			passed -= n
			if string(part[1]) != "skipped" && string(part[1]) != "expected failures" {
				failed += n
			}
		}
	case "node":
		p, f := nodePass.FindAllSubmatch(out, -1), nodeFail.FindAllSubmatch(out, -1)
		if len(p) != 1 || len(f) != 1 {
			return false, "", errEvidence
		}
		passed, failed = number(p[0][1]), number(f[0][1])
	}
	if min(passed, failed) < 0 || passed+failed == 0 || passed+failed > 1_000_000 || (code == 0) != (failed == 0) {
		return false, "", errEvidence
	}
	return code == 0, fmt.Sprintf("%d/%d", passed, passed+failed), nil
}
