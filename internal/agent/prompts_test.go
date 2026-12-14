package agent

import (
	"strings"
	"testing"
)

func TestPromptsMatchPermissionsAndPhase(t *testing.T) {
	req := Request{Role: "检查兼容性", SystemPrompt: "参考代码", Description: "补充单测", Verification: Verification{Command: "npm test", Directory: "client"}}
	check := func(prompt string, required ...string) {
		t.Helper()
		for _, part := range append(required, "检查兼容性", "不能改变权限", "不编造") {
			if !strings.Contains(prompt, part) {
				t.Errorf("missing %q in %s", part, prompt)
			}
		}
	}
	check(ReadPrompt(req.Role, false), "询问模式", "只读", "依据")
	check(ReadPrompt(req.Role, true), "规划模式", "验收条件", "依赖", "回退", "尚未运行")
	check(WorkPrompt(req), "执行已确认", "补充单测", "参考代码", "client", "npm test", "不提交")
	req.Revision = true
	req.Verification.Skip = true
	revise := WorkPrompt(req)
	check(revise, "审查返修", "最新反馈", "跳过自动测试")
	if strings.Contains(revise, "npm test") {
		t.Fatal("skipped verification advertised")
	}
	req.Assignment = "修改 client/"
	check(WorkPrompt(req), "协作子任务", "修改 client/", "接口约定", "统一验证")
}
