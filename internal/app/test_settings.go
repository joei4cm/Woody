package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/app/assets"
	"woody/internal/locale"
)

func (m *Model) verificationPath() string {
	return filepath.Join(filepath.Dir(m.appearancePath), fmt.Sprintf("test-%x.json", sha256.Sum256([]byte(m.repoPath))))
}
func (m *Model) loadVerification() {
	var spec agent.Verification
	if b, err := os.ReadFile(m.verificationPath()); err == nil && json.Unmarshal(b, &spec) == nil {
		m.verify = spec
	} else {
		m.verify = agent.Verification{Command: "go test ./...", Directory: "."}
		if choices := agent.ProjectChecks(m.repoPath); len(choices) > 0 {
			m.verify.Command = choices[0]
			m.verify.Skip = choices[0] != "go test ./..."
		}
	}
}
func (m *Model) saveVerification() error {
	v := m.editVerify
	v.Directory = strings.TrimSpace(v.Directory)
	if !v.Skip {
		if strings.TrimSpace(v.Command) == "" {
			return fmt.Errorf("请输入测试命令或选择跳过")
		}
		if _, err := v.Dir(m.repoPath); err != nil {
			return err
		}
	}
	if err := savePreference(m.verificationPath(), v); err != nil {
		return err
	}
	m.verify = v
	return nil
}
func testLabel(v agent.Verification) string {
	if v.Skip {
		return "跳过测试"
	}
	if v.Directory != "" && v.Directory != "." {
		return v.Directory + " · " + v.Label()
	}
	return v.Label()
}
func (m *Model) testSettings(c *ui.Context, p paint) {
	ui.DialogBase(c, &m.testsOpen, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(back, panel, p, 532)
		ui.Text(c, locale.T(c, "项目测试")).FontSize(19).Bold()
		ui.Text(c, locale.T(c, "只在本机保存。确认执行后运行指定程序，参数以空格分隔，不解析 Shell 表达式。请只运行你信任的命令。")).FontSize(13).TextColor(p.ink2)
		choices := ui.Local(panel, "checks", func() []string { return agent.ProjectChecks(m.repoPath) })
		if len(*choices) > 0 {
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for _, cmd := range *choices {
					m.dispatchChip(c, p, cmd, m.editVerify.Command == cmd && !m.editVerify.Skip && m.editVerify.Directory == ".", func() { m.editVerify = agent.Verification{Command: cmd, Directory: "."} })
				}
			})
		}
		formField(c, p, locale.T(c, "测试命令"), "", func() {
			singleInput(c, &m.editVerify.Command, m.currentDensity(), p).Placeholder(locale.T(c, "例如 go test ./..."))
		})
		formField(c, p, locale.T(c, "工作目录"), locale.T(c, "仓库内的相对路径"), func() { singleInput(c, &m.editVerify.Directory, m.currentDensity(), p).Placeholder(".") })
		if strings.TrimSpace(m.editVerify.Command) == "go test ." && !m.editVerify.Skip {
			ui.Text(c, locale.T(c, "仅测试当前包，不含子目录")).TextColor(p.amber).FontSize(12)
		}
		if m.verifyError != "" {
			ui.Text(c, locale.T(c, m.verifyError)).TextColor(p.red)
		}
		ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
			m.dispatchChip(c, p, locale.T(c, "自动运行"), !m.editVerify.Skip, func() { m.editVerify.Skip = false })
			m.dispatchChip(c, p, locale.T(c, "跳过测试"), m.editVerify.Skip, func() { m.editVerify.Skip = true })
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { m.testsOpen = false })
			m.actionButton(c, p, locale.T(c, "保存测试配置"), nil, true, false, func() {
				if err := m.saveVerification(); err != nil {
					m.verifyError = err.Error()
				} else {
					m.testsOpen = false
				}
			})
		})
	})
}
