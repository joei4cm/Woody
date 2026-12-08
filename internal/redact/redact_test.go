package redact

import (
	"strings"
	"testing"
)

func TestRedactsTokenAndBaseURL(t *testing.T) {
	r := New([]string{"sk-ant-secretvalue"}, "https://example.test/v1")
	got := r.String("token sk-ant-secretvalue at https://example.test/v1 failed")
	if strings.Contains(got, "secretvalue") || strings.Contains(got, "example.test") {
		t.Fatalf("secret leaked: %s", got)
	}
	if !strings.Contains(got, "自定义端点已配置") {
		t.Fatalf("%s", got)
	}
	env := r.String("ANTHROPIC_AUTH_TOKEN=sk-ant-secretvalue ANTHROPIC_BASE_URL=https://example.test/v1")
	if strings.Contains(env, "secretvalue") || strings.Contains(env, "example.test") {
		t.Fatalf("env leaked: %s", env)
	}
}
