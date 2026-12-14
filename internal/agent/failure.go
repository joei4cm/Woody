package agent

import (
	"errors"
	"strings"
)

// Only adapters mark failed model calls. Local validation, policy, Git and
// verification errors must never trigger a request to a different account.
type CallIssue string

const (
	Quota       CallIssue = "额度耗尽"
	Throttled   CallIssue = "限流"
	Timeout     CallIssue = "调用超时"
	Unavailable CallIssue = "调用失败"
)

type callError struct {
	issue CallIssue
	err   error
}

func (e *callError) Error() string { return e.err.Error() }
func (e *callError) Unwrap() error { return e.err }
func (k CallIssue) Wrap(err error) error {
	if k == "" || err == nil {
		return err
	}
	return &callError{k, err}
}
func Issue(err error) CallIssue {
	var e *callError
	if errors.As(err, &e) {
		return e.issue
	}
	return ""
}

// Inspect diagnostics only at the adapter boundary. Never copy a provider
// body, failed model response or CLI transcript into the next prompt.
func ClassifyCall(status int, diagnostic string) CallIssue {
	s := strings.ToLower(diagnostic)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(s, w) {
				return true
			}
		}
		return false
	}
	switch {
	case status == 401 || status == 403 || has("unauthorized", "authentication", "auth_error", "auth failed", "http 401", "401 unauthorized", "http status 401", "http status 403", "http 403",
		"not authenticated", "login failed", "invalid token",
		"invalid_api_key", "invalid api key", "not logged in", "please log in", "login required",
		"forbidden", "permission denied", "access denied", "permission_error",
		"policy violation", "safety", "context_length_exceeded",
		"strace:", "ptrace(", "sandbox denied", "权限不足", "认证失败"):
		return ""
	case status == 402 || has("insufficient_quota", "exceeded your current quota", "quota exceeded", "quota_exceeded",
		"quota exhausted", "billing_hard_limit", "credit balance", "insufficient balance",
		"usage limit", "usage_limit", "insufficient credits", "quota has been exceeded",
		"out of credits", "额度耗尽", "余额不足", "配额不足"):
		return Quota
	case has("invalid_request_error", "invalid_request", "invalid_argument", "invalid model", "model_not_found",
		"bad request", "invalid tool", "max_turns", "max_budget"):
		return ""
	case status == 429 || has("rate_limit", "rate limit", "too many requests", "resource_exhausted",
		"http 429", "限流", "请求过于频繁"):
		return Throttled
	case status == 408 || status == 504 || has("timed out", "timeout", "deadline exceeded", "调用超时"):
		return Timeout
	case status == 0 || status >= 500:
		return Unavailable
	}
	return ""
}
