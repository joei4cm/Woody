package workflow

import "slices"

// Only the primary owner supplies diagnostic comparisons and history.
// Other authorized domains are usable solely for exact input matches.
type Cache struct {
	scope, owner string
	exact        map[string]cacheEntry
	owned        map[int][]cacheEntry
}

func (idx CacheIndex) Lookup(scope string, owners []string) Cache {
	if !shaPattern.MatchString(scope) || len(owners) == 0 || !shaPattern.MatchString(owners[0]) {
		return Cache{}
	}
	c := Cache{scope: scope, owner: owners[0], exact: map[string]cacheEntry{}, owned: map[int][]cacheEntry{}}
	seen := map[[2]string]bool{}
	for _, e := range idx.entries {
		if e.Scope != scope || !slices.Contains(owners, e.Owner) {
			continue
		}
		if e.Owner == c.owner {
			c.owned[e.Node] = append(c.owned[e.Node], e)
		}
		// A removed or unverifiable newer result supersedes older matches
		// by the same owner. Old files remain in that owner's history.
		key := [2]string{e.Owner, e.Key}
		if seen[key] {
			continue
		}
		seen[key] = true
		old, ok := c.exact[e.Key]
		if !e.Missing && e.Revision != "" && (!ok || e.Owner == c.owner && old.Owner != c.owner) {
			c.exact[e.Key] = e
		}
	}
	return c
}

// Keep journal-only use available for pre-index callers. Once a host uses
// owner isolation, the index's explicit allowlist is the only route to reuse.
func CacheFor(tasks []Routine, scope string) Cache {
	c := Cache{scope: scope, exact: map[string]cacheEntry{}}
	for _, r := range tasks {
		if scope == "" || r.CacheScope != scope || r.CacheOwner != "" || r.State != Finished {
			continue
		}
		for i, s := range r.Steps {
			if s.CacheKey == "" || s.CacheRevision == "" || s.Output == "" || s.Pending != nil {
				continue
			}
			if _, ok := c.exact[s.CacheKey]; !ok {
				e := describeCache(r, i)
				e.Name, e.Digest, e.Created, e.Bytes = s.Output, s.Digest, r.Created, s.CacheResult.Bytes
				c.exact[s.CacheKey] = e
			}
		}
	}
	return c
}

func (e cacheEntry) result() CacheResult {
	return CacheResult{Hit: true, Reason: "hit", Bytes: e.Bytes, Created: e.Created, Name: e.Name, Digest: e.Digest, Owner: e.Owner, Blocks: slices.Clone(e.Blocks)}
}

func (c Cache) resolve(r Routine, i int) (cacheEntry, string) {
	s := r.Steps[i]
	if r.CacheScope == "" || c.scope != "" && (c.scope != r.CacheScope || c.owner != r.CacheOwner) ||
		s.Pending != nil || s.CacheNode <= 0 || cacheExt(s.Tool) == "" {
		return cacheEntry{}, "disabled"
	}
	if s.CacheKey == "" {
		if len(s.Inputs) > 0 {
			return cacheEntry{}, "upstream"
		}
		return cacheEntry{}, "disabled"
	}
	if e, ok := c.exact[s.CacheKey]; ok && e.Node == s.CacheNode && e.Tool == s.Tool {
		return e, "hit"
	}
	previous := c.owned[s.CacheNode]
	if len(previous) == 0 {
		return cacheEntry{}, "cold"
	}
	for _, e := range previous {
		if e.Key != s.CacheKey {
			continue
		}
		if e.Missing {
			if e.Reason == "changed" {
				return cacheEntry{}, "changed"
			}
			return cacheEntry{}, "missing"
		}
		if e.Revision == "" {
			return cacheEntry{}, "unverified"
		}
	}
	old, now := previous[0], describeCache(r, i)
	switch {
	case old.Tool != now.Tool || old.Model != now.Model:
		return cacheEntry{}, "model"
	case old.Prompt != now.Prompt:
		return cacheEntry{}, "prompt"
	case old.Reference != now.Reference:
		return cacheEntry{}, "reference"
	case old.Inputs != now.Inputs:
		return cacheEntry{}, "upstream"
	default:
		return cacheEntry{}, "parameters"
	}
}

func (c Cache) Preview(r Routine) []CacheResult {
	out := make([]CacheResult, len(r.Steps))
	// A model's revision may not be verifiable. Keep the last matching
	// render visible without feeding its digest into execution estimates.
	display := r
	display.Steps = slices.Clone(r.Steps)
	r.Steps = slices.Clone(r.Steps)
	for i := range r.Steps {
		s := &r.Steps[i]
		s.CacheKey = r.stepKey(i)
		match, reason := c.resolve(r, i)
		s.Digest = match.Digest
		p := &out[i]
		p.Reason = reason
		if c.scope != "" && (c.scope != r.CacheScope || c.owner != r.CacheOwner) {
			continue
		}
		d := &display.Steps[i]
		d.CacheKey = display.stepKey(i)
		d.Digest = match.Digest
		if history := c.owned[s.CacheNode]; reason != "hit" && len(history) > 0 && d.CacheKey != "" && s.Pending == nil {
			e := history[0]
			if !e.Missing && e.Tool == s.Tool && e.Key == d.CacheKey {
				p.PreviousMatch = true
				d.Digest = e.Digest
			}
		}
		seen := map[string]bool{}
		if reason == "hit" {
			*p = match.result()
			p.History = []CacheResult{match.result()}
			if match.Owner == c.owner && match.Reason != "" {
				p.History[0].Reason = match.Reason
			}
			seen[match.Name] = true
		}
		for _, e := range c.owned[s.CacheNode] {
			if e.Missing || seen[e.Name] {
				continue
			}
			seen[e.Name] = true
			p.Bytes += e.Bytes
			if len(p.History) < 4 {
				h := e.result()
				h.Hit = false
				h.Reason = e.Reason
				p.History = append(p.History, h)
			}
		}
	}
	return out
}

func (c Cache) Estimate(r Routine) []bool {
	hits := make([]bool, len(r.Steps))
	if len(c.exact) == 0 {
		return hits
	}
	r.Steps = slices.Clone(r.Steps)
	for i := range r.Steps {
		s := &r.Steps[i]
		s.CacheKey = r.stepKey(i)
		hit, reason := c.resolve(r, i)
		hits[i] = reason == "hit"
		s.Digest = hit.Digest
	}
	return hits
}
