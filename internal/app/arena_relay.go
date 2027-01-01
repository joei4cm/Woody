package app

import (
	"strings"
	"time"

	"woody/internal/arena"
)

// The frozen binding already includes all eligible models, tariffs, credentials
// and image digests. Avoid rebuilding prompts on every desktop frame.
type relayOffers struct {
	revision uint64
	minute   int64
	rows     []arena.Relay
}

func arenaDriverLabel(d arena.Driver) string {
	if d.ID == "" {
		return ""
	}
	digest := strings.TrimPrefix(d.Digest, "sha256:")
	return d.Tag() + " · " + digest[:min(len(digest), 12)]
}

func (p *arenaPlan) revisionRoute(old *arena.Run, m arenaMember) arena.Route {
	return arena.Route{RevisionOf: old.Record.ID, Key: m.candidate.ID, Strategy: "autonomous", Reviewer: p.reviewer.candidate.ID, ViaCLI: m.driver.ID != "", Calls: arena.RevisionTurns + 1, Limit: arena.RevisionTurns*m.grant() + p.reviewer.grant()}
}

// A CLI mirror of the original member is not another agent. The reviewer
// stays independent of both executors. No speculative model or CLI calls.
func (p *arenaPlan) allowsRelay(old *arena.Run, m arenaMember) bool {
	if m.cfg.ID == p.selected.cfg.ID || m.candidate.ID == p.selected.candidate.ID || !p.reviewer.independent(m) || m.grant() == 0 || p.revisionRoute(old, m).Limit > old.Record.Route.Limit {
		return false
	}
	next := *p
	next.previous, next.selected, next.role = old, m, profile(m)
	w := agentWork{plan: &next}
	w.run.Before = old.Before
	input := w.prompt("", arena.RevisionTurns)
	n := len(input) + len(w.instructions()) + 4096 // reserve space for the read/search result
	if m.driver.ID != "" {
		n += driverOverhead
	}
	return n <= m.capacity() && scrub(input) == input
}

func (s *arenaSession) relays(members []arenaMember, now time.Time) []arena.Relay {
	p := s.plan
	minute := now.Unix() / 60
	if o := p.offers; o != nil && o.revision == s.ledger.Revision && o.minute == minute {
		return o.rows
	}
	registry := map[string]arenaMember{}
	groups := map[string]string{}
	var routes []arena.Route
	for _, m := range members {
		if !p.allowsRelay(s.run, m) {
			continue
		}
		key := m.candidate.ID
		registry[key], groups[key] = m, m.cfg.ID
		routes = append(routes, p.revisionRoute(s.run, m))
	}
	offers := &relayOffers{revision: s.ledger.Revision, minute: minute}
	for i, ch := range s.ledger.RankRevisionsByMember(routes, p.preview.Family, p.kind, p.preview.Mode, now, groups) {
		m := registry[ch.Route.Key]
		row := arena.Relay{Choice: ch, Name: m.candidate.Name, Harness: m.driver.ID, HarnessImage: arenaDriverLabel(m.driver), Recommended: i == 0}
		row.Attempts, row.Recovered = s.ledger.RevisionOutcomes(ch.Route, p.preview.Family, p.kind, now)
		offers.rows = append(offers.rows, row)
	}
	p.offers = offers
	return offers.rows
}

// Resolve the opaque selection against the latest host offer. Missing means
// same executor, never automatic delegation to another recipient.
func (s *arenaSession) revision(v *arena.View, member string, members []arenaMember) (*arenaPlan, error) {
	p := s.plan
	selected := p.selected
	var choice arena.Choice
	if member != "" {
		var offer *arena.Relay
		for i := range v.Relays {
			if v.Relays[i].Choice.Route.Key == member {
				offer = &v.Relays[i]
				break
			}
		}
		if offer == nil {
			return nil, changed
		}
		for _, m := range members {
			if m.candidate.ID == member {
				selected = m
				break
			}
		}
		if selected.candidate.ID != member || !p.allowsRelay(s.run, selected) || offer.Choice.Route != p.revisionRoute(s.run, selected) {
			return nil, changed
		}
		choice = offer.Choice
	} else {
		choice.Route = p.revisionRoute(s.run, selected)
		if choice.Route.Limit != v.RevisionLimit {
			return nil, changed
		}
	}
	r := choice.Route
	if v.UsedCalls+r.Calls > arena.DailyCalls || v.UsedCost+r.Limit > arena.DailyCost || r.Limit > arena.ModeLimit(p.preview.Mode) {
		return nil, arena.ErrBudget
	}
	next := *p
	next.previous, next.selected, next.role, next.offers = s.run, selected, profile(selected), nil
	next.preview.Choice, next.preview.Alternatives = choice, nil
	next.preview.Name = selected.candidate.Name
	next.preview.Harness, next.preview.HarnessImage = selected.driver.ID, arenaDriverLabel(selected.driver)
	return &next, nil
}
