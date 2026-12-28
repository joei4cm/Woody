package workflow

import (
	"context"
	"errors"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
)

const (
	Soul          = "Higgsfield · Soul 2"
	SeedanceText  = "Higgsfield · Seedance 2.0 T2V"
	SeedanceFrame = "Higgsfield · Seedance 2.0 I2V"
)

var (
	ErrCloud      = errors.New("cloud generation unavailable")
	ErrCloudAuth  = errors.New("cloud credentials rejected")
	ErrCloudQuota = errors.New("cloud credits or rate limit")
	ErrCloudTools = errors.New("no compatible generation tools")
	tapModel      = regexp.MustCompile(`^TapNow\.(ai|plus) · (Image|Video)( · [a-zA-Z0-9_][a-zA-Z0-9_./-]{0,63})?$`)
)

// Canvas model IDs are inert. Neither a shared graph nor a template can
// choose an endpoint, pass HTTP headers, or select an MCP tool by name.
func CloudProvider(name string) string {
	switch name {
	case Soul, SeedanceText, SeedanceFrame:
		return "Higgsfield"
	}
	if tapModel.MatchString(name) && !strings.HasSuffix(strings.ToLower(name), ".safetensors") {
		return strings.SplitN(name, " · ", 2)[0]
	}
	return ""
}
func IsCloud(name string) bool        { return CloudProvider(name) != "" }
func (p Profile) AcceptsPrompt() bool { return p.Wan || IsCloud(p.Name) }
func (r Routine) CloudNodes() (providers []string, count int, upload bool) {
	for _, s := range r.Steps {
		model := s.Model
		if s.Tool == "shot" {
			model = r.Image
		}
		if provider := CloudProvider(model); provider != "" {
			if !slices.Contains(providers, provider) {
				providers = append(providers, provider)
			}
			count++
			upload = upload || model == SeedanceFrame
		}
	}
	return
}

// Cloud is a host-only immutable snapshot. Never serialize keys, signed
// URLs, OAuth sessions, or executable configuration into a plan.
type Cloud struct {
	key       string
	tap       *tapConnection
	transport http.RoundTripper
	onStage   func(string)
}

func (c Cloud) WithHiggsfield(key string) Cloud {
	c.key = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(key), "Key "))
	return c
}
func HiggsfieldKey() string {
	for _, name := range []string{"HF_CREDENTIALS", "HF_API_KEY"} {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	if id, secret := os.Getenv("HF_API_KEY_ID"), os.Getenv("HF_API_KEY_SECRET"); id != "" && secret != "" {
		return id + ":" + secret
	}
	return ""
}
func (c Cloud) Models() []string {
	var names []string
	if c.key != "" {
		names = append(names, Soul, SeedanceText, SeedanceFrame)
	}
	if c.tap != nil {
		names = append(names, c.tap.names...)
	}
	return names
}
func (e Engine) WithCloud(c Cloud) Engine { e.cloud = c; return e }

func (c Cloud) generate(ctx context.Context, s *Step, model, prompt string, frame, end []byte, aspect string, checkpoint func() error) ([]byte, error) {
	if !slices.Contains(c.Models(), model) {
		return nil, ErrCloudAuth
	}
	if !s.Sampling.Valid(model, aspect) || len(prompt) > 8192 || (model != SeedanceFrame && strings.TrimSpace(prompt) == "") || (s.Tool == "video") != (VideoProfile(model).Name != "") {
		return nil, ErrPlan
	}
	if aspect == "" {
		aspect = "16:9"
	}
	if s.Pending != nil && (!idPattern.MatchString(s.Pending.ID) || s.Pending.Video != (s.Tool == "video")) {
		return nil, ErrPlan
	}
	save := func(id string) error {
		if !idPattern.MatchString(id) {
			return ErrCloud
		}
		s.Pending = &Job{ID: id, Video: s.Tool == "video"}
		s.Submitting = false
		if checkpoint() != nil {
			return ErrStore
		}
		return nil
	}
	if CloudProvider(model) == "Higgsfield" {
		return c.higgsfield(ctx, s, model, prompt, frame, end, aspect, save)
	}
	return c.tapNow(ctx, s, model, prompt, aspect, save)
}

func IsSeedance(model string) bool { return model == SeedanceFrame || model == SeedanceText }

// Cloud samplers do not expose ComfyUI settings. Seed is a local variation
// identifier for incremental execution, never a reproducibility claim.
func (s Sampling) ForModel(model string) Sampling {
	if IsCloud(model) {
		next := Sampling{Seed: s.Seed, Continuity: s.Continuity}
		if IsSeedance(model) {
			next.Seconds, next.Resolution = s.Seconds, s.Resolution
		}
		return next
	}
	if p := VideoProfile(model); p.Name != "" && !p.AcceptsPrompt() {
		s.Continuity = Continuity{}
	}
	s.Seconds, s.Resolution = 0, ""
	return s
}
func (s Sampling) ClipSettings() (int, string) {
	seconds, resolution := s.Seconds, s.Resolution
	if seconds == 0 {
		seconds = 5
	}
	if resolution == "" {
		resolution = "720p"
	}
	return seconds, resolution
}

// Check every remaining paid route before starting any work on a mixed
// canvas, including on recovery when the host may not yet be signed in.
func (c Cloud) Ready(r Routine) bool {
	for _, step := range r.Steps {
		if step.Output != "" {
			continue
		}
		model := step.Model
		if step.Tool == "shot" {
			model = r.Image
		}
		if !IsCloud(model) {
			continue
		}
		if !slices.Contains(c.Models(), model) {
			return false
		}
		if CloudProvider(model) != "Higgsfield" && step.Pending == nil {
			tool := c.tap.models[model]
			aspect := r.Aspect
			if aspect == "" {
				aspect = "16:9"
			}
			if len(tool.ratios) > 0 && !slices.Contains(tool.ratios, aspect) {
				return false
			}
		}
	}
	return true
}
