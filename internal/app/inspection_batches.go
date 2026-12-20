package app

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"woody/internal/agent"
	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/link"
)

const maxInspectionBatches = 8
const maxReportFindings = 16

type inspectionPlan struct {
	inputs  []inspectInput
	total   int
	partial bool
	missing []string
}

// Split only between whole lines. Locations remain relative to the original
// patch, while ref numbers are local to a single response.
func inspectionBatches(r *core.Review, root string, prior []link.ReviewIssue) inspectionPlan {
	plan := inspectionPlan{}
	if len(r.Diff) > navigationBytes || len(r.Files) > 256 || strings.Count(r.Diff, "\n") > 50000 {
		return plan
	}
	patch := reviewPatch(r.Diff, "", root)
	if strings.Count(patch, "\n") != strings.Count(r.Diff, "\n") {
		return plan
	}
	sections := splitDiff(patch)
	prefix := fmt.Sprintf("verification=%s\n", r.TestStatus)
	var b strings.Builder
	var refs []link.Finding
	budget := inspectionBudget
	if len(prior) > 0 {
		budget -= 4000
	}
	flush := func() {
		if len(refs) > 0 {
			in := inspectInput{text: b.String(), refs: refs}
			var relevant []link.ReviewIssue
			for _, f := range prior {
				if f.Open && slices.ContainsFunc(refs, func(v link.Finding) bool { return v.File == f.File }) {
					relevant = append(relevant, f)
				}
			}
			in.addPrior(relevant)
			plan.partial = plan.partial || in.partial
			plan.inputs = append(plan.inputs, in)
		}
		b.Reset()
		refs = nil
	}
	for _, name := range r.Files {
		section := sections[name]
		stem, _, _ := strings.Cut(strings.ToLower(path.Base(name)), ".")
		if section != nil {
			plan.total += section.added + section.removed
		}
		if section == nil || !sourcePath(name) || stem == "credentials" || stem == "secrets" || len(name) > 300 || section.added+section.removed == 0 {
			plan.partial = true
			// Never echo a filtered or credential-bearing filename.
			plan.missing = append(plan.missing, "…")
			continue
		}
		head := fmt.Sprintf("\nfile %q\n", name)
		rows := assets.PatchLines(section.lines)
		// Prefer keeping each file and its context together.
		if len(refs) > 0 && (b.Len()+len(head)+len(strings.Join(section.lines, "\n"))+6*(section.added+section.removed) > budget || len(refs)+section.added+section.removed > 512) {
			flush()
		}
		header := true
		missed := false
		for j, row := range rows {
			if row.Kind != '+' && row.Kind != '-' && row.Kind != ' ' && row.Kind != '@' {
				continue
			}
			need := len(row.Text) + 12
			if header {
				need += len(head)
			}
			if b.Len()+need > budget || len(refs) >= 512 {
				flush()
				header = true
			}
			if len(plan.inputs) >= maxInspectionBatches {
				missed = true
				break
			}
			if header {
				if b.Len() == 0 {
					b.WriteString(prefix)
				}
				b.WriteString(head)
				header = false
			}
			if b.Len()+len(row.Text)+12 > budget {
				missed = true
				continue
			}
			if row.Kind == '+' || row.Kind == '-' {
				line := row.New
				if row.Kind == '-' {
					line = -row.Old
				}
				if line == 0 {
					missed = true
					continue
				}
				refs = append(refs, link.Finding{File: name, Line: line, Row: j + 1, PageRow: section.start + j})
				fmt.Fprintf(&b, "[%d] %s\n", len(refs), row.Text)
			} else {
				fmt.Fprintln(&b, row.Text)
			}
		}
		if missed {
			plan.partial = true
			plan.missing = append(plan.missing, name)
		}
	}
	flush()
	return plan
}

// At most two in-flight model calls. A batch counts towards coverage only
// after every selected reviewer has returned valid, locally bound evidence.
func (p inspectionPlan) review(ctx context.Context, root, language string, run *inspectionRun, progress func(int)) link.Inspection {
	readers := append([]speaker{run.reader}, run.second...)
	report := link.Inspection{Name: readerNames(run.reader, run.second), Batches: len(p.inputs), Readers: len(readers), Total: p.total, Missing: p.missing, Partial: p.partial}
	type result struct {
		rows    []link.Finding
		problem string
	}
	results := make([]result, len(p.inputs)*len(readers))
	var wg sync.WaitGroup
	finished := make(chan int, len(results))
	queue := make(chan int, len(results))
	for range min(2, len(results)) {
		wg.Go(func() {
			for i := range queue {
				if ctx.Err() != nil {
					finished <- i
					continue
				}
				s := readers[i%len(readers)]
				in := p.inputs[i/len(readers)]
				reply, err := readReply(ctx, s.cli, s.bin, s.cfg, agent.InspectionPrompt+"\nLanguage: "+language, in.text, nil)
				if err != nil {
					results[i].problem = "复核失败，请检查成员连接"
					finished <- i
					continue
				}
				rows, err := in.parse(reply.Text, root)
				if err != nil {
					results[i].problem = err.Error()
					finished <- i
					continue
				}
				for k := range rows {
					rows[k].By = limited(scrub(s.name), 80)
				}
				results[i].rows = rows
				finished <- i
			}
		})
	}
	for i := range results {
		queue <- i
	}
	close(queue)
	counts := make([]int, len(p.inputs))
	done := 0
	for range results {
		i := <-finished
		k := i / len(readers)
		if results[i].problem == "" && ctx.Err() == nil {
			counts[k]++
		}
		if counts[k] == len(readers) {
			done++
			if progress != nil {
				progress(done)
			}
		}
	}
	wg.Wait()
	patch := reviewPatch(run.diff, "", root)
	used := map[int]bool{}
	for i, in := range p.inputs {
		ok := true
		for j := range readers {
			result := results[i*len(readers)+j]
			if result.problem != "" || ctx.Err() != nil {
				ok = false
				report.Error = result.problem
				for _, ref := range in.refs {
					if !slices.Contains(report.Missing, ref.File) {
						report.Missing = append(report.Missing, ref.File)
					}
				}
				continue
			}
			for _, f := range result.rows {
				dup := slices.IndexFunc(report.Findings, func(g link.Finding) bool { return g.File == f.File && g.Row == f.Row && sameReason(g.Reason, f.Reason) })
				if dup >= 0 {
					old := &report.Findings[dup]
					if old.By != f.By {
						old.By += " · " + f.By
					}
					if f.Severity == "high" || old.Severity == "low" {
						old.Severity = f.Severity
						old.Fix = f.Fix
					}
					continue
				}

				if used[f.IssueID] {
					f.IssueID = 0
				}
				used[f.IssueID] = true
				f.Page, f.PageRow = link.PatchPoint(patch, f.PageRow)
				report.Findings = append(report.Findings, f)
			}
		}
		if ok {
			report.Covered += len(in.refs)
			report.Completed++
		}
	}
	if len(report.Findings) > maxReportFindings {
		// Retain the highest severity evidence, independent of completion order.
		rank := map[string]int{"high": 0, "medium": 1, "low": 2}
		slices.SortStableFunc(report.Findings, func(a, b link.Finding) int { return rank[a.Severity] - rank[b.Severity] })
		report.Findings = report.Findings[:maxReportFindings]
		report.Partial = true
	}
	report.Partial = report.Partial || report.Covered != report.Total || report.Completed != report.Batches
	return report
}
