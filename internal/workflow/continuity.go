package workflow

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Cue is a portable appearance or setting. Equality is by name AND content,
// so a different branch's identically named character is never overwritten.
type Cue struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (v Cue) Valid() bool {
	if v == (Cue{}) {
		return true
	}
	if len(v.Name) > 144 || utf8.RuneCountInString(v.Name) > 36 || len(v.Description) > 1024 {
		return false
	}
	for i, s := range []string{v.Name, v.Description} {
		if s == "" || strings.TrimSpace(s) != s || !utf8.ValidString(s) || strings.IndexFunc(s, func(r rune) bool {
			return unicode.Is(unicode.Bidi_Control, r) || unicode.IsControl(r) && (r != '\n' || i == 0)
		}) >= 0 {
			return false
		}
	}
	return true
}

// Continuity travels only with nodes using the card. A partial run or
// exported fragment cannot leak the rest of the cast.
type Continuity struct {
	Character Cue `json:",omitzero"`
	Scene     Cue `json:",omitzero"`
}

func (v Continuity) Card(scene bool) Cue {
	if scene {
		return v.Scene
	}
	return v.Character
}
func (v *Continuity) Set(scene bool, card Cue) {
	if scene {
		v.Scene = card
	} else {
		v.Character = card
	}
}

func (v Continuity) Safe(scrub func(string) string) bool {
	if v == (Continuity{}) {
		return true
	}
	for _, card := range []Cue{v.Character, v.Scene} {
		if !card.Valid() || scrub(card.Name) != card.Name || scrub(card.Description) != card.Description {
			return false
		}
	}
	return true
}

// Prompt is shared by the approval surface, API export, local sampler and
// cloud adapters. Never write the composed text back into the original node.
func (v Continuity) Prompt(text string) string {
	if v == (Continuity{}) {
		return text
	}
	parts := make([]string, 0, 3)
	for _, card := range []Cue{v.Character, v.Scene} {
		if card.Name != "" && !strings.Contains(text, card.Description) {
			parts = append(parts, card.Name+" · "+card.Description)
		}
	}
	if text != "" {
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n")
}

func (v Continuity) fits(text string) bool {
	return v == (Continuity{}) || v.Character.Valid() && v.Scene.Valid() && len(v.Prompt(text)) <= 8192
}

func (n CanvasNode) AcceptsCards() bool {
	return n.Tool == "shot" || n.Tool == "video" && (n.Model == "" || VideoProfile(n.Model).AcceptsPrompt())
}

// ApplyCue edits only the chosen field and only if every selected node still
// holds the value shown when the panel opened. Concurrent edits to other
// fields are preserved. A failure leaves the caller's graph untouched.
func (g *Canvas) ApplyCue(scene bool, expected map[int]Cue, card Cue) error {
	if len(expected) == 0 || !card.Valid() {
		return ErrPlan
	}
	next := g.Clone()
	for id, before := range expected {
		n := next.Node(id)
		if n == nil || !n.AcceptsCards() || n.Sampling.Continuity.Card(scene) != before {
			return ErrPlan
		}
		n.Sampling.Continuity.Set(scene, card)
	}
	if !next.ValidDraft() {
		return ErrPlan
	}
	*g = next
	return nil
}

func (g Canvas) Cards(scene bool) []Cue {
	var cards []Cue
	for _, n := range g.Nodes {
		card := n.Sampling.Continuity.Card(scene)
		if card.Name != "" && !slices.Contains(cards, card) {
			cards = append(cards, card)
		}
	}
	return cards
}
