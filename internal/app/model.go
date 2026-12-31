// Package app hosts read-only cross-project conversations alongside the
// single-repository task machine in internal/core.
package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/discover"
	"woody/internal/extensions/mux"
	"woody/internal/fakeagent"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/modelopts"
	"woody/internal/perf"
	"woody/internal/provider"
	"woody/internal/redact"
	"woody/internal/runner"
	"woody/internal/team"
	"woody/internal/workspace"
)

// page is which surface the window shows. The task machine is independent of
// it: a run keeps going while the provider page is open.
type page int

// demoShot asks the view to present one fixed state for a screenshot,
// instead of the live session. Empty in normal use.
type demoShot string

const (
	demoNone     demoShot = ""
	demoDM       demoShot = "dm"
	demoReview   demoShot = "review"
	demoConflict demoShot = "conflict"
	demoProvider demoShot = "provider"
	demoBoard    demoShot = "board"
	demoDelivery demoShot = "delivery"
	demoStream   demoShot = "stream"
	demoIcons    demoShot = "icons"
	demoEmptyWG  demoShot = "emptywg"
	demoNewGroup demoShot = "newgroup"
	demoSwitcher demoShot = "switcher"
)

const (
	pageThread page = iota
	pageBoard
	pageDelivery
	pageProvider
	pageResearch
	pageOverview
)

// pageDM remains the name the existing flow uses for the conversation page.
const pageDM = pageThread

var modalities = []string{"LLM", "VLM", "Omni", "生图", "生视频"}

// modelRow is one model of the catalog, flattened so the settings list can
// virtualize it.
type modelRow struct {
	ProviderID   string
	ProviderName string
	ModelID      string
	ModelName    string
}

// promptRun is one side of the prompt comparison.
type promptRun struct {
	Text     string
	Marker   bool
	Millis   int64
	Error    string
	Running  bool
	Endpoint string
}

// Model is everything the view reads. Mutations happen on the UI goroutine
// except where a method says otherwise.
type Model struct {
	sandbox           *arenaSession
	arenaOpen         bool
	arenaPanel        assets.ArenaPanel
	practice          *projectRuntime
	prefs             settingsPanel
	habits            assets.Habits
	meter             *runMeter
	resident          resident
	plugins           []mux.Plugin
	badPlugins        []string
	github, gitWriter *pullPanel
	permissions       []*permissionPrompt
	typePicker        assets.TypePicker
	sharing           hostPanel
	layout            workLayout
	research          researchSpace
	computer          computerSession
	creative          creativeSpace
	cloud             cloudPanel
	previews          mediaPreviews
	library           libraryState
	director          personalDirector
	briefs            map[string]*projectBrief
	roomsState
	messageTools
	gatewayEditor
	cooperation
	toolsState
	reviewTools
	nextReviewProbe                            time.Time
	probingReview                              bool
	inspection, lastReport                     *inspectionRun
	cycle                                      *repairCycle
	timelineRow                                string
	checking                                   bool
	checkedSource, checkResult                 string
	checkOK                                    bool
	appearance                                 appearance
	appearancePath, appearanceErr, cachedScene string
	themeOpen                                  bool

	focusMode, focusDraft   bool
	compactCatalog          bool
	boardLayout             string
	boardQuery, boardDetail string
	boardOpenOnly           bool

	mu sync.Mutex

	session   *core.Session
	switching projectSwitch

	page                 page
	projectPage          page
	projectRepo          string
	settingsFromResearch bool

	// Workspace registry: projects, workgroups, and the recorded task lines.
	ws               *workspace.Store
	projects         []workspace.Project
	workgroups       []workspace.Workgroup
	center           workCenter
	taskRecords      []workspace.TaskRecord
	currentProjectID string
	// currentWorkgroupID is the group in view. Empty means direct-to-member.
	currentWorkgroupID string
	dispatchWorkgroup  bool
	fixture            bool

	// Project/workgroup creation dialogs.
	projectMenuOpen     bool
	newProjectOpen      bool
	newProjectName      string
	newProjectKind      string
	newProjectRoot      string
	newProjectError     string
	newWorkgroupOpen    bool
	newWorkgroupName    string
	newWorkgroupMembers map[string]bool
	newWorkgroupError   string

	// Repo opening.
	repoPath  string
	repoError string
	opening   bool

	// The draft text, kept across states so a return to task-draft shows it.
	draft string

	// Agents.
	agents     []discover.Agent
	scanning   bool
	selectedID string
	authHint   string
	authDetail string

	// Provider agents Woody manages.
	store           *provider.Store
	own             []provider.ConfiguredAgent
	editingID       string
	editName        string
	editPersonality string
	editSpecialty   string
	editSkills      string
	editAvatarID    string
	editDisabled    bool
	editExecKind    string
	editExecCLI     string
	// avatarPickerOpen expands the 30-piece avatar grid; avatarPackFilter
	// narrows it to one Winkfold pack ("" = all packs).
	avatarPickerOpen bool
	avatarPackFilter string
	editPrompt       string
	promptPreview    bool
	previewMode      int
	editProvider     string
	editModel        string
	editRole         string
	editAccent       string
	editMods         map[string]bool
	route            map[string]string
	routeFocus       string
	saveNotice       string

	// Catalog.
	catalog       provider.Catalog
	codexModels   modelopts.Catalog
	localLimits   map[string]localProbe
	modelProfiles map[string]map[string]modelopts.Controls
	modelLimits   map[string]map[string]int
	catalogNote   string
	modelQuery    string
	providerPick  string
	models        []modelRow
	filtered      []modelRow
	modelState    ui.ListState

	// Prompt comparison.
	compareTask string
	compareOff  promptRun
	compareOn   promptRun

	// Review confirmation and the conflict gate.
	confirmKeep     bool
	confirmRevert   bool
	confirmDelete   bool
	conflictNote    string
	diffFile        string
	presentedReview bool

	// The long event list the progress view virtualizes.
	events []core.Event

	// stepSeen records the latest status per step id, in plan order.
	stepOrder []string
	stepState map[string]stepMark

	// perfClick is the start of the click-to-paint measurement, zero when idle.
	perfClick time.Time

	// demoLong fills the event list with many rows, for the scroll measurement.
	demoLong bool

	eventSource *core.Session
	eventOrigin time.Time
	stepTask    string
	stepPlan    []string
	stepCursor  int

	// eventState keeps the progress list's place and its measured row
	// heights between frames. A fresh one every frame makes the list estimate
	// every row at the theme default and build thousands before it can tell
	// how many fit.
	eventState ui.ListState

	// eventScroll is the progress list's offset, tracked so a frame that
	// scrolled it can be marked. eventScrollY is the offset last seen.
	eventScroll     ui.ScrollState
	eventScrollY    float32
	eventScrollSeen bool

	// demo presents a fixed state for screenshots.
	demo demoShot

	// forceDark, when forced, overrides the system appearance.
	forceDark bool
	forced    bool

	// density is the Spacing preset, compact unless the user picks another.
	density density

	// densityShot overrides the Spacing preset for one screenshot.
	densityShot *density

	// Theme is immutable once built and is refreshed whenever system preferences change.
	cachedTheme  *ui.Theme
	themePrefs   ui.Preferences
	themeDensity density
	themeDark    bool

	// commandOpen shows the command palette. It switches views; it does not run a task.
	commandOpen bool
	finder      commandSearch

	// interactiveDone guards the in-interface startup mark: the first frame
	// that built the open-repository control ends window.interactive, and
	// only the first.
	interactiveDone bool

	wantFrame func()
}

// stepMark is the latest word on one plan step.
type stepMark struct {
	Status  string
	Summary string
	At      time.Time
}

// NewModel starts in idle with the scripted agent, the cached catalog, and
// the provider store at path.
func NewModel(storePath string) *Model {
	m := &Model{
		session:             core.New(fakeagent.New()),
		stepState:           map[string]stepMark{},
		density:             densityCompact,
		editMods:            map[string]bool{"LLM": true},
		route:               map[string]string{},
		routeFocus:          "LLM",
		newProjectKind:      workspace.KindGitRepo,
		newWorkgroupMembers: map[string]bool{},
		selectedID:          "fake",
	}
	// Internal default keeps programmatic/test flows working; the fake agent
	// is not shown in the member list unless fixture mode is on.
	m.session.SetAgent(fakeagent.New(), core.AgentRef{
		Kind: core.AgentLocalInstalled, ID: "fake", Name: "scripted fake",
		RuntimeStatus: string(discover.Ready),
	})
	m.loadAppearance(filepath.Join(filepath.Dir(storePath), "appearance.json"))
	m.loadLayout()
	m.codexModels = modelopts.Codex()
	rd := redact.Environment()
	for key := range m.codexModels {
		if rd.String(key) != key {
			delete(m.codexModels, key)
		}
	}
	m.loadCatalog()
	if store, err := provider.Open(storePath); err == nil {
		m.store = store
		m.reloadOwn()
	}
	wsPath := os.Getenv("WOODY_WORKSPACE")
	if wsPath == "" {
		wsPath = filepath.Join(filepath.Dir(storePath), "workspace.json")
	}
	if ws, err := workspace.Open(wsPath); err == nil {
		m.ws = ws
		m.reloadWorkspace()
	}
	if os.Getenv("WOODY_FIXTURE") == "1" {
		m.fixture = true
		m.seedFixtureIdentity()
	}
	return m
}

// SetFixture marks the window as a fixture/demo measurement run. Only fixture
// mode shows the scripted agent and fake workgroup members.
func (m *Model) SetFixture(v bool) {
	m.fixture = v
	if v {
		m.seedFixtureIdentity()
	}
}

func (m *Model) seedFixtureIdentity() {
	m.session.SetAgent(fakeagent.New(), core.AgentRef{
		Kind: core.AgentLocalInstalled, ID: "fake", Name: "scripted fake",
		RuntimeStatus: string(discover.Ready),
	})
	m.selectedID = "fake"
}

func (m *Model) reloadWorkspace() {
	if m.ws == nil {
		return
	}
	m.projects = m.ws.Projects()
	m.workgroups = nil
	m.taskRecords = nil
	if m.currentProjectID != "" {
		m.workgroups = m.ws.Workgroups(m.currentProjectID)
		m.taskRecords = m.ws.Tasks(m.currentProjectID)
		sort.SliceStable(m.taskRecords, func(i, j int) bool { return m.taskRecords[i].UpdatedAt > m.taskRecords[j].UpdatedAt })
	}
}

// OnFrame is called on the UI goroutine when background work changed state.
func (m *Model) OnFrame(fn func()) { m.wantFrame = fn }

func (m *Model) poke() {
	if m.wantFrame != nil {
		m.wantFrame()
	}
}

// DemoLong reports whether the progress list is padded for measurement.
func (m *Model) DemoLong() bool { return m.demoLong }

// SetDemoLong pads the event list. The measurement harness uses it.
func (m *Model) SetDemoLong(v bool) { m.demoLong = v }

// PumpDemo appends a progress event twenty times a second while a demo
// screen is up, so a measurement sees the frames a live run produces. It
// does nothing for a real session.
func (m *Model) PumpDemo() {
	if m.demo != demoStream {
		return
	}
	t := time.NewTicker(8 * time.Millisecond)
	defer t.Stop()
	n := len(m.events)
	for range t.C {
		m.mu.Lock()
		if m.demo == demoNone {
			m.mu.Unlock()
			return
		}
		n++
		m.events = append(m.events, core.Event{
			Name: "task.step_updated", Timestamp: time.Now(),
			Data: map[string]any{"step_id": fmt.Sprintf("step-%d", n), "status": "done"},
		})
		m.mu.Unlock()
		m.poke()
	}
}

// SetDemo presents a fixed screen. The screenshot harness uses it.
func (m *Model) SetDemo(name string) {
	switch demoShot(name) {
	case demoDM:
		m.demo = demoDM
		m.page = pageDM
	case demoReview:
		m.demo = demoReview
		m.page = pageDM
	case demoConflict:
		m.demo = demoConflict
		m.page = pageDM
	case demoProvider:
		m.demo = demoProvider
		m.page = pageProvider
	case demoBoard:
		m.demo = demoBoard
		m.page = pageBoard
		m.seedDemoAgents()
	case demoDelivery:
		m.demo = demoDelivery
		m.page = pageDelivery
		m.seedDemoAgents()
	case demoStream:
		m.demo = demoStream
		m.page = pageDM
	case demoIcons:
		m.demo = demoIcons
		m.page = pageDM
	case demoEmptyWG:
		m.demo = demoEmptyWG
		m.page = pageDM
	case demoNewGroup:
		m.demo = demoNewGroup
		m.page = pageDM
	case demoSwitcher:
		m.demo = demoSwitcher
		m.page = pageDM
	default:
		m.demo = demoNone
	}
}

// SetDark forces the appearance for a screenshot. Zero follows the system.
func (m *Model) SetDark(dark bool) { m.forceDark, m.forced = dark, true }

// SetDensity forces the Spacing preset, which a screenshot uses to show
// compact and comfortable side by side with the standard one.
func (m *Model) SetDensity(name string) {
	d := densityStandard
	switch name {
	case "compact":
		d = densityCompact
	case "comfortable":
		d = densityComfortable
	}
	m.densityShot = &d
}

// Density is the Spacing preset.
func (m *Model) Density() density { return m.density }

// CycleDensity steps compact, standard, comfortable. The header offers it.
func (m *Model) CycleDensity() {
	m.setDensity((m.density + 1) % 3)
}

func (m *Model) currentProject() (workspace.Project, bool) {
	for _, p := range m.projects {
		if p.ID == m.currentProjectID {
			return p, true
		}
	}
	return workspace.Project{}, false
}

func (m *Model) currentWorkgroup() (workspace.Workgroup, bool) {
	for _, w := range m.workgroups {
		if w.ID == m.currentWorkgroupID {
			return w, true
		}
	}
	return workspace.Workgroup{}, false
}

// activeWorkgroup is the workgroup the conversation is really scoped to.
// A workgroup whose member list is empty is not a dispatch target: the
// composer and the breadcrumb fall back to the personal member view
// instead of showing a stale group chip with nobody in it (Peter's
// empty-workgroup audit, P1-5).
func (m *Model) activeWorkgroup() (workspace.Workgroup, bool) {
	w, ok := m.currentWorkgroup()
	if !ok || len(w.MemberAgentIDs) == 0 {
		return workspace.Workgroup{}, false
	}
	return w, true
}

func (m *Model) SelectProject(id string) {
	if !m.canSwitchRepo() {
		return
	}
	for _, p := range m.projects {
		if p.ID != id {
			continue
		}
		m.projectMenuOpen = false
		if p.Kind != workspace.KindGitRepo {
			m.requestSwitch(projectSwitch{project: id})
		} else if p.RootPath != m.repoPath || m.repoError != "" {
			m.requestSwitch(projectSwitch{path: p.RootPath, project: id})
		}
		return
	}
}

func (m *Model) OpenProjectDialog() {
	m.newProjectOpen = true
	m.newProjectError = ""
	m.projectMenuOpen = false
}
func (m *Model) OpenWorkgroupDialog() {
	m.newWorkgroupOpen = true
	m.newWorkgroupError = ""
	m.newWorkgroupName = ""
	m.newWorkgroupMembers = map[string]bool{}
}

func (m *Model) CreateProject() {
	if m.ws == nil {
		m.newProjectError = "workspace store unavailable"
		return
	}
	p, err := m.ws.CreateProject(m.newProjectName, m.newProjectKind, m.newProjectRoot)
	if err != nil {
		m.newProjectError = err.Error()
		return
	}
	m.newProjectOpen = false
	m.newProjectName = ""
	m.newProjectRoot = ""
	m.newProjectError = ""
	m.SelectProject(p.ID)
}

func (m *Model) pickProjectRoot() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "选择项目目录", Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		m.mu.Lock()
		m.newProjectRoot = paths[0]
		if m.newProjectName == "" {
			m.newProjectName = filepath.Base(paths[0])
		}
		m.mu.Unlock()
		m.poke()
	}()
}

func (m *Model) CreateWorkgroup() {
	if m.ws == nil {
		m.newWorkgroupError = "workspace store unavailable"
		return
	}
	if m.currentProjectID == "" {
		m.newWorkgroupError = "请先选择一个项目"
		return
	}
	var members []string
	for id, on := range m.newWorkgroupMembers {
		if on {
			members = append(members, id)
		}
	}
	sort.Strings(members)
	w, err := m.ws.CreateWorkgroup(m.currentProjectID, m.newWorkgroupName, members)
	if err != nil {
		m.newWorkgroupError = err.Error()
		return
	}
	m.newWorkgroupOpen = false
	m.newWorkgroupName = ""
	m.newWorkgroupMembers = map[string]bool{}
	m.newWorkgroupError = ""
	m.inRoom = false
	m.currentWorkgroupID = w.ID
	m.dispatchWorkgroup = true
	m.reloadWorkspace()
}

func (m *Model) selectWorkgroup(id string) {
	m.currentWorkgroupID = id
	m.inRoom = id != ""
	m.dispatchWorkgroup = id != ""
}

func (m *Model) workgroupMembersLabel(c *ui.Context, w workspace.Workgroup) string {
	if len(w.MemberAgentIDs) == 0 {
		return locale.T(c, "成员：尚未选择")
	}
	names := make([]string, 0, len(w.MemberAgentIDs))
	for _, id := range w.MemberAgentIDs {
		names = append(names, m.agentDisplayName(id))
	}
	return locale.T(c, "成员：") + strings.Join(names, " · ")
}

func (m *Model) agentDisplayName(id string) string {
	if id == "fake" {
		return "scripted fake"
	}
	for _, a := range m.agents {
		if a.ID == id {
			return a.Name
		}
	}
	if strings.HasPrefix(id, "provider:") {
		id = strings.TrimPrefix(id, "provider:")
	}
	for _, a := range m.own {
		if a.ID == id {
			return a.Name()
		}
	}
	// A workgroup may still reference a member that was deleted; the label
	// says so instead of showing a bare generated id.
	if len(id) == 16 {
		return "已删除成员"
	}
	return id
}

func (m *Model) selectedAgentSource() string {
	if m.selectedID == "" || m.selectedID == "fake" {
		return "测试夹具"
	}
	if strings.HasPrefix(m.selectedID, "provider:") {
		for _, a := range m.own {
			if "provider:"+a.ID == m.selectedID {
				if a.ExecKind == "cli" {
					return "本机 CLI · " + a.ExecCLI
				}
				return "来源：" + a.ProviderID + "/" + a.ModelID
			}
		}
	}
	if a, ok := m.selectedDiscovered(); ok {
		v := a.Version
		if v == "" {
			v = "已安装"
		}
		return "本机 CLI · " + v
	}
	return "本机 CLI"
}

func (m *Model) dispatchTargetLabel(c *ui.Context) string {
	if w, ok := m.activeWorkgroup(); ok && m.dispatchWorkgroup {
		return fmt.Sprintf(locale.T(c, "整个工作组：%s (%d人)"), w.Name, len(w.MemberAgentIDs))
	}
	return locale.T(c, "成员：") + m.selectedTitle()
}

func (m *Model) assignmentForSubmit() (string, string, core.Assignee) {
	pid := m.currentProjectID
	wid := ""
	kind := core.AssigneeAgent
	id := m.selectedID
	if w, ok := m.activeWorkgroup(); ok && m.dispatchWorkgroup {
		wid = w.ID
		kind = core.AssigneeWorkgroup
		id = w.ID
	}
	return pid, wid, core.Assignee{Kind: kind, ID: id}
}

func (m *Model) recordTask(status core.State) {
	m.recordVerdict(status)
	if status == core.StateKept || status == core.StateReverted || status == core.StateTaskDraft {
		m.retireReview()
	}
	if m.ws == nil {
		return
	}
	task := m.session.Task()
	if task == nil || task.ID == "" {
		return
	}
	rec := workspace.TaskRecord{
		ID:           task.ID,
		ProjectID:    task.ProjectID,
		WorkgroupID:  task.WorkgroupID,
		AssigneeKind: string(task.Writer().Kind),
		AssigneeID:   task.Writer().ID,
		Description:  scrub(task.Description),
		Status:       string(status),
	}
	if status == core.StateReviewing {
		if !m.cycleActive() {
			rec.Status = m.reviewStatus()
		}
	}
	m.recordParts(&rec)
	m.scheduleContinuity()
	if err := m.ws.RecordTask(rec); err != nil {
		m.conflictNote = "任务历史写入失败 · " + err.Error()
		return
	}
	m.reloadWorkspace()
}

func (m *Model) projectTasks() []workspace.TaskRecord {
	// The persisted record is updated at phase boundaries. During a live run
	// use its current state without writing to disk on each frame.
	if task := m.session.Task(); task != nil && task.ID != "" && task.ProjectID == m.currentProjectID {
		st := m.sessionState()
		if st == core.StateReviewing {
			for i, t := range m.taskRecords {
				if t.ID == task.ID {
					status := m.reviewStatus()
					if t.Status == status {
						return m.taskRecords
					}
					rows := slices.Clone(m.taskRecords)
					rows[i].Status = status
					return rows
				}
			}
		}
		if st == core.StateRunning || st == core.StatePlanning {
			rows := append([]workspace.TaskRecord(nil), m.taskRecords...)
			for i, t := range rows {
				if t.ID == task.ID {
					rows[i].Status = string(st)
					if m.batch != nil {
						rows[i].Parts = m.parts
					}
					return rows
				}
			}
			return append([]workspace.TaskRecord{{ID: task.ID, ProjectID: task.ProjectID, WorkgroupID: task.WorkgroupID, AssigneeID: task.Writer().ID, AssigneeKind: string(task.Writer().Kind), Description: task.Description, Status: string(st)}}, rows...)
		}
	}
	return m.taskRecords
}

func (m *Model) loadCatalog() {
	path := os.Getenv("WOODY_CATALOG")
	if path == "" {
		path = filepath.Join("internal", "provider", "catalog.json")
	}
	cat, err := provider.LoadCatalog(path)
	if err != nil {
		m.catalog = provider.Builtin()
		m.catalogNote = "未找到缓存 · 显示离线模型示例"
	} else {
		m.catalog = cat
		m.catalogNote = fmt.Sprintf("缓存 %s · %s", cat.Source, cat.FetchedAt.Format("2006-01-02"))
	}
	m.rebuildModels()
}

func (m *Model) rebuildModels() {
	m.models = m.models[:0]
	ids := make([]string, 0, len(m.catalog.Providers))
	for id := range m.catalog.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		e := m.catalog.Providers[id]
		for _, model := range e.Models {
			m.models = append(m.models, modelRow{
				ProviderID: id, ProviderName: e.Name,
				ModelID: model.ID, ModelName: model.Name,
			})
		}
	}
	m.refilter()
}

func (m *Model) refilter() {
	q := strings.ToLower(strings.TrimSpace(m.modelQuery))
	m.filtered = m.filtered[:0]
	for _, row := range m.models {
		if m.providerPick != "" && row.ProviderID != m.providerPick {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(row.ProviderName+" "+row.ModelName+" "+row.ModelID), q) {
			continue
		}
		m.filtered = append(m.filtered, row)
	}
}

// FilteredModels is the catalog slice the settings list shows.
func (m *Model) FilteredModels() []modelRow { return m.filtered }

// ProviderIDs lists providers for the filter, catalog order.
func (m *Model) ProviderIDs() []string {
	ids := make([]string, 0, len(m.catalog.Providers))
	for id := range m.catalog.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (m *Model) reloadOwn() {
	if m.store == nil {
		return
	}
	list, err := m.store.List()
	if err != nil {
		return
	}
	m.own = list
	if m.editingID == "" && len(list) > 0 {
		m.loadEdit(list[0].ID)
	}
}

func (m *Model) loadEdit(id string) {
	m.avatarPickerOpen = false
	m.avatarPackFilter = ""
	for _, a := range m.own {
		if a.ID == id {
			m.route = map[string]string{}
			m.loadRoute(a)
			m.editingID = a.ID
			m.editName = a.Name()
			m.editPersonality = a.Personality
			m.editSpecialty = a.Specialty
			m.editSkills = strings.Join(a.Skills, ", ")
			m.editAvatarID = a.AvatarID
			m.editDisabled = a.Disabled
			m.editExecKind = a.ExecKind
			m.editExecCLI = a.ExecCLI
			m.editPrompt = a.SystemPrompt
			m.editProvider = a.ProviderID
			m.editModel = a.ModelID
			m.editRole = a.Role
			m.editAccent = a.AvatarAccent
			m.editMods = map[string]bool{}
			for _, mode := range a.Modalities {
				m.editMods[mode] = true
			}
			if m.route == nil {
				m.route = map[string]string{}
			}
			for mode, model := range a.ModelBindings {
				m.route[mode] = model
			}
			return
		}
	}
}

// snapshot copies what the view needs under the lock.
func (m *Model) refresh() {
	// A demo screen owns its event list; the pump appends to it, and reading
	// the session here would throw those rows away.
	if m.demo == demoNone {
		if m.eventSource != m.session {
			m.eventSource, m.events, m.stepCursor, m.stepState = m.session, nil, 0, nil
		}
		m.events = m.session.AppendEvents(m.events)
	} else {
		m.eventSource = nil
	}
	m.rebuildSteps()
	if m.perfClick.IsZero() {
		return
	}
	// The click landed before this frame; the frame that paints it ends it.
}

func (m *Model) rebuildSteps() {
	task := m.session.Task()
	if task == nil {
		m.stepState, m.stepOrder, m.stepPlan, m.stepTask, m.stepCursor = nil, nil, nil, "", 0
		return
	}
	// Only replay history if the task or its declared plan changed. A
	// revision can keep the task ID, so it is also an explicit boundary.
	reset := m.stepState == nil || m.stepTask != task.ID || !slices.Equal(m.stepPlan, task.Steps) || m.stepCursor > len(m.events)
	start := m.stepCursor
	if reset {
		start = 0
	}
	for i := len(m.events) - 1; i >= start; i-- {
		if name := m.events[i].Name; name == "task.started" || name == "task.revised" {
			reset, start = true, i+1
			break
		}
	}
	if reset {
		m.stepTask = task.ID
		m.stepPlan = slices.Clone(task.Steps)
		m.stepOrder = slices.Clone(task.Steps)
		m.stepState = make(map[string]stepMark, len(task.Steps))
		for _, id := range task.Steps {
			m.stepState[id] = stepMark{Status: "pending"}
		}
	}
	events := m.events[start:]
	m.stepCursor = len(m.events)
	for _, ev := range events {
		if ev.Name != "task.step_updated" || ev.Data["task_id"] != task.ID {
			continue
		}
		id, _ := ev.Data["step_id"].(string)
		status, _ := ev.Data["status"].(string)
		if _, ok := m.stepState[id]; !ok {
			m.stepOrder = append(m.stepOrder, id)
		}
		m.stepState[id] = stepMark{Status: status, At: ev.Timestamp}
	}
}

// ---- repo ---------------------------------------------------------------

func (m *Model) canSwitchRepo() bool {
	if m.cycleActive() {
		return false
	}
	st := m.sessionState()
	return !m.peerBusy() && m.gitWriter == nil && (m.github == nil || !m.github.writing) && m.waiting == nil && !m.opening && !m.session.ConflictGate() && (st == core.StateIdle || canCompose(st))
}

// Keep unsent text in the same project/member scope as the conversation.
func (m *Model) switchThread(repo, id string) {
	if repo == m.repoPath && id == m.selectedID {
		return
	}
	m.invalidateDelivery()
	m.sharing.chatPoint = assets.ReadingPoint{}
	changedProject := repo != m.repoPath
	if changedProject {
		m.projectRepo = ""
		m.stopSharing()
	}
	t := m.thread()
	t.draft = m.draft
	unassigned := repo == m.repoPath && !m.fixture && (m.selectedID == "" || m.selectedID == "fake")
	m.repoPath, m.selectedID = repo, id
	if changedProject {
		m.closeArena()
		m.openLearning()
		m.loadAlerts()
	}
	m.draft = m.thread().draft
	if unassigned && m.draft == "" {
		m.draft, t.draft = t.draft, ""
	}
	m.focusDraft = false
	m.saveControls = saveControls{}
	m.historyOpen = false
}

// OpenRepo opens path. A baseline that cannot be captured refuses it.
func (m *Model) OpenRepo(path string) {
	m.requestSwitch(projectSwitch{path: strings.TrimSpace(path)})
}

func (m *Model) openTarget(target projectSwitch) {
	if !m.canSwitchRepo() {
		return
	}
	path := target.path
	if path == "" {
		if target.project == "" || !m.pauseShare() {
			return
		}
		m.switchThread("", m.selectedID)
		m.currentProjectID = target.project
		m.inRoom, m.dispatchWorkgroup = false, false
		m.currentWorkgroupID, m.boardDetail, m.boardQuery = "", "", ""
		m.boardOpenOnly = false
		m.reloadWorkspace()
		m.page = pageDM
		m.restoreRecord(target)
		return
	}
	m.opening = true
	m.repoError = ""
	go func() {
		commit, err := core.PrepareRepo(path)
		m.mu.Lock()
		defer func() { m.mu.Unlock(); m.poke() }()
		m.opening = false
		transfer := target.transfer
		if err != nil {
			if m.repoPath == "" {
				m.page = pageDM
				m.repoError = err.Error()
			} else {
				m.switching = projectSwitch{open: true, problem: err.Error(), path: path}
			}
			return
		}
		if !m.canSwitchRepo() || m.resident.shuttingDown {
			return
		}
		if target.project != "" {
			pr, ok := m.researchProject(target.project)
			if !ok || pr.RootPath != path {
				return
			}
		}
		if path != m.repoPath && !m.pauseShare() {
			return
		}
		commit(m.session)
		m.inRoom = false
		next, _ := m.session.Repo()
		m.switchThread(next, m.selectedID)
		m.cooperation = cooperation{}
		m.toolError = ""
		m.loadVerification()
		m.currentWorkgroupID, m.dispatchWorkgroup = "", false
		m.conflictNote = ""
		m.boardDetail, m.boardQuery, m.boardOpenOnly = "", "", false
		if m.page != pageOverview && m.page != pageResearch {
			m.page = pageDM
		}
		m.focusMode = false
		m.currentProjectID = ""
		if m.ws != nil {
			for _, proj := range m.ws.Projects() {
				root, err := filepath.Abs(proj.RootPath)
				if err == nil && root == m.repoPath && proj.Kind == workspace.KindGitRepo {
					m.currentProjectID = proj.ID
					break
				}
			}
			if m.currentProjectID == "" {
				if proj, err := m.ws.CreateProject(filepath.Base(m.repoPath), workspace.KindGitRepo, m.repoPath); err == nil {
					m.currentProjectID = proj.ID
				} else {
					m.conflictNote = "无法登记任务历史 · " + err.Error()
				}
			}
			m.reloadWorkspace()
		}
		m.repoError = ""
		recipient := m.selectedID
		m.restorePool()
		m.restoreRecord(target)
		if transfer != nil {
			// Restoring a different last-active agent must not change the
			// recipient the user saw in the transfer dialog.
			if m.selectedID != recipient && m.canSwitchRepo() {
				m.SelectAgent(recipient)
			}
			m.finishTransfer(*transfer)
		}
	}()
}

// ---- agents -------------------------------------------------------------

// ScanAgents probes the local CLIs. installed_unverified stays selectable.
func (m *Model) ScanAgents() {
	if m.scanning {
		return
	}
	m.scanning = true
	go func() {
		found := discover.Discover(context.Background())
		m.mu.Lock()
		m.agents = found
		m.scanning = false
		if m.selectedID == "" || m.selectedID == "fake" && !m.fixture {
			// Newly discovered executables need explicit user selection.
			for _, a := range m.own {
				if a.Disabled {
					continue
				}
				m.switchThread(m.repoPath, "provider:"+a.ID)
				m.applySelection()
				m.restorePool()
				m.mu.Unlock()
				m.poke()
				return
			}
		}
		m.restorePool()
		m.mu.Unlock()
		m.poke()
	}()
}

// SelectAgent chooses who the next task goes to. A provider agent id is
// stored with a "provider:" prefix so the two lists never collide.
func (m *Model) SelectAgent(id string) {
	if !m.canSwitchRepo() {
		return
	}
	m.inRoom = false
	m.switchThread(m.repoPath, id)
	m.toolError = ""
	m.authHint = ""
	m.authDetail = ""
	m.applySelection()
}

func (m *Model) applySelection() {
	m.session.SetAgent(m.workerFor(m.selectedID))
}
func (m *Model) workerFor(id string) (agent.Agent, core.AgentRef) {
	if id == "fake" || id == "" {
		return fakeagent.New(), core.AgentRef{Kind: core.AgentLocalInstalled, ID: "fake", Name: "scripted fake", RuntimeStatus: string(discover.Ready)}
	}
	cfg, cli := m.binding(id)
	if cfg.Disabled {
		return nil, core.AgentRef{}
	}
	if cli == "" {
		return &providerAgent{cfg: cfg}, core.AgentRef{Kind: core.AgentWoodyProvider, ID: cfg.ID, Name: cfg.Name(), ProviderID: cfg.ProviderID, ModelID: cfg.ModelID, PromptID: cfg.PromptID}
	}
	a, _ := m.local(cli)
	bin, err := cliLocation(cfg, a)
	if err != nil {
		return nil, core.AgentRef{}
	}
	if cfg.CLIPath != "" {
		a.Status = discover.InstalledUnverified
	}
	var worker agent.Agent
	extra := strings.Fields(cfg.CLIArgs)
	if cfg.Transport != "" {
		if !paneCLI(cli) {
			return nil, core.AgentRef{}
		}
		cfg.CLIPath = bin
		worker = &providerAgent{cfg: cfg}
	} else if args, acp := discover.ACP(cli); acp {
		worker = &cliAgent{bin: bin, id: cli, acp: &runner.ACP{Binary: bin, Args: args, Model: cfg.CLIModel, Effort: cfg.Effort, Approval: cfg.Approval, Ask: m.askPermission}}
	} else if cli == "claude" {
		c := runner.New(filepath.Join(filepath.Dir(m.appearancePath), "woody-trace.jsonl"))
		c.Binary = bin
		if cfg.CLIModel != "" {
			c.Model = cfg.CLIModel
		}
		c.Extra = append(cliOptions(cli, provider.ConfiguredAgent{Effort: cfg.Effort}), extra...)
		worker = c
	} else {
		worker = &cliAgent{bin: bin, name: a.Name, login: a.LoginHint, id: cli, options: append(cliOptions(cli, cfg), extra...)}
	}
	if cfg.Transport == "" && !runner.TracingAvailable() {
		worker = team.Portable{Agent: worker, Private: privateCodePath}
	}
	name := a.Name
	if cfg.ID != "" {
		name = cfg.Name()
		worker = &personalCLI{worker, memberPrompt(cfg)}
	}
	return worker, core.AgentRef{Kind: core.AgentLocalInstalled, ID: id, Name: name, RuntimeStatus: string(a.Status)}
}

// selectable reports whether a discovered agent may receive a DM.
func selectable(s discover.Status) bool {
	return s == discover.Ready || s == discover.InstalledUnverified
}

// ---- task ---------------------------------------------------------------

// SubmitDraft starts planning from the current draft.
func (m *Model) SubmitDraft() {
	if m.thread().input != nil {
		m.toolError = "仅只读对话支持附件"
		return
	}
	if _, ok := m.activeWorkgroup(); ok && m.dispatchWorkgroup {
		m.openTeam()
		return
	}
	m.submitTo(nil)
}
func (m *Model) submitTo(batch *team.Batch) {
	m.authHint = ""
	text := strings.TrimSpace(m.draft)
	standalone := batch != nil && (m.roomTeam || batch.Relay)
	if standalone {
		text = strings.TrimSpace(m.goal)
	}
	if text == "" || (m.selectedID != "fake" && m.selectedBlocked()) {
		return
	}
	var extra string
	var err error
	refs := m.thread().attachments
	if batch == nil {
		cfg, cli := m.selection()
		toolEdit := (cli == "" || cfg.Transport != "") && cfg.Route.Edit
		if slices.ContainsFunc(refs, func(r core.ContextRef) bool { return r.Kind == "scope" }) && (!toolEdit || cli != "" || cfg.Route.Engine != "") {
			m.toolError = "请检查接入设置"
			return
		}
		if toolEdit {
			count := 0
			for _, r := range refs {
				if r.Kind == "scope" {
					if e := checkCodeGrant(m.repoPath, r.ID); e != nil {
						m.toolError = e.Error()
						return
					}
					count++
				}
				if r.Kind == "path" {
					count++
					if _, err := editSource(m.repoPath, r.ID); err != nil {
						m.toolError = err.Error()
						return
					}
				}
			}
			if count == 0 {
				m.toolError = "请先用 @ 引用允许修改的现有文本文件"
				return
			}
		}
		extra, err = m.contextText(!toolEdit, false)
	} else {
		refs = nil
		if !standalone {
			extra = m.thread().proposal
		}
	}
	if err != nil {
		m.toolError = err.Error()
		return
	}
	m.startTask(batch, text, extra, refs, standalone)
}
func (m *Model) startTask(batch *team.Batch, text, extra string, refs []core.ContextRef, independent bool) bool {
	m.toolError = ""
	worker, ref := m.workerFor(m.selectedID)
	if batch != nil {
		m.journalBatch(batch, 0, "")
		batch.Leader = worker
		if len(batch.Jobs) == 1 {
			if pj, ok := batch.Jobs[0].Worker.(*poolJob); ok && strings.HasPrefix(pj.policy, link.Borrow) {
				ref = core.AgentRef{ID: pj.policy, Name: batch.Jobs[0].Name, Kind: "remote"}
				batch.Leader = nil
			}
		}
		worker = batch
	}
	m.session.SetAgent(worker, ref)
	pid, wid, assignee := m.assignmentForSubmit()
	m.session.SetAssignment(pid, wid, assignee)
	if err := m.session.DraftTask(text); err != nil {
		m.conflictNote = err.Error()
		return false
	}
	m.independentRun = independent
	m.branchRun = independent && batch == nil
	m.batch = batch
	m.parts = nil
	if err := m.session.ConfigureDraft(m.verify, extra, refs); err != nil {
		m.toolError = err.Error()
		return false
	}
	m.diffFile = ""
	m.reviewTools = reviewTools{}
	m.conflictNote = ""
	meter := &runMeter{id: m.session.Task().ID}
	m.meter = meter
	go func() {
		planErr := m.session.Plan(meter.context())
		m.noteAuth()
		m.mu.Lock()
		st, _ := m.session.State()
		m.recordTask(st)
		if planErr == nil && st == core.StatePlanned && m.batch == batch {
			var l *journal
			if batch != nil {
				l, _ = batch.Journal.(*journal)
			}
			if l != nil && l.resuming && m.sharing.pool == l.p {
				_, phase := m.projectView()
				m.confirmAt(phase, nil)
			} else {
				m.alert("planned", 0)
			}
		} else if st == core.StateFailed {
			m.alert("failed", 0)
		}
		m.mu.Unlock()
		m.poke()
	}()
	return true
}

// ConfirmPlan runs the planned task.
func (m *Model) ConfirmPlan() { m.confirmAt("", nil) }
func (m *Model) confirmAt(phase string, admitted chan<- bool) {
	if m.arenaLocked() {
		if admitted != nil {
			admitted <- false
		}
		return
	}
	m.closeArena()
	ctx := context.Background()
	if task := m.session.Task(); task != nil {
		if m.meter == nil || m.meter.id != task.ID {
			m.meter = &runMeter{id: task.ID}
		}
		ctx = m.meter.context()
	}
	finishExecution := m.beginExecution()
	go func() {
		ran := false
		err := m.session.ConfirmAt(ctx, phase, func() {
			ran = true
			if admitted != nil {
				admitted <- true
			}
		})
		if err != nil {
			if !ran && admitted != nil {
				admitted <- false
				return
			}
			m.mu.Lock()
			m.conflictNote = err.Error()
			m.mu.Unlock()
		}
		m.noteAuth()
		m.mu.Lock()
		st, _ := m.session.State()
		if ran {
			finishExecution()
		}
		m.recordTask(st)
		if ran {
			switch st {
			case core.StateReviewing:
				m.alert(m.reviewStatus(), 0)
			case core.StateFailed, core.StateCancelled:
				m.alert(string(st), 0)
			}
		}
		if review := m.session.Review(); !m.independentRun && review != nil && review.Answer != "" {
			t := m.thread()
			t.usage = ""
			t.sample = contextSample{}
			t.lastReply, t.repeatable, t.replySummary = turn{}, false, ""
			t.turns = append(t.turns, turn{Question: m.session.Task().Description, Answer: review.Answer})
		}
		m.scheduleContinuity()
		m.mu.Unlock()
		m.poke()
	}()
}

// BackToDraft returns from planned to the draft, text kept.
func (m *Model) BackToDraft() {
	if m.arenaLocked() {
		return
	}
	m.closeArena()
	if err := m.session.Redraft(); err != nil {
		return
	}
	if m.branchRun {
		m.branchOpen = true
	} else if m.independentRun && m.sessionState() == core.StateTaskDraft {
		m.teamOpen = true
		m.inRoom = m.roomTeam
	}
	m.focusDraft = !m.independentRun && m.sessionState() == core.StateTaskDraft
	m.conflictNote = ""
	m.recordTask(m.sessionState())
}

// CancelTask asks the plan or the run to stop.
func (m *Model) CancelTask() {
	if m.cycleActive() {
		m.stopCycle()
		return
	}
	_ = m.session.Cancel()
}

// noteAuth turns an auth-shaped failure into the CLI's own login command.
func (m *Model) noteAuth() {
	st, _ := m.session.State()
	if st != core.StateFailed {
		return
	}
	f := m.session.Failure()
	if f == nil {
		return
	}
	detail := strings.ToLower(f.TechnicalDetail)
	if !strings.Contains(detail, "auth") && !strings.Contains(detail, "login") &&
		!strings.Contains(detail, "401") && !strings.Contains(detail, "credential") &&
		!strings.Contains(detail, "unauthorized") && !strings.Contains(detail, "api key") {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.authDetail = f.TechnicalDetail
	m.authHint = m.loginCommand()
}

func (m *Model) loginCommand() string {
	id := m.selectedID
	for _, a := range m.agents {
		if a.ID == id && a.LoginHint != "" {
			return a.LoginHint
		}
	}
	switch id {
	case "claude":
		return "claude auth login"
	case "codex":
		return "codex login"
	case "pi":
		return "pi auth login <provider>"
	default:
		return ""
	}
}

// AskKeep opens the second confirmation when tests failed, else keeps.
// An empty diff has nothing to keep, so the draft stays and the review stays.
func (m *Model) AskKeep() {
	rev := m.session.Review()
	if rev == nil || len(rev.Files) == 0 {
		return
	}
	if report := m.currentInspection(); report != nil && report.Running {
		return
	}
	if rev.TestStatus == core.TestFailed || m.riskAck() {
		m.confirmKeep = true
		return
	}
	m.Keep()
}

// Keep accepts the review. Nothing is committed. A refused keep, including an
// empty diff, leaves the draft text where it is.
func (m *Model) Keep() {
	m.confirmKeep = false
	if err := m.session.Keep(); err != nil {
		return
	}
	m.recordTask(core.StateKept)
	if m.independentRun {
		return
	}
	m.thread().proposal = ""
	m.thread().attachments = nil
	m.draft = ""
}

// AskRevert opens the revert confirmation. An empty diff cannot be reverted.
func (m *Model) AskRevert() {
	rev := m.session.Review()
	if rev == nil || len(rev.Files) == 0 {
		return
	}
	m.confirmRevert = true
}

// Revert restores the baseline. A conflict stops it and raises the gate.
func (m *Model) Revert() {
	m.confirmRevert = false
	if err := m.session.Revert(); err != nil {
		m.conflictNote = "撤销失败 · " + err.Error()
		return
	}
	m.recordTask(m.sessionState())
}

// DismissConfirm closes an open confirmation without acting.
func (m *Model) DismissConfirm() {
	m.confirmKeep = false
	m.confirmRevert = false
	m.confirmDelete = false
}

// ResolveConflicts clears the stop-gate after the user has dealt with the
// files. The tree as it stands becomes the new baseline.
func (m *Model) ResolveConflicts() {
	if err := m.session.ResolveConflicts(); err != nil {
		m.conflictNote = err.Error()
		return
	}
	m.conflictNote = ""
}

// Retry returns to the draft. The gate refuses it while conflicts remain.
func (m *Model) Retry() {
	if m.arenaLocked() {
		return
	}
	m.closeArena()
	if err := m.session.Redraft(); err != nil {
		m.conflictNote = err.Error()
		return
	}
	m.conflictNote = ""
	m.recordTask(core.StateTaskDraft)
}

func (m *Model) sessionState() core.State {
	st, _ := m.session.State()
	return st
}

func (m *Model) currentProjectName() string {
	if p, ok := m.currentProject(); ok {
		return p.Name
	}
	if m.repoPath != "" {
		return filepath.Base(m.repoPath)
	}
	return "未选择项目"
}

func (m *Model) currentProjectKindLabel() string {
	if p, ok := m.currentProject(); ok {
		return workspace.KindLabel(p.Kind)
	}
	return "代码库"
}

// ---- provider settings ---------------------------------------------------

// SaveProvider writes the provider agent being edited. The key is not stored.
func (m *Model) SaveProvider() {
	m.saveFailed = true
	m.saveNotice = "请填写成员名称"
	cfg, err := m.editorConfig()
	if err != nil {
		m.saveNotice = err.Error()
		return
	}
	if m.store == nil || strings.TrimSpace(m.editName) == "" {
		return
	}
	id := m.editingID
	if id == "" {
		id = newAgentID()
	}
	skills := splitSkills(m.editSkills)
	a := provider.ConfiguredAgent{
		ID: id, Route: cfg.Route, Transport: cfg.Transport, Approval: cfg.Approval, CLIPath: cfg.CLIPath, CLIModel: cfg.CLIModel, CLIArgs: cfg.CLIArgs, Effort: cfg.Effort,
		DisplayName:       strings.TrimSpace(m.editName),
		Personality:       strings.TrimSpace(m.editPersonality),
		Specialty:         strings.TrimSpace(m.editSpecialty),
		Skills:            skills,
		AvatarID:          strings.TrimSpace(m.editAvatarID),
		Disabled:          m.editDisabled,
		ExecKind:          strings.TrimSpace(m.editExecKind),
		ExecCLI:           strings.TrimSpace(m.editExecCLI),
		ProviderID:        m.editProvider,
		ModelID:           cfg.ModelID,
		ConfiguredKeyBool: cfg.ExecKind != "cli" && cfg.Ready() == nil && cfg.Connection().KeyEnv != "",
		PromptID:          "custom",
		PromptName:        "custom",
		SystemPrompt:      m.editPrompt,
		Role:              strings.TrimSpace(m.editRole),
		AvatarAccent:      strings.TrimSpace(m.editAccent),
		Modalities:        selectedModalities(m.editMods),
		ModelBindings:     copyBindings(m.route),
	}
	if a.ModelBindings == nil {
		a.ModelBindings = map[string]string{}
	}
	if a.ExecKind == "cli" || a.ModelID == "" {
		delete(a.ModelBindings, "LLM")
	} else {
		a.ModelBindings["LLM"] = sourceName(a)
	}
	if err := m.store.Save(a); err != nil {
		m.saveNotice = err.Error()
		return
	}
	m.editingID = a.ID
	m.reloadOwn()
	m.saveFailed = false
	m.saveNotice = "已保存到本机 · " + a.Name()
}

func splitSkills(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '，' || r == ' ' || r == '\n' || r == '\t' })
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func newAgentID() string {
	// Use the platform RNG on Windows too. A failed /dev/urandom open
	// previously made every new agent overwrite the all-zero ID.
	var id [8]byte
	rand.Read(id[:])
	return fmt.Sprintf("%x", id)
}

// DeleteProvider removes the agent being edited.
func (m *Model) DeleteProvider() {
	m.confirmDelete = false
	if m.store == nil || m.editingID == "" {
		return
	}
	if err := m.store.Delete(m.editingID); err != nil {
		m.saveNotice, m.saveFailed = "本机保存失败，请检查磁盘权限", true
		return
	}
	m.NewProvider()
	m.palPane = true
	m.reloadOwn()
}

func selectedModalities(selected map[string]bool) []string {
	out := make([]string, 0, len(modalities))
	for _, mode := range modalities {
		if selected[mode] {
			out = append(out, mode)
		}
	}
	return out
}

func copyBindings(in map[string]string) map[string]string {
	out := map[string]string{}
	for mode, model := range in {
		if strings.TrimSpace(model) != "" {
			out[mode] = model
		}
	}
	return out
}

// NewProvider starts a blank agent.
func (m *Model) NewProvider() {
	m.gatewayEditor = gatewayEditor{}
	m.routeFocus = "LLM"
	m.route = map[string]string{}
	m.checkResult, m.checkedSource = "", ""
	m.loadRoute(provider.ConfiguredAgent{})
	m.editingID = ""
	m.editName = ""
	m.editPersonality = ""
	m.editSpecialty = ""
	m.editSkills = ""
	m.editAvatarID = ""
	m.editDisabled = false
	m.editExecKind = "provider"
	m.editExecCLI = ""
	m.editPrompt = ""
	m.editProvider = "anthropic"
	m.editModel = ""
	m.editRole = ""
	m.editAccent = ""
	m.editMods = map[string]bool{"LLM": true}
	m.saveNotice = ""
}

// Change only the saved activation flag. A draft endpoint, permission
// or prompt must not go live as a side effect of toggling an agent.
func (m *Model) SetAgentDisabled(disabled bool) {
	if m.editingID == "" || m.store == nil {
		return
	}
	m.saveNotice, m.saveFailed = "本机保存失败，请检查磁盘权限", true
	saved, err := m.store.List()
	if err != nil {
		return
	}
	for _, a := range saved {
		if a.ID != m.editingID {
			continue
		}
		a.Disabled = disabled
		if err := m.store.Save(a); err != nil {
			return
		}
		m.editDisabled = disabled
		m.saveNotice, m.saveFailed = "", false
		m.reloadOwn()
		return
	}
}

// AskDelete opens the delete confirmation for the member being edited.
func (m *Model) AskDelete() {
	if m.editingID != "" {
		m.confirmDelete = true
	}
}

// PickModel binds the agent being edited to one catalog row.
func (m *Model) PickModel(row modelRow) {
	if m.routeFocus == "LLM" || m.routeFocus == "" {
		if m.editProvider != row.ProviderID {
			m.preset(row.ProviderID)
		}
		if m.settingsTab != 0 {
			m.settingsTab = 1
		}
		m.editExecKind = "provider"
		m.editProvider = row.ProviderID
		m.editModel = row.ModelID
	}
	if m.route == nil {
		m.route = map[string]string{}
	}
	focus := m.routeFocus
	if focus == "" {
		focus = "LLM"
	}
	m.route[focus] = row.ProviderID + "/" + row.ModelID
}

func (m *Model) editorPrompt() string {
	return memberPrompt(provider.ConfiguredAgent{SystemPrompt: m.editPrompt, Role: m.editRole, Specialty: m.editSpecialty, Skills: splitSkills(m.editSkills), Personality: m.editPersonality})
}

// RunComparison holds the ADE read-only policy constant across both calls.
func (m *Model) RunComparison() {
	task := strings.TrimSpace(m.compareTask)
	if task == "" {
		return
	}
	cfg, err := m.editorConfig()
	if err == nil {
		err = cfg.Ready()
	}
	if err != nil {
		m.compareOff = promptRun{Error: err.Error()}
		return
	}
	prompt := m.editorPrompt()
	m.compareOff = promptRun{Running: true}
	m.compareOn = promptRun{Running: true}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		off, err := provider.Generate(ctx, cfg, agent.ReadPrompt("", false), task, false, nil)
		m.mu.Lock()
		m.compareOff = resultOf(off, err)
		m.mu.Unlock()
		m.poke()
		on, err := provider.Generate(ctx, cfg, agent.ReadPrompt(prompt, false), task, false, nil)
		m.mu.Lock()
		m.compareOn = resultOf(on, err)
		m.mu.Unlock()
		m.poke()
	}()
}

func resultOf(r provider.CallResult, err error) promptRun {
	if err != nil {
		return promptRun{Error: err.Error()}
	}
	return promptRun{
		Text: r.Text, Marker: strings.Contains(r.Text, "WOODY-PROMPT-ON"),
		Millis: r.DurationMs, Endpoint: r.Endpoint,
	}
}

// MarkClick starts the click-to-paint clock. The view ends it.
func (m *Model) MarkClick(name string) {
	perf.MarkStart(name)
	m.perfClick = time.Now()
}

// EndClick finishes the clock when the following frame paints.
func (m *Model) EndClick(name string) {
	if m.perfClick.IsZero() {
		return
	}
	m.perfClick = time.Time{}
	perf.MarkEnd(name)
}

// cliAgent runs a local CLI that is not Claude. It plans one step and runs
// the binary headless; an auth failure keeps the CLI's own login command.
type cliAgent struct {
	bin, name, login, id string
	acp                  *runner.ACP
	options              []string
}

func (a *cliAgent) SubprocessRun() bool { return true }

func (a *cliAgent) Plan(ctx context.Context, _ agent.Request) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := exec.LookPath(a.bin); err != nil {
		return nil, fmt.Errorf("%s: %w", a.bin, err)
	}
	return []string{"edit"}, nil
}

func (a *cliAgent) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	if emit != nil {
		emit(agent.Step{StepID: "edit", StepName: "edit", Status: "started"})
	}
	prompt := agent.WorkPrompt(req)
	args := append([]string{"-p", prompt}, a.options...)
	if a.id == "pi" {
		args = append([]string{"-p", "--tools", "read,edit,write", "--no-extensions", "--no-session"}, a.options...)
		args = append(args, prompt)
	} else if a.id == "codex" || filepath.Base(a.bin) == "codex" {
		args = append(append([]string{"exec", "--sandbox", "workspace-write"}, a.options...), "--", prompt)
	}
	var tail string
	var err error
	if a.acp != nil {
		tail, err = a.acp.Run(ctx, &req, prompt, nil)
		if err != nil {
			return agent.Result{CallIssue: agent.Issue(err), ExitCode: 1, Reason: err.Error()}, nil
		}
	} else {
		tail, err = runner.RunCLI(ctx, req, a.bin, args)
	}
	if len(tail) > 4000 {
		tail = tail[len(tail)-4000:]
	}
	if err != nil {
		reason := fmt.Sprintf("%s: %s", a.bin, err.Error())
		low := strings.ToLower(tail)
		if strings.Contains(low, "auth") || strings.Contains(low, "login") || strings.Contains(low, "401") {
			reason = fmt.Sprintf("%s: authentication failed. Fix: %s", a.bin, a.login)
		}
		var kind agent.CallIssue
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() < 126 {
			kind = agent.ClassifyCall(0, tail)
		}
		return agent.Result{CallIssue: kind, ExitCode: 1, Reason: reason, OutputTail: tail}, nil
	}
	if emit != nil {
		emit(agent.Step{StepID: "edit", StepName: "edit", Status: "done"})
	}
	if req.Verification.Skip {
		return agent.Result{AgentOutput: tail}, nil
	}
	if emit != nil {
		emit(agent.Step{StepID: "go-test", StepName: "go-test", Status: "started"})
	}
	code, testTail, testErr := req.Verification.Verify(ctx, req.Repo)
	if testErr != nil {
		return agent.Result{}, testErr
	}
	status := "done"
	if code != 0 {
		status = "failed"
	}
	if emit != nil {
		emit(agent.Step{StepID: "go-test", StepName: "go-test", Status: status})
	}
	return agent.Result{AgentOutput: tail, TestCommand: req.Verification.Label(), TestExit: &code, OutputTail: testTail}, nil
}

// Text responses belong to the conversation and never modify the repository.
type providerAgent struct {
	cfg provider.ConfiguredAgent
}

func (a *providerAgent) Plan(ctx context.Context, req agent.Request) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.cfg.Route.Edit {
		if len(req.Scopes) > 0 {
			if a.cfg.Route.Engine != "" || a.cfg.Transport != "" {
				return nil, errors.New("请检查接入设置")
			}
			for _, path := range req.Scopes {
				if e := checkCodeGrant(req.Repo, path); e != nil {
					return nil, e
				}
			}
			return []string{"read_file", "edit", "go-test"}, nil
		}
		return []string{"edit", "go-test"}, nil
	}
	return []string{"ask-provider"}, nil
}

func (a *providerAgent) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	if a.cfg.Route.Edit {
		return apiEdit(ctx, a.cfg, req, emit)
	}
	if emit != nil {
		emit(agent.Step{StepID: "ask-provider", StepName: "ask-provider", Status: "started"})
	}
	model := a.cfg.ModelID
	if model == "" {
		model = "claude-haiku-4-5"
	}
	cfg := a.cfg
	cfg.ModelID = model
	res, err := provider.Generate(ctx, cfg, agent.ReadPrompt(memberPrompt(cfg), false), req.Description, false, nil)
	if err != nil {
		return agent.Result{ExitCode: 1, Reason: err.Error()}, nil
	}
	body := res.Text
	if emit != nil {
		emit(agent.Step{StepID: "ask-provider", StepName: "ask-provider", Status: "done", SummaryLine: res.Endpoint})
	}
	return agent.Result{AgentOutput: body}, nil
}
