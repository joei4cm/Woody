package learning

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"woody/internal/provider"
	"woody/internal/redact"
)

const (
	maxInput  = 30000 // bytes of system + user text in each invocation
	maxOutput = 1024  // protocol output limit, including reasoning where supported
)

// Limits is a host policy. Neither a supplied Trial nor a remote client can
// set per-call limits or enlarge a trial by sending an arbitrary mode.
func Limits(mode string) Budget {
	calls := 0
	switch mode {
	case "pair":
		calls = 2
	case "repeat":
		calls = 4
	default:
		return Budget{}
	}
	return Budget{Calls: calls, InputBytes: maxInput * calls, OutputTokens: maxOutput * calls, Seconds: 30 * calls}
}

// Prepared binds a trial to the resolved account at confirmation time.
// Keep it only for this run. It must not be logged or serialized.
type Prepared struct {
	probe provider.ProbeCall
	room  int
}

func Prepare(cfg provider.ConfiguredAgent) (Prepared, error) {
	cfg.Route = cfg.Connection()
	probe, err := provider.PrepareProbe(cfg, maxOutput)
	if err != nil {
		return Prepared{}, err
	}
	return Prepared{probe: probe, room: cfg.Route.Context - min(cfg.Route.MaxOutput, maxOutput)}, nil
}

func Supports(cfg provider.ConfiguredAgent) bool {
	_, err := Prepare(cfg)
	return err == nil
}

func Compare(ctx context.Context, cfg provider.ConfiguredAgent, trial Trial, baseSystem, candidateSystem, input string, parse func(string) ([]Finding, error), progress func(int)) (Trial, error) {
	// A zero Prepared is rejected by the same preflight as an invalid mode.
	prepared, _ := Prepare(cfg)
	return prepared.Compare(ctx, trial, baseSystem, candidateSystem, input, parse, progress)
}

// CheckInput is also called before a durable debit, so an unsupported
// context or unsafe excerpt never consumes the project allowance.
func (p Prepared) CheckInput(baseSystem, candidateSystem, input string) error {
	// Check both requests before any account is charged. The byte limit is
	// independent from the provider's context check and token pricing.
	rd := redact.Environment()
	if len(input) > maxInput || max(len(baseSystem), len(candidateSystem)) > maxInput-len(input) ||
		max(utf8.RuneCountInString(baseSystem), utf8.RuneCountInString(candidateSystem)) > p.room-utf8.RuneCountInString(input) {
		return errors.New("超过上下文限制，请缩短消息或引用")
	}
	for _, s := range []string{baseSystem, candidateSystem, input} {
		if strings.TrimSpace(s) == "" || !utf8.ValidString(s) || strings.ContainsRune(s, 0) || rd.String(s) != s {
			return errors.New("请缩短内容并移除凭据")
		}
	}
	return nil
}

// Compare runs two independent, text-only reviews on a single immutable
// excerpt. Both arms see the same user message and neither sees the other's
// response. Repetition is opt-in and requires the first pair to succeed.
// Only the full result is publishable. No output, even a valid first arm,
// survives a failed or cancelled trial.
func (p Prepared) Compare(ctx context.Context, trial Trial, baseSystem, candidateSystem, input string, parse func(string) ([]Finding, error), progress func(int)) (t Trial, err error) {
	start := time.Now()
	t = Trial{
		ID: trial.ID, Reader: trial.Reader, Mode: trial.Mode, Files: trial.Files,
		A: Arm{Skill: trial.A.Skill}, B: Arm{Skill: trial.B.Skill},
		Budget: Limits(trial.Mode), State: "failed",
	}
	defer func() {
		t.Millis = int(time.Since(start).Milliseconds())
		if err != nil {
			t.A.Findings = nil
			t.B.Findings = nil
			if errors.Is(err, context.Canceled) {
				t.State = "cancelled"
			}
		}
	}()
	if err = ctx.Err(); err != nil {
		return t, err
	}
	if p.probe == nil || t.Budget.Calls == 0 || parse == nil || baseSystem == candidateSystem {
		return t, errors.New("invalid review trial")
	}
	if e := p.CheckInput(baseSystem, candidateSystem, input); e != nil {
		return t, e
	}
	rd := redact.Environment()
	ctx, stop := context.WithTimeout(ctx, time.Duration(t.Budget.Seconds)*time.Second)
	defer stop()
	type response struct {
		arm    *Arm
		text   string
		millis int
		err    error
	}
	for offset := 0; offset < t.Budget.Calls; offset += 2 {
		if err = ctx.Err(); err != nil {
			return t, err
		}
		replies := make(chan response, 2)
		for i, arm := range []*Arm{&t.A, &t.B} {
			if err = ctx.Err(); err != nil {
				break
			}
			// Reserve each call before it can leave the process. A lost
			// response counts against the budget exactly like a success.
			arm.Calls++
			t.Calls++
			if progress != nil {
				progress(t.Calls)
			}
			system := baseSystem
			if i == 1 {
				system = candidateSystem
			}
			go func() {
				started := time.Now()
				reply, e := p.probe(ctx, system, input)
				replies <- response{arm, reply.Text, int(time.Since(started).Milliseconds()), e}
			}()
		}
		for n := offset; n < t.Calls; n++ {
			r := <-replies
			r.arm.Millis += r.millis
			if err != nil {
				continue
			}
			err = ctx.Err()
			if err == nil {
				err = r.err
			}
			if err == nil {
				var findings []Finding
				findings, err = parse(rd.String(r.text))
				if err == nil {
					r.arm.Findings = stableFindings(r.arm.Findings, findings, offset > 0)
				}
			}
			if err != nil {
				stop()
			}
		}
		if err != nil {
			return t, err
		}
	}
	if err = ctx.Err(); err != nil {
		return t, err
	}
	t.State = "done"
	return t, nil
}

// An anchor occurring twice within one answer counts once, never as a
// repeat. Agreement on location and severity is not a correctness verdict.
func stableFindings(first, current []Finding, repeated bool) []Finding {
	type anchor struct {
		file     string
		line     int
		severity string
	}
	key := func(f Finding) anchor { return anchor{f.File, f.Line, f.Severity} }
	matches := make(map[anchor]bool)
	for _, f := range current {
		matches[key(f)] = true
	}
	if !repeated {
		first = current
	}
	var out []Finding
	for _, f := range first {
		if matches[key(f)] {
			out = append(out, f)
			delete(matches, key(f))
		}
	}
	return out
}
