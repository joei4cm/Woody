package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Personal workflows have no repository write path, agent credentials or
// device projection. A job captures exactly the input visible on submission.
type creativeSpace struct {
	canvasFocus               bool
	loras, controls           []string
	open, unread, clear       bool
	deleting, sending         string
	limit                     int
	mode                      int
	text, incoming            string
	missing                   []string
	scanned                   bool
	files, models             []string
	model                     [2]string
	routes                    [2]mediaRoute
	selected, status, problem string
	frame                     []byte
	picture                   ui.ImageSource
	cancel                    context.CancelFunc
}

const (
	documentMode = iota
	agendaMode
	imageMode
	videoMode
	directorMode
	libraryMode
)

func (m *Model) openCreative(text string) {
	m.director.transfer = canvasTransfer{}
	d := &m.creative
	m.commandOpen, m.projectMenuOpen = false, false
	d.open, d.unread, d.clear = true, false, false
	d.canvasFocus = false
	d.deleting, d.sending = "", ""
	d.limit = 16
	m.library = libraryState{}
	if text != "" {
		if d.cancel == nil {
			d.status, d.problem = "", ""
		}
		if d.text != "" && d.text != text {
			d.incoming = text
		} else {
			d.text = text
			d.incoming = ""
		}
		d.mode = documentMode
	}
	m.loadOutputs()
	m.loadDirector()
	m.director.reviewing = false
	m.director.armed = ""
	m.director.member = m.selectedID
	if m.page == pageResearch && m.research.current != nil {
		m.director.member = m.research.current.member
	}
}

func (m *Model) outputRoot(create bool) (*os.Root, error) {
	if m.appearancePath == "" || !filepath.IsAbs(m.appearancePath) {
		return nil, workflow.ErrStore
	}
	return m.privateRoot("outputs", create)
}

func (m *Model) loadOutputs() {
	d := &m.creative
	d.files = nil
	dir, err := m.outputRoot(false)
	if err == nil {
		defer dir.Close()
		d.files, err = workflow.Recent(dir)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		d.problem = "保存失败，请检查目录权限"
	}
}

func (m *Model) reviewBrief(c *ui.Context, r *core.Review) string {
	var b strings.Builder
	t := func(s string) string { return locale.T(c, s) }
	fmt.Fprintf(&b, "# %s · %s\n\n", m.currentProjectName(), t("交接报告"))
	if task := m.session.Task(); task != nil {
		b.WriteString(task.Description + "\n\n")
	}
	status := map[core.TestStatus]string{core.TestPassed: "通过", core.TestFailed: "失败", core.TestRunning: "执行中"}[r.TestStatus]
	if status == "" {
		status = "未运行"
	}
	fmt.Fprintf(&b, "## %s · %s\n\n", t("测试"), t(status))
	fmt.Fprintf(&b, "## %s (%d)\n\n", t("文件变更"), len(r.Files))
	for _, file := range r.Files {
		fmt.Fprintf(&b, "- `%s`\n", file)
	}
	fmt.Fprintf(&b, "\n## %s\n\n", t("独立复核"))
	report := m.currentInspection()
	if report == nil {
		b.WriteString(t("未验证"))
	} else {
		fmt.Fprintf(&b, "%d / %d\n", report.Covered, report.Total)
		if report.Partial || report.Running || report.Error != "" {
			b.WriteString(t("未完成") + "\n")
		}
		for _, f := range report.Findings {
			fmt.Fprintf(&b, "- [ ] %s · %s:%d · %s\n", f.Severity, f.File, f.Line, f.Reason)
		}
	}
	return scrub(b.String())
}

func (m *Model) saveOutput() {
	d := &m.creative
	if d.cancel != nil || strings.TrimSpace(d.text) == "" || len(d.text) > workflow.MaxText {
		return
	}
	data, ext := []byte(d.text), ".md"
	switch d.mode {
	case agendaMode:
		events, line := workflow.Agenda(d.text)
		if line != 0 {
			return
		}
		data, ext = workflow.Calendar(events, time.Now()), ".ics"
	case documentMode:
	default:
		return
	}
	dir, err := m.outputRoot(true)
	if err == nil {
		defer dir.Close()
		d.selected, err = workflow.Save(dir, ext, data)
	}
	d.problem, d.status = "", ""
	if err != nil {
		d.problem = "保存失败，请检查目录权限"
		return
	}
	d.status = "已保存到本机"
	m.loadOutputs()
}

// Only one mutating media operation at a time. Polling can be detached;
// stopping the wait does not interrupt other work in ComfyUI's queue.
func (m *Model) startCreative(label string, run func(context.Context) (func(), error)) {
	d := &m.creative
	if d.cancel != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	d.status, d.problem, d.cancel = label, "", cancel
	go func() {
		defer cancel()
		apply, err := run(ctx)
		m.mu.Lock()
		d.cancel, d.status = nil, ""
		if apply != nil {
			apply()
		}
		if err != nil {
			switch {
			case ctx.Err() != nil:
				d.problem = "已停止"
			case errors.Is(err, workflow.ErrLocal):
				d.problem = "无法连接本机 ComfyUI"
			case errors.Is(err, workflow.ErrStore):
				d.problem = "保存失败，请检查目录权限"
			case errors.Is(err, workflow.ErrEditor):
				d.problem = "请检查 FFmpeg 和 FFprobe"
			case errors.Is(err, workflow.ErrOutput):
				d.problem = "无效的媒体文件"
			default:
				d.problem = "生成失败，请检查模型与节点"
			}
		}
		d.unread = !d.open
		m.mu.Unlock()
		m.poke()
	}()
}

func (m *Model) discoverMedia() {
	m.startCreative("正在连接…", func(ctx context.Context) (func(), error) {
		lib, err := workflow.Local().Library(ctx)
		return func() { m.creative.installMediaLibrary(lib, err) }, err
	})
}

func (m *Model) pickFrame() {
	m.startCreative("选择文件", func(ctx context.Context) (func(), error) {
		b, err := pickPNG()
		if err != nil || len(b) == 0 {
			return nil, err
		}
		return m.frameUpdate(b)
	})
}
func pickPNG() ([]byte, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "PNG", Filters: []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}}})
	if err != nil {
		return nil, workflow.ErrOutput
	}
	if len(paths) == 0 {
		return nil, nil
	}
	info, err := os.Lstat(paths[0])
	if err != nil || !info.Mode().IsRegular() || info.Size() > workflow.MaxPNG {
		return nil, workflow.ErrOutput
	}
	f, err := os.Open(paths[0])
	if err != nil {
		return nil, workflow.ErrOutput
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, workflow.MaxPNG+1))
	if err != nil {
		return nil, workflow.ErrOutput
	}
	return b, nil
}

func (m *Model) frameUpdate(data []byte) (func(), error) {
	b, err := workflow.Frame(data)
	if err != nil {
		return nil, err
	}
	return m.previewFrame(b, true)
}

func (m *Model) previewFrame(b []byte, switchMode bool) (func(), error) {
	img, err := ui.DecodeBitmap(b)
	if err != nil {
		return nil, workflow.ErrOutput
	}
	return func() {
		d := &m.creative
		d.frame, d.picture = b, img
		if switchMode {
			d.mode = videoMode
		}
	}, nil
}

func (m *Model) renderMedia(ticket string) {
	d := &m.creative
	if d.cancel != nil {
		return
	}
	if m.mediaOccupied() {
		d.problem = "请检查工作流"
		return
	}
	var prompt, model string
	var frame []byte
	if ticket == "" {
		if m.director.GPUHold {
			d.problem = "队列已暂停"
			return
		}
		if d.mode != imageMode && d.mode != videoMode {
			return
		}
		model = d.mediaModel(workflow.ModelsFor(d.models, d.mode == videoMode))
		if model == "" {
			d.problem = "请选择兼容的模型"
			return
		}
		if d.mode == imageMode {
			prompt = d.text
			if strings.TrimSpace(prompt) == "" || len(prompt) > 8192 {
				return
			}
		} else {
			frame = d.frame
			if len(frame) == 0 {
				return
			}
		}
	}
	dir, err := m.outputRoot(true)
	if err != nil {
		d.problem = "保存失败，请检查目录权限"
		return
	}
	m.startCreative("执行中", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		engine := workflow.Local()
		if ticket == "" {
			// Revalidate the exact reviewed file before uploading any input.
			lib, err := engine.Library(ctx)
			if err != nil || !slices.Contains(workflow.ModelsFor(lib.Models, frame != nil), model) {
				return func() {
					d.installMediaLibrary(lib, err)
					if err == nil {
						d.problem = "请选择兼容的模型"
					}
				}, err
			}
			job, err := engine.Submit(ctx, model, prompt, frame)
			if err != nil {
				return nil, err
			}
			ticket, err = workflow.Remember(dir, job)
			if err != nil {
				return nil, err
			}
		}
		m.mu.Lock()
		d.selected, d.status = ticket, "等待 ComfyUI"
		m.loadOutputs()
		m.mu.Unlock()
		m.poke()
		name, err := engine.Collect(ctx, dir, ticket)
		if err != nil {
			return nil, err
		}
		var preview func()
		if filepath.Ext(name) == ".png" {
			data, readErr := workflow.Read(dir, name)
			if readErr != nil {
				return nil, readErr
			}
			preview, err = m.previewFrame(data, false)
			if err != nil {
				return nil, err
			}
		}
		return func() {
			if preview != nil {
				preview()
			}
			d.selected, d.status = name, "已保存到本机"
			m.loadOutputs()
		}, err
	})
}

func (m *Model) useOutput(name string) {
	d := &m.creative
	if d.cancel != nil {
		return
	}
	if filepath.Ext(name) == ".job" {
		m.renderMedia(name)
		return
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		d.problem = "保存失败，请检查目录权限"
		return
	}
	m.startCreative("交付物", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		data, err := workflow.Read(dir, name)
		if err != nil {
			return nil, err
		}
		switch filepath.Ext(name) {
		case ".png":
			return m.frameUpdate(data)
		case ".md":
			return func() { m.openCreative(string(data)) }, nil
		}
		return nil, workflow.ErrOutput
	})
}

// Use a native destination picker and export only recognized artifacts.
// Never open arbitrary files or overwrite an existing project file.
func (m *Model) exportOutput(name string) {
	d := &m.creative
	if d.cancel != nil || filepath.Ext(name) == ".job" {
		return
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		d.problem = "保存失败，请检查目录权限"
		return
	}
	m.startCreative("另存为", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: name})
		if err != nil {
			return nil, workflow.ErrStore
		}
		if path == "" {
			return nil, nil
		}
		ext := filepath.Ext(name)
		if !strings.HasSuffix(strings.ToLower(path), ext) {
			path += ext
		}
		data, err := workflow.Read(dir, name)
		if err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, workflow.ErrStore
		}
		_, err = f.Write(data)
		if closed := f.Close(); err != nil || closed != nil {
			os.Remove(path)
			return nil, workflow.ErrStore
		}
		return func() { d.status = "已保存到本机" }, nil
	})
}

func (m *Model) removeOutput(name string) {
	d := &m.creative
	if d.cancel != nil || d.deleting != name {
		return
	}
	d.deleting, d.status, d.problem = "", "", ""
	dir, err := m.outputRoot(false)
	if err == nil {
		defer dir.Close()
		err = workflow.Remove(dir, name)
	}
	if err != nil {
		d.problem = "无法移除本机记录"
	} else {
		delete(m.previews.images, name)
		m.previews.order = slices.DeleteFunc(m.previews.order, func(n string) bool { return n == name })
		if m.previews.active == name {
			m.previews.active = ""
		}
		m.forgetOutput(name)
	}
	m.loadOutputs()
}

func (m *Model) previewNode(n workflow.Step) {
	d := &m.director
	if d.previewName == n.Output {
		d.previewName, d.preview = "", nil
		return
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		m.creative.problem = "无效的媒体文件"
		return
	}
	d.previewName, d.preview = n.Output, nil
	m.startCreative("预览", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		data, err := workflow.Preview(ctx, dir, n)
		if err != nil {
			return func() { d.previewName = "" }, err
		}
		img, err := ui.DecodeBitmap(data)
		return func() {
			if d.previewName == n.Output && m.creative.open && ctx.Err() == nil {
				d.preview = img
			} else {
				d.previewName = ""
			}
		}, err
	})
}
