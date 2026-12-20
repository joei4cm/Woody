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

// Cache only validated rows, never raw model responses. The position in
// results is bound to the original batch and reader, including empty reviews.
type inspectionResult struct {
	rows    []link.Finding
	valid   bool
	problem string
}

type inspectionRetry struct {
	plan     inspectionPlan
	results  []inspectionResult
	language string
}

func (p inspectionPlan) progress(readers []speaker, results []inspectionResult) link.Inspection {
	r := link.Inspection{Name: readerNames(readers[0], readers[1:]), Batches: len(p.inputs), Readers: len(readers), Total: p.total, Partial: p.partial, Running: true}
	for _, s := range readers {
		r.Progress = append(r.Progress, link.ReaderProgress{Name: limited(scrub(s.name), 80)})
	}
	for i, in := range p.inputs {
		complete := true
		for j := range readers {
			slot := results[i*len(readers)+j]
			if slot.valid {
				r.Progress[j].Done |= 1 << i
			} else {
				complete = false
				if slot.problem != "" {
					r.Progress[j].Failed |= 1 << i
				}
			}
		}
		if complete {
			r.Completed++
			r.Covered += len(in.refs)
		}
	}
	return r
}

// A single collector owns the result slice. A deadline cannot invalidate
// responses already verified. Only the missing pairs are sent on retry.
func (p inspectionPlan) review(ctx context.Context, root, language string, run *inspectionRun, results []inspectionResult, progress func(link.Inspection)) link.Inspection {
	readers := append([]speaker{run.reader}, run.second...)
	type response struct {
		index  int
		result inspectionResult
	}
	finished := make(chan response, len(results))
	queue := make(chan int, len(results))
	for i, slot := range results {
		if !slot.valid {
			queue <- i
		}
	}
	close(queue)
	var wg sync.WaitGroup
	for range min(2, len(queue)) {
		wg.Go(func() {
			for i := range queue {
				s := readers[i%len(readers)]
				in := p.inputs[i/len(readers)]
				result := inspectionResult{problem: "复核失败，请检查成员连接"}
				if ctx.Err() == nil {
					reply, err := readReply(ctx, s.cli, s.bin, s.cfg, agent.InspectionPrompt+"\nLanguage: "+language, in.text, nil)
					if err == nil && ctx.Err() == nil {
						rows, err := in.parse(reply.Text, root)
						if err != nil {
							result.problem = err.Error()
						} else {
							for k := range rows {
								rows[k].By = limited(scrub(s.name), 80)
							}
							result = inspectionResult{rows: rows, valid: true}
						}
					}
				}
				finished <- response{i, result}
			}
		})
	}
	go func() { wg.Wait(); close(finished) }()
	for item := range finished {
		results[item.index] = item.result
		progress(p.progress(readers, results))
	}
	report := p.progress(readers, results)
	report.Running = false
	report.Missing = slices.Clone(p.missing)
	patch := reviewPatch(run.diff, "", root)
	used := map[int]bool{}
	for i, in := range p.inputs {
		for j := range readers {
			result := results[i*len(readers)+j]
			if !result.valid {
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
