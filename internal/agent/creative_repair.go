package agent

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CreativeRepairPrompt gets a bounded set of diagnostic facts, never the
// user's brief, model files, project history or the provider's error text.
const CreativeRepairPrompt = `You are Woody's read-only creative workflow troubleshooter. Your only input is a JSON record of classified failure signals. Write in its language. Return exactly {"cause":"...","check":"...","recommend":false} with no other fields. Each text field is one short sentence, at most 160 characters.
Recommend is a boolean. Only recommend the supplied Candidate when it fits the failure, after explaining the tradeoff. With no Candidate, use false. half-size halves both dimensions of the failed render, reducing detail. omit-lora drops the optional style adapter, which can change appearance. silent-cut removes all audio from the final export. Never invent a fix, assume the user accepts a quality loss, or claim your recommendation changes any settings. The user reviews and confirms separately.
Cause: name the node number and what the signal establishes. Distinguish hypotheses from facts. A paired trial can fail independently. A quota-or-rate response does not prove zero credit.
Check: suggest one concrete, reversible check using the indicated service's UI, explaining what result to look for. Prioritize avoiding duplicate purchases. Preserve completed outputs. A receipt means check the existing job. A missing receipt does not prove rejection. Never propose another submission before reconciliation. For a missing asset advise restoring the approved source. For memory pressure suggest freeing other workloads. Do not choose a different service or propose changing permissions. Never request prompts, credentials, links, paths, logs or shell commands. Do not claim to have inspected files, executed a tool or repaired anything. No Markdown, URLs or code.`

func ParseCreativeAdvice(raw string) (string, bool, error) {
	bad := errors.New("invalid creative advice")
	if len(raw) > 4096 || !utf8.ValidString(raw) {
		return "", false, bad
	}
	var reply struct {
		Cause, Check string
		Recommend    bool
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&reply) != nil || dec.Decode(new(any)) != io.EOF {
		return "", false, bad
	}
	for _, value := range []string{reply.Cause, reply.Check} {
		if value == "" || strings.TrimSpace(value) != value || utf8.RuneCountInString(value) > 160 || strings.ContainsAny(value, "/\\<>$|\x60") || strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) >= 0 {
			return "", false, bad
		}
	}
	return reply.Cause + "\n" + reply.Check, reply.Recommend, nil
}
