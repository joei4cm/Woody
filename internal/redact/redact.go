// Package redact strips credentials from logs and subprocess output.
// A token value is never written. A base URL is replaced with a fixed
// phrase, and an environment variable is recorded as set, not as a value.
package redact

import (
	"os"
	"regexp"
	"strings"
)

// Redactor scrubs known secrets and common credential shapes.
type Redactor struct {
	secrets []string
	baseURL string
}

// New builds a redactor. secrets are exact values to erase, such as a
// token read from the environment. baseURL, when set, is replaced with
// "自定义端点已配置". Empty secrets are ignored.
func New(secrets []string, baseURL string) *Redactor {
	var kept []string
	for _, s := range secrets {
		if s != "" {
			kept = append(kept, s)
		}
	}
	return &Redactor{secrets: kept, baseURL: strings.TrimSpace(baseURL)}
}

var (
	assign      = regexp.MustCompile(`(?i)\b(ANTHROPIC_AUTH_TOKEN|ANTHROPIC_API_KEY|ANTHROPIC_BASE_URL|OPENAI_API_KEY|AUTHORIZATION)\s*=\s*\S+`)
	bearer      = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._\-]{8,}`)
	sk          = regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{8,}\b`)
	githubToken = regexp.MustCompile(`\b(?:gh[pousr]_[a-zA-Z0-9_]{20,}|github_pat_[a-zA-Z0-9_]{20,})\b`)
	urlPat      = regexp.MustCompile(`https?://[^\s"']+`)
)

// String returns s with secrets removed.
func (r *Redactor) String(s string) string {
	if r == nil {
		return scrubGeneric(s)
	}
	for _, secret := range r.secrets {
		s = strings.ReplaceAll(s, secret, "[redacted]")
	}
	if r.baseURL != "" {
		s = strings.ReplaceAll(s, r.baseURL, "自定义端点已配置")
		s = strings.ReplaceAll(s, strings.TrimRight(r.baseURL, "/"), "自定义端点已配置")
	}
	return scrubGeneric(s)
}

func scrubGeneric(s string) string {
	s = assign.ReplaceAllStringFunc(s, func(m string) string {
		parts := strings.SplitN(m, "=", 2)
		name := strings.TrimSpace(parts[0])
		if strings.EqualFold(name, "ANTHROPIC_BASE_URL") {
			return name + "=自定义端点已配置"
		}
		return name + "=已设置"
	})
	s = bearer.ReplaceAllString(s, "Bearer [redacted]")
	s = sk.ReplaceAllString(s, "[redacted]")
	return githubToken.ReplaceAllString(s, "[redacted]")
}

// Args redacts each argument. The slice length is unchanged.
func (r *Redactor) Args(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = r.String(a)
	}
	return out
}

// URL drops any URL, including one that was not passed to New. Use this
// on error strings from HTTP clients, which embed the request URL.
func (r *Redactor) URL(s string) string {
	s = r.String(s)
	return urlPat.ReplaceAllString(s, "自定义端点已配置")
}

var envSecret = regexp.MustCompile("_(KEY|TOKEN|SECRET)(_[0-9]+)?$")

// Environment includes custom credentials referenced by provider routes.
func Environment() *Redactor {
	var secrets []string
	for _, pair := range os.Environ() {
		key, v, _ := strings.Cut(pair, "=")
		if envSecret.MatchString(key) && len(v) >= 4 {
			secrets = append(secrets, v)
		}
	}
	return New(secrets, os.Getenv("ANTHROPIC_BASE_URL"))
}
