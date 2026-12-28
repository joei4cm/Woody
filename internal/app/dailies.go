package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"time"
	"woody/internal/agent"
	"woody/internal/workflow"
)

// Keep a one-shot approval in memory, bound to this exact agent configuration.
// Changing an endpoint or restarting must not authorize a new remote call.
type judgeGrant struct {
	member string
	key    [32]byte
}

func (m *Model) trialSpeaker(id string) (speaker, judgeGrant, bool) {
	if id == "" || id == "fake" {
		return speaker{}, judgeGrant{}, false
	}
	sp, ok := m.readSpeaker(id)
	if !ok || sp.cli == "fake" {
		return speaker{}, judgeGrant{}, false
	}
	b, err := json.Marshal([]any{sp.cli, sp.bin, sp.cfg})
	return sp, judgeGrant{id, sha256.Sum256(b)}, err == nil
}

func (m *Model) prepareTrial(r *workflow.Routine, choice workflow.TrialChoice, allowed string) (judgeGrant, error) {
	var grant judgeGrant
	if choice == (workflow.TrialChoice{}) {
		return grant, nil
	}
	if choice.Judge != "" {
		if choice.Judge != allowed || r.Trigger != "now" && r.Trigger != "device" {
			return grant, changed
		}
		var ok bool
		_, grant, ok = m.trialSpeaker(allowed)
		if !ok {
			return grant, changed
		}
	}
	return grant, r.StartTrial(choice.Node, choice.Judge != "")
}

func (d *personalDirector) rememberJudge(id string, g judgeGrant) {
	if g.member == "" {
		return
	}
	if d.judges == nil {
		d.judges = make(map[string]judgeGrant)
	}
	for k := range d.judges {
		if d.index(k) < 0 {
			delete(d.judges, k)
		}
	}
	d.judges[id] = g
}

func (m *Model) trialContext(ctx context.Context, id string) context.Context {
	d := &m.director
	g, ok := d.judges[id]
	if !ok {
		return ctx
	}
	delete(d.judges, id)
	return workflow.WithJudge(ctx, m.trialJudge(id, g))
}
func (m *Model) trialJudge(id string, g judgeGrant) workflow.Judge {
	d := &m.director
	return func(ctx context.Context, grades [2]workflow.Quality) string {
		m.mu.Lock()
		sp, current, ready := m.trialSpeaker(g.member)
		i := d.index(id)
		valid := ready && current == g && i >= 0 && d.active == id && (d.owner == nil || m.deviceFor(d.Tasks[i]) == d.owner)
		m.mu.Unlock()
		if !valid || ctx.Err() != nil {
			return ""
		}
		body, _ := json.Marshal(grades)
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		reply, err := readReply(ctx, sp.cli, sp.bin, sp.cfg, agent.CreativeJudgePrompt, string(body), func(string) {})
		if err != nil {
			return ""
		}
		return strings.TrimSpace(reply.Text)
	}
}
