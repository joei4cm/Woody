package agent

import (
	"strings"
	"testing"
)

func TestCreativeAdviceBoundary(t *testing.T) {
	const valid = `{"cause":"节点 2 已有回执。","check":"在队列中查找现有任务。"}`
	note, _, err := ParseCreativeAdvice(valid)
	if err != nil || note != "节点 2 已有回执。\n在队列中查找现有任务。" {
		t.Fatal(note, err)
	}
	for _, raw := range []string{
		"", valid + valid, `{"cause":"fail"}`, `{"cause":"fail","check":"ok","tool":"run"}`,
		`{"cause":"fail","check":"$(run)"}`, `{"cause":"fail","check":"https://example.com"}`,
		`{"cause":"fail","check":"\u202Etext"}`, `{"cause":"fail","check":"` + strings.Repeat("字", 161) + `"}`,
	} {
		if _, _, err := ParseCreativeAdvice(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
