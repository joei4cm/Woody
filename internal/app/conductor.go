package app

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"woody/internal/conductor"
	"woody/internal/core"
	"woody/internal/deps"
	"woody/internal/link"
	"woody/internal/team"
)

// Bind evidence to the runtime selected at approval. Do not persist the
// actual endpoint, command, arguments, credential or any new prompt text.
func (m *Model) practiceKey(id string) string {
	a, cli := m.binding(id)
	digest := sha256.Sum256([]byte(strings.Join([]string{m.currentProjectID, id, cli, a.Transport, a.ProviderID, a.Route.Engine, a.ModelID, a.CLIModel}, "\x00")))
	return fmt.Sprintf("%x", digest[:16])
}

func (m *Model) practiceKeys(b *team.Batch) []map[string]string {
	keys := make([]map[string]string, len(b.Jobs))
	for i, j := range b.Jobs {
		if j.Role != deps.Write {
			continue
		}
		switch j.Worker.(type) {
		case *remoteJob, *poolJob:
			continue // a local proxy did not do the work
		}
		keys[i] = map[string]string{j.Member: m.practiceKey(j.Member)}
		for _, c := range j.Backups {
			keys[i][c.Member] = m.practiceKey(c.Member)
		}
	}
	return keys
}

func (m *Model) projectCrew() []conductor.Agent {
	g, ok := m.activeWorkgroup()
	if !ok {
		return nil
	}
	writers, readers := m.teamMembers(), m.readerIDs()
	sources := map[string]int{}
	index := map[string]int{}
	keys := map[string]string{}
	var crew []conductor.Agent
	for _, id := range g.MemberAgentIDs {
		a, _ := m.binding(id)
		member := conductor.Agent{ID: id, Name: limited(scrub(m.agentDisplayName(id)), 96), Reader: slices.Contains(readers, id), Writer: slices.Contains(writers, id)}
		if a.Disabled || (!member.Reader && !member.Writer) {
			continue
		}
		member.Matches = conductor.Match(strings.Join([]string{a.Role, a.Specialty, strings.Join(a.Skills, " "), member.Name}, " "))
		source := m.relaySource(id)
		if sources[source] == 0 {
			sources[source] = len(sources) + 1
		}
		member.Source = sources[source]
		index[id] = len(crew)
		keys[id] = m.practiceKey(id)
		crew = append(crew, member)
	}
	// Rebuild from the registry, so a rollback, project switch or deletion
	// also removes the evidence. Count a member/skill once per accepted task.
	for _, r := range m.taskRecords[:min(len(m.taskRecords), 128)] {
		if r.ProjectID != m.currentProjectID || r.WorkgroupID != g.ID || r.Status != string(core.StateKept) {
			continue
		}
		seen := map[[2]int]bool{}
		for _, part := range r.Parts {
			i, exists := index[part.Member]
			if !exists || part.Status != r.Status || part.PracticeKey != keys[part.Member] {
				continue
			}
			skill := conductor.Class(part.Goal, part.Scope)
			pair := [2]int{i, int(skill)}
			if !seen[pair] {
				crew[i].Kept[skill]++
				seen[pair] = true
			}
		}
	}
	return crew
}

// Both clients import suggestions as ordinary drafts. No plan, dispatch,
// permission, backup or model call is started by this conversion.
func (m *Model) importProposal(parts []link.Part) {
	f := flowDraft{editing: true}
	for _, p := range parts {
		kind := implementation
		if p.Kind == "复核" {
			kind = inspection
		}
		f.nodes = append(f.nodes, module{kind: kind, relayStep: relayStep{Job: team.Job{Member: p.Member, Scope: p.Scope, Goal: p.Goal, After: slices.Clone(p.After)}}})
	}
	f.arrange()
	m.flow = f
	m.teamError = ""
	m.proposal.Open = false
}
