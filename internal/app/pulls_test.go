package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"woody/internal/forge"
	"woody/internal/provider"

	"github.com/egoist/mygo/ui"
)

func githubFixture(t *testing.T) *Model {
	t.Helper()
	m := workspaceModel(t)
	m.page = pageDelivery
	cmd := exec.Command("git", "-C", m.repoPath, "remote", "add", "origin", "https://github.com/woody/payments-api.git")
	if e := cmd.Run(); e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("TEST_GH_GREEN", "")
	t.Setenv("TEST_GH_POST", filepath.Join(dir, "posted"))
	script := `#!/bin/sh
set -eu
pr='{"mergeable":true,"number":32,"title":"支付回调增加幂等校验","user":{"login":"lin"},"body":"用交易流水号建立唯一约束。相同回调再次到达时直接返回已有的处理结果。\n\n已补充并发请求和重试场景的回归测试。","state":"open","head":{"ref":"fix/callback","label":"fix/callback","sha":"127ce412af693ec361d1384b7a66cfcec124ddac"},"base":{"ref":"main","sha":"227ce412af693ec361d1384b7a66cfcec124ddac"},"changed_files":2}'
issue='{"number":7,"title":"支付回调增加幂等校验","user":{"login":"lin"},"state":"open","updated_at":"v1","body":"同一交易的重复回调只写入一次，并补充并发场景的回归测试。"}'
case "$4" in
*/issues\?*) printf '[%s,{"number":6,"title":"退款失败时保留重试记录","user":{"login":"kai"}}]' "$issue";;
*/branches/main) printf '{"commit":{"sha":"%s"}}' "$TEST_GH_HEAD";;
*/issues) cat >> "$TEST_GH_POST";echo "$issue";;
*/issues/7) printf '%s' "$issue";;
*/commits/*/check-runs\?*)
if test -n "$TEST_GH_GREEN";then
echo '{"total_count":1,"check_runs":[{"name":"Go / Test","status":"completed","conclusion":"success","head_sha":"127ce412af693ec361d1384b7a66cfcec124ddac"}]}'
else
echo '{"total_count":2,"check_runs":[{"name":"Go / Test","status":"completed","conclusion":"success","head_sha":"127ce412af693ec361d1384b7a66cfcec124ddac"},{"name":"Integration / Payments","status":"in_progress","head_sha":"127ce412af693ec361d1384b7a66cfcec124ddac"}]}'
fi;;
*/commits/*/status\?*) echo '{"total_count":0,"sha":"127ce412af693ec361d1384b7a66cfcec124ddac"}';;
user) echo '{"login":"reviewer"}';;
repos/woody/payments-api) echo '{"full_name":"woody/payments-api","default_branch":"main"}';;
*/pulls\?*) printf '[%s,{"number":29,"title":"精简订单状态查询","user":{"login":"mika"}},{"number":25,"title":"补齐集成测试","draft":true,"user":{"login":"kai"}}]' "$pr";;
*/pulls/32) printf '%s' "$pr";;
*/pulls/32/files\?*) printf '%s' '[{"filename":"internal/payments/callback.go","patch":"@@ -38,2 +38,5 @@\n-    return db.Save(tx)\n+    if err := db.InsertOnce(tx); err != nil {\n+        return err\n+    }\n+    return nil\n }","additions":4,"deletions":1},{"filename":"internal/payments/callback_test.go","additions":28,"deletions":0}]';;
*/issues/32/comments\?*) echo '[{"user":{"login":"kai"},"body":"并发回调和重复投递都覆盖到了。"}]';;
*/issues/32/comments) cat >> "$TEST_GH_POST";echo '{"id":40}';;
*/pulls/32/reviews) cat >> "$TEST_GH_POST";echo '{"id":41}';;
*/pulls/32/merge) test "$6" = PUT;cat >> "$TEST_GH_POST";echo '{"merged":true,"sha":"127ce412af693ec361d1384b7a66cfcec124ddac"}';;
*/reviews\?*)
if test -n "$TEST_GH_GREEN" && test -s "$TEST_GH_POST";then
echo '[{"state":"APPROVED","user":{"login":"reviewer"},"commit_id":"127ce412af693ec361d1384b7a66cfcec124ddac"}]'
else echo '[]';fi;;
*/comments\?*) echo '[]';;
*) exit 1;;
esac
`
	if e := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	return m
}

func waitPull(t *testing.T, m *Model, tt *ui.Tester) {
	t.Helper()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.github != nil && m.github.cancel == nil })
	if m.github.issue != nil {
		t.Fatal(m.github.issue)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
}
func TestGitHubReviewUI(t *testing.T) {
	m := githubFixture(t)
	tt := ui.NewTester(m.View, 1140, 760)
	tt.Frame()
	clickSave(t, tt, "GitHub · PR")
	waitPull(t, m, tt)
	clickSave(t, tt, "#32")
	waitPull(t, m, tt)
	clickSave(t, tt, "文件变更 · 2", "internal/payments/callback.go")
	if m.github.expanded == "" {
		t.Fatal("expected patch")
	}
	m.github.form.Body = "review this"
	clickSave(t, tt, "新建 PR")
	if m.github.form.Body != "" {
		t.Fatal("leaked review to create")
	}
	clickSave(t, tt, "#32")
	waitPull(t, m, tt)
	if m.github.form.Body != "review this" {
		t.Fatal("lost draft")
	}
	tt.Frame()
	clickSave(t, tt, "预览")
	if !m.github.preview {
		t.Fatal("preview missing")
	}
	if _, err := os.Stat(os.Getenv("TEST_GH_POST")); !os.IsNotExist(err) {
		t.Fatal("posted before confirmation")
	}
	clickSave(t, tt, "确认发送到 GitHub")
	waitPull(t, m, tt)
	b, err := os.ReadFile(os.Getenv("TEST_GH_POST"))
	if err != nil || strings.Count(string(b), "review this") != 1 || !strings.HasSuffix(m.github.notice, "/pull/32") {
		t.Fatal(err, string(b), m.github.notice)
	}
}

func TestMultiplexerInstallUI(t *testing.T) {
	m := workspaceModel(t)
	t.Setenv("HOME", t.TempDir())
	tt := ui.NewTester(m.View, 1100, 760)
	m.openExtensions()
	tt.Frame()
	clickSave(t, tt, "多路复用器")
	data, err := os.ReadFile("../../examples/multiplexers/tmux.json")
	if err != nil {
		t.Fatal(err)
	}
	m.extensions.manifest = string(data)
	tt.Frame()
	if len(m.plugins) != 1 {
		t.Fatal("unexpected host plugin")
	}
	clickSave(t, tt, "我信任此插件", "安装插件")
	if len(m.plugins) != 2 || m.plugins[1].ID != "tmux" || m.extensions.trustPlugin {
		t.Fatal("install failed")
	}
	m.NewProvider()
	m.useAccount("codex")
	m.transport = m.plugins[1].Key
	cfg, err := m.editorConfig()
	if err != nil || cfg.Transport != m.transport {
		t.Fatal(cfg, err)
	}
}

func TestGitHubIssueUI(t *testing.T) {
	m := githubFixture(t)
	tt := ui.NewTester(m.View, 1140, 760)
	tt.Frame()
	clickSave(t, tt, "GitHub · PR")
	waitPull(t, m, tt)
	clickSave(t, tt, "Issues")
	waitPull(t, m, tt)
	clickSave(t, tt, "Issue #7")
	waitPull(t, m, tt)
	d := m.github
	if d.ticket.Number != 7 || d.track.Branch != "woody/issue-7" || len(d.track.Jobs) != 1 {
		t.Fatal(d.track)
	}
	clickSave(t, tt, "添加子任务")
	if len(d.track.Jobs) != 2 {
		t.Fatal("missing job")
	}
	if _, e := m.issueBatch(d); e == nil {
		t.Fatal("blank plan")
	}
	clickSave(t, tt, "Pull requests", "#32")
	waitPull(t, m, tt)
	clickSave(t, tt, "CI")
	waitPull(t, m, tt)
	if !d.report.Pending || len(d.report.Checks) != 2 {
		t.Fatal(d.report)
	}
	d.detail.Files[1].Filename = ".env"
	d.detail.Files[1].Patch = "PRIVATE"
	if input := reviewInput(d); strings.Contains(input, "PRIVATE") || !strings.Contains(input, "db.InsertOnce") {
		t.Fatal("review context")
	}
	clickSave(t, tt, "CI 通过后批准此版本")
	if d.confirmation != "auto" || d.watching {
		t.Fatal("missing grant preview")
	}
	clickSave(t, tt, "取消")
	if d.confirmation != "" || d.watching {
		t.Fatal("grant persisted")
	}
	if _, err := os.Stat(os.Getenv("TEST_GH_POST")); !os.IsNotExist(err) {
		t.Fatal("unexpected write")
	}
}

func issueProviderFixture(t *testing.T) *Model {
	m := githubFixture(t)
	head, err := exec.Command("git", "-C", m.repoPath, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_GH_HEAD", strings.TrimSpace(string(head)))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "独立代码审查员") {
			if strings.Contains(string(b), "replace_text") {
				t.Error("review may not edit")
			}
			io.WriteString(w, `{"content":[{"type":"text","text":"Review findings"}]}`)
			return
		}
		if !strings.Contains(string(b), "支付回调") || !strings.Contains(string(b), "回归证据") || !strings.Contains(string(b), "replace_text") {
			t.Error("missing issue or execution constraints")
		}
		io.WriteString(w, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"add.go","old":"a + b","new":"b + a"}}]}`)
	}))
	t.Cleanup(srv.Close)
	m.own = []provider.ConfiguredAgent{{ID: "dev", DisplayName: "Lin", ProviderID: "anthropic", ModelID: "dev", Route: provider.Route{Base: srv.URL, Protocol: provider.Messages, Edit: true}}}
	return m
}

func TestIssueProviderWorkflow(t *testing.T) {
	m := issueProviderFixture(t)
	tt := ui.NewTester(m.View, 1140, 760)
	tt.Frame()
	clickSave(t, tt, "GitHub · PR")
	waitPull(t, m, tt)
	clickSave(t, tt, "Issues")
	waitPull(t, m, tt)
	clickSave(t, tt, "Issue #7")
	waitPull(t, m, tt)
	d := m.github
	d.track.Jobs = []forge.Assignment{{Member: "provider:dev", Goal: "按要求修改", Scope: "add.go"}}
	d.verify.Command = "go test ."
	clickSave(t, tt, "预览")
	if d.confirmation != "run" || d.working {
		t.Fatal("invalid plan", d.issue)
	}
	clickSave(t, tt, "确认并执行")
	waitPull(t, m, tt)
	if d.track.Phase != forge.Review || !strings.Contains(d.patch, "b + a") {
		t.Fatal(d.track, d.summary, d.confirmation, d.working, d.issue)
	}
	clickSave(t, tt, "提交并推送", "取消")
	if d.track.Phase != forge.Review || d.confirmation != "" {
		t.Fatal("unexpected publication")
	}
	src, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go"))
	if strings.Contains(string(src), "b + a") {
		t.Fatal("primary checkout modified")
	}
}
