package agent

import (
	"strings"
	"testing"
)

func TestConversationPurpose(t *testing.T) {
	plain := ConversationPrompt("简洁", false)
	for _, term := range []string{"只读", "个人助理", "简洁", "不得声称", "没有授予设备"} {
		if !strings.Contains(plain, term) {
			t.Error(term)
		}
	}
	if strings.Contains(plain, "工程成员") || !strings.Contains(ConversationPrompt("", true), "相对路径") {
		t.Fatal("mixed conversation modes")
	}
}
