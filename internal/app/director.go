package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/redact"
	"woody/internal/workflow"
)

type personalDirector struct {
	monitor               assets.CutMonitor
	trial                 workflow.TrialChoice
	judges                map[string]judgeGrant
	sound                 assets.SoundSession
	repair                creativeReview
	posters               desktopPosters
	resumeTokens          map[string]string
	stopWait              string
	album                 assets.MaterialPanel
	albumStop             context.CancelFunc
	materials             materialCollection
	cloudLimit            *int
	shelf                 assets.Shelf
	cache                 workflow.CacheIndex
	cacheEpoch            uint64
	cacheLoaded, indexing bool
	transfer              canvasTransfer
	live                  *desktopLive
	workflow.Journal
	gpu                                  gpuQueue
	previewName                          string
	preview                              ui.ImageSource
	approved                             workflow.Routine
	reviewScope                          runScope
	member, recipient, title             string
	owner                                *link.Device
	showMemory                           bool
	proposal                             workflow.Proposal
	loaded, blocked, planning, reviewing bool
	cuttingRoom
	trigger, when, problem, focus, armed, source string
	timer                                        *time.Timer
	active                                       string
	cancel                                       context.CancelFunc
}

func (m *Model) directorRoot() (*os.Root, error) {
	if !filepath.IsAbs(m.appearancePath) {
		return nil, workflow.ErrStore
	}
	return m.privateRoot("personal", true)
}

func (m *Model) loadDirector() {
	d := &m.director
	if d.loaded {
		return
	}
	d.loaded = true
	m.loadNodeCache()
	d.trigger = "now"
	d.when = time.Now().Add(time.Hour).Format("2006-01-02 15:04")
	root, err := m.directorRoot()
	if err == nil {
		defer root.Close()
		d.Journal, err = workflow.LoadJournal(root)
	}
	if err != nil {
		d.blocked = true
		d.problem = "保存失败，请检查目录权限"
		return
	}
	for i := range d.Tasks {
		r := &d.Tasks[i]
		if r.State != workflow.Running {
			continue
		}
		// A persisted receipt authorizes polling only. No receipt means the
		// user must reconcile the last attempt before starting another one.
		next := r.Cursor()
		switch {
		case next == len(r.Steps) && r.Trigger == "device":
			r.State = workflow.Waiting
		case next == len(r.Steps):
			r.Finish(time.Now())
		case r.HasUnconfirmed():
			r.State = workflow.Uncertain
		case r.Steps[next].Pending != nil:
			r.State = workflow.Waiting
			r.Due = time.Now()
		default:
			r.State = workflow.Uncertain
		}
		if r.State == workflow.Uncertain {
			r.Diagnose(context.Canceled)
		}
	}
	m.indexLegacyRuns()
	m.wakeDirector()
}

func (m *Model) saveDirector() bool {
	d := &m.director
	if !d.loaded || d.blocked {
		return false
	}
	root, err := m.directorRoot()
	if err == nil {
		defer root.Close()
		err = d.Journal.Save(root)
	}
	if err != nil {
		d.problem = "保存失败，请检查目录权限"
		return false
	}
	return true
}
func (d *personalDirector) index(id string) int {
	return slices.IndexFunc(d.Tasks, func(r workflow.Routine) bool { return r.ID == id })
}

func (m *Model) stopDirector() {
	m.director.sound.Stop()
	m.director.posters.reset()
	if m.cloud.cancel != nil {
		m.cloud.cancel()
	}
	m.cloud.key = ""
	m.leaveLiveView(time.Now())
	d := &m.director
	d.repair.stop()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if d.cancel != nil {
		d.cancel()
	}
	if m.creative.cancel != nil {
		m.creative.cancel()
	}
}

// One timer per profile, no per-card polling or frame clock. The short
// ceiling also picks up wall-clock changes and laptop wakeups.
func (m *Model) wakeDirector() {
	d := &m.director
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if !d.loaded || d.blocked || d.indexing || m.resident.shuttingDown || d.active != "" {
		return
	}
	index := -1
	now := time.Now()
	for i, r := range d.Tasks {
		if d.GPUHold && gpuRoutine(r) {
			continue
		}
		if r.Trigger == "device" && m.deviceFor(r) == nil {
			continue
		}
		if r.State != workflow.Waiting || r.Due.IsZero() {
			continue
		}
		if r.ID == d.NextGPU && !r.Due.After(now) && gpuRoutine(r) {
			index = i
			break
		}
		if index < 0 || r.Due.Before(d.Tasks[index].Due) {
			index = i
		}
	}
	if index < 0 {
		return
	}
	delay := time.Until(d.Tasks[index].Due)
	if delay <= 0 {
		if !m.mediaOccupied() {
			m.startRoutine(index)
			return
		}
		delay = 3 * time.Second
	}
	var timer *time.Timer
	timer = time.AfterFunc(min(delay, time.Minute), func() {
		m.mu.Lock()
		if d.timer == timer {
			m.wakeDirector()
		}
		m.mu.Unlock()
		m.poke()
	})
	d.timer = timer
}

func (m *Model) mediaOccupied() bool {
	if m.creative.cancel != nil || m.director.active != "" {
		return true
	}
	for _, s := range m.sharing.studios {
		if s.cancel != nil {
			return true
		}
	}
	return false
}
func cloneRoutine(r workflow.Routine) workflow.Routine { r.Steps = slices.Clone(r.Steps); return r }

func (m *Model) startRoutine(index int) {
	d := &m.director
	current := &d.Tasks[index]
	if current.CloudApproved && !m.cloud.client.Ready(*current) {
		current.State = workflow.Paused
		current.Incident = workflow.Incident{}
		current.Diagnose(workflow.ErrCloudAuth)
		d.problem = "请检查云端授权"
		m.saveDirector()
		m.wakeDirector()
		m.poke()
		return
	}
	before := cloneRoutine(*current)
	priority := d.NextGPU
	if priority == current.ID {
		d.NextGPU = ""
	}
	delete(d.resumeTokens, current.ID)
	current.Begin()
	dir, err := m.outputRoot(true)
	if err != nil || !m.saveDirector() {
		if dir != nil {
			dir.Close()
		}
		d.NextGPU = priority
		*current = before
		current.State = workflow.Paused
		current.Incident = workflow.Incident{}
		current.Diagnose(workflow.ErrStore)
		d.problem = "保存失败，请检查目录权限"
		m.wakeDirector()
		return
	}
	r := cloneRoutine(*current)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Hour)
	owner := m.deviceFor(r)
	ctx = m.trackContext(ctx, owner)
	ctx = m.trialContext(ctx, r.ID)
	d.gpu.meters = nodeMeters{}
	if owner != nil {
		d.stopWait = rand.Text()
	}
	d.active, d.cancel, d.owner = r.ID, cancel, owner
	cache := m.canvasCache(r)
	cloud := m.cloud.client
	go func() {
		defer cancel()
		defer dir.Close()
		engine := workflow.Local().WithCloud(cloud).Track(func(p workflow.Progress) { m.updateGPU(r.ID, p) })
		err := workflow.RunCached(ctx, dir, &r, engine, cache, func(progress workflow.Routine) error {
			m.mu.Lock()
			i := d.index(r.ID)
			if i < 0 {
				m.mu.Unlock()
				return workflow.ErrStore
			}
			if d.gpu.job != "" && !slices.ContainsFunc(progress.Steps, func(s workflow.Step) bool { return s.Pending != nil && s.Pending.ID == d.gpu.job }) {
				d.gpu.clearProgress()
			}
			d.Tasks[i] = cloneRoutine(progress)
			ok := m.saveDirector()
			m.mu.Unlock()
			m.poke()
			if !ok {
				return workflow.ErrStore
			}
			return nil
		})
		if err == nil {
			r.InspectFinal(ctx, dir)
		}
		// Verify outputs on the worker. Neither rendering nor media hashing
		// should run under the UI lock. Publish only after durable completion.
		var delta workflow.CacheIndex
		indexed := false
		if err == nil && r.CacheOwner != "" {
			completed := r
			completed.State = workflow.Finished
			indexed = delta.Record(dir, completed)
		}
		var results []studioContent
		if err == nil && owner != nil {
			results, err = collectDelivery(dir, r)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		d.active, d.cancel, d.owner = "", nil, nil
		d.gpu.meters = nodeMeters{}
		d.stopWait = ""
		d.gpu.clearProgress()
		if m.resident.shuttingDown {
			return
		}
		i := d.index(r.ID)
		if i < 0 {
			return
		}
		if err == nil && owner != nil {
			if ctx.Err() != nil || owner != m.deviceFor(r) {
				err = context.Canceled
			} else {
				err = m.deliverRoutine(owner, r, results)
			}
		}
		state := "personal"
		if err == nil {
			r.Finish(time.Now())
		} else {
			state = "personal-failed"
			r.Diagnose(err)
			r.State = workflow.Failed
			if r.CloudApproved {
				switch {
				case errors.Is(err, workflow.ErrCloudAuth):
					d.problem = "请检查云端授权"
				case errors.Is(err, workflow.ErrCloudQuota):
					d.problem = "请检查云端额度或限流"
				case errors.Is(err, workflow.ErrCloudTools):
					d.problem = "请在服务商处核对生成结果"
				case errors.Is(err, workflow.ErrCloud), errors.Is(err, workflow.ErrOutput):
					d.problem = "请在服务商处核对生成结果"
				}
			}
			if errors.Is(err, workflow.ErrEditor) {
				d.problem = "请检查 FFmpeg"
			}
			if ctx.Err() != nil {
				r.State = workflow.Paused
			}
			if j := r.Cursor(); r.HasUnconfirmed() || j < len(r.Steps) && r.Steps[j].Pending == nil && (r.Steps[j].Tool == "shot" || r.Steps[j].Tool == "video") {
				r.State = workflow.Uncertain
			}
			// Stopping a wait with a receipt is an intentional pause. Keep
			// the ordinary resume action and avoid reporting a render fault.
			if j := r.Cursor(); ctx.Err() == context.Canceled && r.State == workflow.Paused && j < len(r.Steps) && r.Steps[j].Pending != nil && r.Incident.Findings[1].Code == "" {
				r.Incident = workflow.Incident{}
			}
			if errors.Is(err, workflow.ErrBudget) {
				r.State = workflow.Paused
				d.problem = "调用上限不足，请重新预览"
			}
		}
		d.Tasks[i] = r
		cacheChanged := d.cache.RetireInvalid(r)
		if !m.saveDirector() {
			state = "personal-failed"
			d.Tasks[i].State = workflow.Paused
			d.Tasks[i].Diagnose(workflow.ErrStore)
		} else if indexed && r.State == workflow.Finished {
			cacheChanged = d.cache.Merge(delta) || cacheChanged
		}
		if cacheChanged {
			m.saveNodeCache()
		}
		m.loadOutputs()
		m.creative.unread = !m.creative.open
		// Never broadcast personal activity to the project or paired devices.
		if notify := m.resident.notify; m.resident.notifications && notify != nil {
			go func() { _ = notify(link.Alert{ID: "personal-" + r.ID, State: state, When: time.Now()}) }()
		}
		m.wakeDirector()
		m.poke()
	}()
}

func (m *Model) OpenNotification(id string) {
	if !strings.HasPrefix(id, "personal-") {
		m.ShowAlerts()
		return
	}
	m.mu.Lock()
	if len(m.permissions) == 0 {
		m.openCreative("")
		m.creative.mode = directorMode
		m.director.focus = strings.TrimPrefix(id, "personal-")
	}
	m.mu.Unlock()
	m.poke()
}

func (m *Model) reviewTrigger() {
	d := &m.director
	if !d.loaded || m.repoPath == "" || m.resident.shuttingDown {
		return
	}
	rev := m.session.Review()
	if rev == nil || rev.Stale {
		return
	}
	for i := range d.Tasks {
		r := &d.Tasks[i]
		if r.Trigger != "review" || r.State != workflow.Waiting || !r.Due.IsZero() || r.Project != m.repoPath {
			continue
		}
		// Append evidence only to a local document. Neither logs nor diffs nor
		// the user's private draft ever enter the review notification.
		before := cloneRoutine(*r)
		var b strings.Builder
		fmt.Fprintf(&b, "\n\n## %s · %s\n\nTests: %s\n", m.currentProjectName(), time.Now().Format("2006-01-02 15:04"), rev.TestStatus)
		for _, file := range rev.Files {
			if b.Len() > 12000 {
				b.WriteString("- …\n")
				break
			}
			fmt.Fprintf(&b, "- `%s`\n", file)
		}
		r.Steps[0].Text += scrub(b.String())
		r.Due = time.Now()
		if !m.saveDirector() {
			*r = before
		}
	}
	m.wakeDirector()
}

func (m *Model) compileRoutine(now time.Time) (workflow.Routine, error) {
	return m.compileScoped(now, &runScope{})
}

func (m *Model) compileScoped(now time.Time, scope *runScope) (workflow.Routine, error) {
	d, models := &m.director, m.canvasModels(m.creative.models)
	r, err := m.compileSteps(scope)
	if err != nil {
		return r, err
	}
	if !m.audioReady(r) || !m.readyGuides(r, scope) || !m.cloud.client.Ready(r) {
		return r, workflow.ErrPlan
	}
	if r.Image != "" && !slices.Contains(models, r.Image) {
		return r, workflow.ErrPlan
	}
	for _, step := range r.Steps {
		if step.Tool == "video" && !slices.Contains(models, step.Model) {
			return r, workflow.ErrPlan
		}
	}
	r.Created, r.Trigger, r.State = now, d.trigger, workflow.Waiting
	switch d.trigger {
	case "now":
		r.Due = now
	case "once", "daily":
		due, err := time.ParseInLocation("2006-01-02 15:04", d.when, now.Location())
		if err != nil || !due.After(now) || due.Format("2006-01-02 15:04") != d.when {
			return r, workflow.ErrPlan
		}
		if d.trigger == "daily" && slices.ContainsFunc(r.Steps, func(n workflow.Step) bool { return n.Tool != "md" }) {
			return r, workflow.ErrPlan
		}
		r.Due = due
	case "device":
		r.Recipient, r.Project = d.recipient, m.repoPath
		device := m.deviceFor(r)
		if device == nil || len(r.Steps) > studioLimit {
			return r, workflow.ErrPlan
		}
		r.Label = deviceLabel(device)
		r.Title = strings.TrimSpace(d.title)
		if len(r.Title) > 120 || strings.ContainsAny(r.Title, "\r\n\x00") || scrub(r.Title) != r.Title {
			return r, workflow.ErrPlan
		}
	case "review":
		if m.repoPath == "" || m.opening || len(r.Steps) != 1 || r.Steps[0].Tool != "md" || len(r.Steps[0].Text) > 30000 {
			return r, workflow.ErrPlan
		}
		r.Project = m.repoPath
	default:
		return r, workflow.ErrPlan
	}
	filter := redact.Environment()
	for _, step := range r.Steps {
		if filter.String(step.Text) != step.Text {
			return r, workflow.ErrPlan
		}
	}
	m.bindDesktopCache(&r, scope)
	return r, nil
}
func (m *Model) admitRoutine() {
	d := &m.director
	if !d.reviewing || d.blocked || len(d.Tasks) >= 24 {
		return
	}
	var scope runScope
	r, err := m.compileScoped(time.Now(), &scope)
	if err != nil {
		d.problem = "请检查工作流"
		return
	}
	r.Created = d.approved.Created
	if r.Trigger == "now" {
		r.Due = d.approved.Due
	}
	if scope.node != d.reviewScope.node || scope.node != 0 && scope != d.reviewScope || !reflect.DeepEqual(r, d.approved) || !m.liveApprovalReady() {
		d.problem = "任务或权限已变化，请刷新后重新核对"
		d.reviewing = false
		return
	}
	r.ID = rand.Text()
	grant, problem := m.prepareTrial(&r, d.trial, d.member)
	if problem != nil {
		d.problem = "任务或权限已变化，请刷新后重新核对"
		d.reviewing = false
		return
	}
	if l := d.live; l != nil {
		if err := m.markPartialSubmitted(l.room, l.version, scope.node, true); err != nil {
			d.problem = "任务或权限已变化，请刷新后重新核对"
			d.reviewing = false
			return
		}
	}
	_, cloudCount, _ := r.CloudNodes()
	r.CloudApproved = cloudCount > 0
	if d.cloudLimit != nil && cloudCount > 0 {
		r.Budget = workflow.CloudBudget{Enabled: true, Limit: *d.cloudLimit}
	}
	d.Tasks = append([]workflow.Routine{r}, d.Tasks...)
	if !m.saveDirector() {
		d.Tasks = d.Tasks[1:]
		if l := d.live; l != nil {
			_ = m.markPartialSubmitted(l.room, l.version, scope.node, false)
		}
		return
	}
	d.rememberJudge(r.ID, grant)
	d.title, d.recipient = "", ""
	d.approved = workflow.Routine{}
	d.focus, d.problem, d.reviewing = r.ID, "", false
	if d.live == nil && scope.node == 0 {
		d.proposal = workflow.Proposal{}
		d.cuttingRoom = cuttingRoom{}
	}
	d.trigger = "now"
	m.wakeDirector()
}

func (m *Model) planWorkflow() {
	d := &m.director
	s, ok := m.readSpeaker(d.member)
	text := strings.TrimSpace(m.creative.text)
	if d.live != nil || m.creative.cancel != nil || d.planning || d.nodeCount() != 0 || !ok || s.cli == "fake" || len(text) > 18000 || text == "" || scrub(text) != text {
		return
	}
	d.planning, d.problem = true, ""
	models := m.canvasModels(m.creative.models)
	m.startCreative("执行中", func(ctx context.Context) (func(), error) {
		graph, err := planStory(ctx, s, text, models)
		return func() {
			d.planning = false
			if err != nil || ctx.Err() != nil || d.live != nil || d.nodeCount() != 0 || strings.TrimSpace(m.creative.text) != text {
				d.problem = "请检查工作流"
				return
			}
			m.restoreCanvas(graph, nil)
			d.source = text
		}, nil
	})
}
