package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"
)

var imageID = regexp.MustCompile("^sha256:[a-f0-9]{64}$")

func readReport(path string) (report, error) {
	var r report
	f, err := os.Open(path)
	if err != nil {
		return r, err
	}
	defer f.Close()
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit || json.Unmarshal(b, &r) != nil {
		return r, errors.New("invalid or oversized benchmark report")
	}
	return r, nil
}

func validLabel(label string) bool {
	return strings.TrimSpace(label) != "" && len(label) <= 256 && strings.IndexFunc(label, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

// Recompute success from task evidence. A summary count by itself is not
// sufficient, nor are two runs on different subsets of the same revision.
func (r report) validate() error {
	if r.SandboxImage != "" && !imageID.MatchString(r.SandboxImage) {
		return errors.New("invalid sandbox image ID")
	}
	if r.Revision != snapshotRev || len(r.Results) == 0 || !validLabel(r.Model) {
		return errors.New("unknown snapshot, missing model or empty results")
	}
	switch r.Mode {
	case "api", "codex":
		if !validLabel(r.Provider) {
			return errors.New("missing or invalid provider")
		}
	case "replay":
		if r.Model != "scripted" || r.Provider != "" {
			return errors.New("invalid replay metadata")
		}
	default:
		return errors.New("unknown benchmark mode")
	}
	passed, calls := 0, 0
	seen := map[string]bool{}
	tasks := cases()
	for _, s := range r.Results {
		i := slices.IndexFunc(tasks, func(t task) bool { return t.id == s.Task })
		if seen[s.Task] || i < 0 {
			return errors.New("unknown or duplicate task")
		}
		seen[s.Task] = true
		stages := len(tasks[i].jobs)
		// Older three-task reports did not include stage counts.
		if s.Stages != 0 && s.Stages != stages || s.Changed < 0 || s.Probes < 0 || s.Probes > 1 || s.HiddenPassed && tasks[i].probe != "" && (s.Probes != 1 || s.Stages != stages || s.Changed != stages) {
			return errors.New("inconsistent stage or probe evidence")
		}
		if s.Milliseconds < 0 || s.Calls < 0 || s.Tokens < 0 || s.EstimatedUSD != nil && *s.EstimatedUSD < 0 || s.Failure != "" && !validLabel(s.Failure) {
			return errors.New("invalid task metrics")
		}
		if r.Budget != nil && s.Calls > 64 {
			return errors.New("invalid request count")
		}
		calls += s.Calls
		if s.ok() {
			passed++
		}
	}
	if b := r.Budget; b != nil && (r.Mode != "api" || b.MaxCalls < 1 || b.MaxCalls > 64 || b.Calls < 0 || b.Calls != calls || b.Calls > b.MaxCalls || b.MaxMicroUSD <= 0 || b.MaxMicroUSD > 5000000 || b.ReservedMicroUSD < 0 || b.ReservedMicroUSD > b.MaxMicroUSD || b.Blocked && passed == len(r.Results)) {
		return errors.New("invalid API reservation")
	}
	if passed != r.Passed {
		return errors.New("pass count does not match evidence")
	}
	return nil
}

func metric(n int) string {
	if n <= 0 {
		return "—"
	}
	return strconv.Itoa(n)
}

func compare(out io.Writer, paths []string) error {
	if len(paths) < 2 || len(paths) > 20 {
		return errors.New("use -compare with 2 to 20 JSON report files")
	}
	var reports []report
	for i, path := range paths {
		r, e := readReport(path)
		if e == nil {
			e = r.validate()
		}
		if e != nil {
			return fmt.Errorf("report %d: %w", i+1, e)
		}
		slices.SortFunc(r.Results, func(a, b score) int { return strings.Compare(a.Task, b.Task) })
		if i > 0 {
			first := reports[0]
			if first.SandboxImage != r.SandboxImage {
				return errors.New("different verification environments")
			}
			if (first.Mode == "replay") != (r.Mode == "replay") {
				return errors.New("cannot compare replay with live models")
			}
			if !slices.EqualFunc(first.Results, r.Results, func(a, b score) bool { return a.Task == b.Task }) {
				return errors.New("different task sets")
			}
		}
		reports = append(reports, r)
	}
	kind := "live"
	if reports[0].Mode == "replay" {
		kind = "offline replay"
	}
	environment := "host"
	if digest := reports[0].SandboxImage; digest != "" {
		environment = "Docker " + digest[:19]
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "Woody %s · %s · %s · — unavailable\n", snapshotRev[:7], kind, environment)
	fmt.Fprintln(w, "Run\tRoute\tModel\tPassed\tTask\tFiles/Stages\tProbes\tResult\tms\tCalls\tTokens\tEst. USD")
	for j := range reports[0].Results {
		for i, r := range reports {
			s := r.Results[j]
			result := "pass"
			if !s.ok() {
				result = "fail"
				if s.Failure != "" {
					result += " (" + s.Failure + ")"
				}
			}
			cost := "—"
			if s.EstimatedUSD != nil {
				cost = strconv.FormatFloat(*s.EstimatedUSD, 'f', 6, 64)
			}
			route := r.Mode
			if r.Mode == "api" {
				route += "/" + r.Provider
			}
			fmt.Fprintf(w, "%d\t%s\t%s\t%d/%d\t%s\t%d/%s\t%d\t%s\t%d\t%s\t%s\t%s\n", i+1, route, r.Model, r.Passed, len(r.Results), s.Task, s.Changed, metric(s.Stages), s.Probes, result, s.Milliseconds, metric(s.Calls), metric(s.Tokens), cost)
		}
	}
	return w.Flush()
}
