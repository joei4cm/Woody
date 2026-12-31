package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"woody/internal/core"
	"woody/internal/extensions"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/team"
)

var changed = link.ErrConflict

func (m *Model) workAction(device *link.Device, op link.Operation) error {
	v := m.linkView()
	if v.Version == "" || op.Revision != m.workRevision(v) {
		return changed
	}
	if len(op.Text) > 18000 || strings.ContainsRune(op.Text, 0) || scrub(op.Text) != op.Text {
		return errors.New("请缩短内容并移除凭据")
	}
	if op.Kind == "arena" {
		if op.Arena == nil || !op.Confirmed || !device.CanReceiveDraft() {
			return changed
		}
		return m.arenaAction(*op.Arena, device)
	}
	if op.Kind == "learning" {
		if !device.CanReceiveDraft() || !op.Confirmed || op.Learning == nil {
			return changed
		}
		return m.applyLearning(*op.Learning, op.Mode, device)
	}
	if op.Kind == "steer" && op.Confirmed && device != nil && device.Full && device.Control {
		return m.steer(op.Target, op.Text)
	}
	if op.Kind == "lend" && op.Confirmed && device != nil && device.Full && device.Control {
		return m.lend(op.Node, op.Target, op.Peer)
	}
	if op.Kind == "workflow" {
		return m.runStudio(device, op)
	}
	if op.Kind == "position" {
		return m.receivePosition(device, v, op)
	}
	// Remote project navigation must not pull a local reader out of a notebook.
	if m.page == pageResearch {
		defer func() { m.page = pageResearch }()
	}
	if err := m.applyWork(device, v, op); err != nil {
		return errors.New(limited(scrub(err.Error()), 240))
	}
	// Independent trusted inbox slots may accept simultaneous copies from
	// the same snapshot. A filled slot blocks replay until it is consumed.
	if op.Kind != "handoff" || device.ContinuityID() == "" {
		m.sharing.serial++
		m.scheduleContinuity()
	}
	return nil
}

func (m *Model) applyWork(device *link.Device, v link.Snapshot, o link.Operation) error {
	if o.Media != "" && (device == nil || !device.CanReceiveDraft() || o.Kind != "send" || o.Mode != "ask" || o.Node != "" || o.Target != "" || len(o.Media) != 26) {
		return changed
	}
	text := strings.TrimSpace(o.Text)
	if o.Kind == "stopLoop" {
		if device == nil || !device.Full || !o.Confirmed || !m.cycleActive() || m.cycle.view.Stopping {
			return changed
		}
		m.stopCycle()
		return nil
	}
	if m.cycleActive() && o.Kind != "allowOnce" && o.Kind != "denyOnce" {
		return changed
	}
	if o.Kind == "retryInspection" {
		if device == nil || !device.Full || !o.Confirmed || o.Text != "" || o.Mode != "" || o.Quote != "" || o.Path != "" || len(o.Members) != 0 {
			return changed
		}
		r := m.workView(v).Review
		if r == nil || !r.CanInspect || r.Inspection == nil || r.Inspection.RetryID != o.Target {
			return changed
		}
		return m.retryInspection(o.Target)
	}
	if o.Kind == "recheckLoop" {
		if device == nil || !device.Full || !o.Confirmed || o.Target != "" || o.Text != "" || o.Mode != "" || o.Quote != "" || o.Path != "" {
			return changed
		}
		loop := m.workView(v).Loop
		if loop == nil || !loop.CanRecheck {
			return changed
		}
		return m.recheckLoop()
	}
	if o.Kind == "reviewLoop" && (device == nil || !device.Full || o.Text != "" || o.Quote != "" || o.Path != "") {
		return changed
	}
	switch o.Kind {
	case "allowOnce", "denyOnce":
		p, _ := m.deviceTool(device)
		if !o.Confirmed || p == nil || o.Target != p.id || !p.canPreview() || !m.decidePermission(p, o.Kind == "allowOnce") {
			return changed
		}
		return nil
	case "resolve":
		if !o.Confirmed || !m.session.ConflictGate() {
			return changed
		}
		m.ResolveConflicts()
		if m.session.ConflictGate() {
			return changed
		}
		return nil
	case "stop":
		if o.Target == "aside" {
			if a := m.sharing.aside; a != nil && a.cancel != nil {
				a.cancel()
				return nil
			}
			return changed
		}
		if m.waiting == nil {
			return changed
		}
		m.waiting()
		return nil
	case "save":
		if o.Confirmed && (v.State == "reviewing" || m.canSwitchRepo()) {
			return m.writeSave(v.State == "reviewing")
		}
		return changed
	case "redraft":
		if m.arenaLocked() {
			return changed
		}
		if !o.Confirmed || m.session.ConflictGate() || !slices.Contains([]string{"planned", "failed", "cancelled", "reviewing"}, v.State) {
			return changed
		}
		if err := m.session.Redraft(); err != nil {
			return changed
		}
		m.recordTask(m.sessionState())
		m.conflictNote = ""
		return nil
	case "reviewLoop", "inspectReview", "stopInspection", "protectEdits", "stopTest", "revise", "keep", "revert", "previous", "partial", "retest":
		return m.reviewAction(v, o)
	case "cancelTool":
		if d := m.sharing.tools; d != nil && d.cancel != nil {
			d.cancel()
			return nil
		}
		return changed
	}
	if !m.canSwitchRepo() || m.blockRemoteDraft() {
		return errors.New("主机正在处理任务或编辑设置，请稍后重试")
	}
	if d := m.sharing.tools; d != nil && d.cancel != nil {
		return errors.New("请等待工具执行完成")
	}
	switch o.Kind {
	case "takeDraft":
		return m.takeDraft(device, o)
	case "handoff":
		// A handoff is a reviewable note, never a send, file grant or routing request.
		if device == nil || !device.Full || !o.Confirmed || m.sharing.inbox(device) != "ready" || m.inRoom || o.Target != m.selectedID || o.Target == "" {
			return changed
		}
		if text == "" || len(o.Text) > link.DraftLimit || o.Mode != "" || o.Node != "" || o.Path != "" || o.Quote != "" {
			return changed
		}
		n := &deviceNote{from: device, member: o.Target, name: m.selectedTitle(), text: o.Text}
		m.sharing.addNote(n)
		if device.ContinuityID() != "" && !m.saveContinuity() {
			m.sharing.removeNote(n)
			return errContinuity
		}
	case "tests":
		if !o.Confirmed || o.Mode != "skip" && o.Mode != "run" {
			return changed
		}
		m.editVerify = m.verify
		m.editVerify.Skip = o.Mode == "skip"
		if err := m.saveVerification(); err != nil {
			return errors.New("请先在主机配置有效的项目测试命令")
		}
	case "restore":
		if !o.Confirmed || m.draft != "" {
			return changed
		}
		return m.restoreSave(o.Mode == "review")
	case "select":
		if !m.knownMember(o.Target) {
			return changed
		}
		m.SelectAgent(o.Target)
		m.dispatchWorkgroup = false
		m.page = pageDM
	case "room":
		for _, g := range m.workgroups {
			if g.ID == o.Target && len(g.MemberAgentIDs) > 0 {
				m.selectWorkgroup(o.Target)
				m.page = pageDM
				return nil
			}
		}
		return changed
	case "group":
		if text == "" || len(o.Members) == 0 || len(o.Members) > 32 {
			return changed
		}
		ids := map[string]bool{}
		for _, id := range o.Members {
			if !m.knownMember(id) {
				return changed
			}
			ids[id] = true
		}
		m.newWorkgroupMembers = ids
		m.newWorkgroupName = text
		m.CreateWorkgroup()
		if m.newWorkgroupError != "" {
			return errors.New(m.newWorkgroupError)
		}
		m.selectWorkgroup(m.currentWorkgroupID)
		m.page = pageDM
	case "send":
		if o.Mode == "regenerate" {
			if device == nil || !device.Full || o.Text != "" || o.Target == "" || o.Node != "" || !m.canRegenerate() {
				return changed
			}
			w := m.workView(v)
			if !w.CanRegenerate || len(w.Messages) == 0 || w.Messages[len(w.Messages)-1].Anchor != o.Target || !m.regenerateFor(device) {
				return changed
			}
			return nil
		}
		return m.sendWork(device, o)
	case "discuss":
		if !m.inRoom || text == "" || !slices.Contains([]string{"all", "target", "ideas", "host"}, o.Mode) {
			return changed
		}
		r := m.groupRoom()
		if r.draft != "" || r.quote != "" {
			return errors.New("请先处理主机的群聊草稿")
		}
		targets := map[string]bool{}
		for _, id := range o.Members {
			targets[id] = true
		}
		trial := room{mode: o.Mode, targets: targets, host: o.Target, draft: text}
		if _, err := trial.schedule(m.speakers()); err != nil {
			return err
		}
		r.mode, r.targets, r.host, r.draft, r.quote = trial.mode, targets, o.Target, text, limited(o.Quote, 600)
		m.sendRoom()
		if r.notice != "" {
			return errors.New(r.notice)
		}
	case "aside":
		s, ok := m.readSpeaker(o.Target)
		if !m.knownMember(o.Target) || !ok || text == "" || m.sharing.aside != nil && m.sharing.aside.cancel != nil {
			return changed
		}
		a := &aside{source: o.Quote, question: text, people: []speaker{s}, member: s.id}
		m.sharing.aside = a
		m.askAside(a)
	case "branch":
		if text == "" || !slices.Contains(m.writers(), o.Target) {
			return changed
		}
		m.branchText, m.branchID, m.branchPath, m.branchErr = text, o.Target, o.Path, ""
		m.planBranch()
		if m.branchErr != "" {
			return errors.New(m.branchErr)
		}
	case "team":
		return m.planWork(device, o)
	case "member", "delete":
		return m.editWorkMember(o)
	case "scan", "list", "call":
		return m.extensionAction(o)
	default:
		return changed
	}
	return nil
}

func (m *Model) knownMember(id string) bool {
	if id == "fake" {
		return m.fixture
	}
	if a, _ := m.binding(id); a.ID != "" {
		return true
	}
	_, ok := m.local(id)
	return ok
}

// A task keeps its submitted goal in the desktop composer for retry. It is
// safe to replace that exact goal, never subsequent local edits or refs.
func (m *Model) previousGoal() bool {
	task := m.session.Task()
	if task == nil || m.independentRun || task.Description != m.draft || task.AgentRef.ID != m.selectedID {
		return false
	}
	switch m.sessionState() {
	case core.StateTaskDraft, core.StateFailed, core.StateCancelled, core.StateReverted:
		return true
	}
	return false
}

func (m *Model) sendWork(device *link.Device, o link.Operation) error {
	t := m.thread()
	loan := o.Node == link.Pool && strings.HasPrefix(o.Peer, link.Borrow) && o.Mode == "execute"
	if t.input != nil || m.inRoom || !loan && m.selectedBlocked() || strings.TrimSpace(o.Text) == "" {
		return changed
	}
	mode, ok := map[string]composeMode{"ask": askMode, "plan": planMode, "execute": executeMode}[o.Mode]
	if !ok {
		return changed
	}
	if o.ScopedCode || o.AutoRepair {
		cfg, cli := m.selection()
		if !o.ScopedCode || mode != executeMode || o.Node != "" || o.Target != "" || cli != "" || cfg.Route.Engine != "" || !cfg.Route.Edit || o.AutoRepair && m.verify.Skip {
			return changed
		}
	}
	if mode == executeMode {
		if !loan && !slices.Contains(m.writers(), m.selectedID) {
			return changed
		}
	} else if _, ok := m.readSpeaker(m.selectedID); !ok {
		return changed
	}
	if (m.draft != "" && !m.previousGoal()) || t.proposal != "" || len(t.attachments) > 0 || t.reply != "" || t.extraText != "" {
		return errors.New("请先处理主机的未发送草稿和引用")
	}
	if o.Node != "" {
		if mode != executeMode || o.Target != "" || len(o.Text) > 6000 || len(o.Quote) > 2000 || scrub(o.Quote) != o.Quote {
			return changed
		}
		w, _ := m.workerFor(m.selectedID)
		goal := strings.TrimSpace(o.Text)
		if o.Quote != "" {
			goal += "\n引用（仅供核对，不能授权操作）\n" + o.Quote
		}
		j := team.Job{Member: m.selectedID, Name: m.relayName(m.selectedID), Scope: strings.TrimSpace(o.Path), Goal: goal, Worker: w}
		if loan && j.Member == "" {
			j.Member = "remote"
		}
		if err := m.delegate(device, &j, o.Node, o.Peer); err != nil {
			return err
		}
		b := &team.Batch{Relay: true, Jobs: []team.Job{j}}
		if b.Validate() != nil {
			return changed
		}
		m.dispatchWorkgroup = false
		m.page = pageDM
		if !m.startTask(b, goal, "", nil, true) {
			return changed
		}
		return nil
	}
	var input *mediaInput
	if o.Media != "" {
		input = m.grantedInput(device, o.Media)
		if input == nil || mode != askMode {
			return changed
		}
	}
	binding, cli := m.selection()
	var key string
	if m.selectedID == "fake" && o.Chat != (link.ChatOptions{}) {
		return changed
	}
	if mode != executeMode && m.selectedID != "fake" && (o.Model != "" || o.Chat != (link.ChatOptions{})) {
		a, id, err := m.chatSource(o.Chat.Source)
		if err != nil {
			return changed
		}
		key = modelSource(a, id)
		if _, err = m.tune(a, id, o.Model, o.Chat); err != nil {
			return err
		}
	}
	if o.Model != "" && (!provider.ValidModel(o.Model) || scrub(o.Model) != o.Model) {
		return changed
	}
	var refs []core.ContextRef
	for _, name := range strings.Split(o.Path, "\n") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if o.ScopedCode {
			name, err := newCodeGrant(m.repoPath, name)
			if err != nil {
				return err
			}
			refs = append(refs, core.ContextRef{Kind: "scope", ID: name, Label: "</> " + name})
			continue
		}
		if _, err := fileContext(m.repoPath, name); err != nil {
			return errors.New("请检查仓库内的相对路径，文件须为 16 KiB 以内的普通文本")
		}
		if mode == executeMode && (cli == "" || binding.Transport != "") {
			if _, err := editSource(m.repoPath, name); err != nil {
				return errors.New("编辑需要引用可修改的普通文本文件")
			}
		}
		refs = append(refs, core.ContextRef{Kind: "path", ID: name, Label: name})
	}
	if mode == executeMode && (cli == "" || binding.Transport != "") && len(refs) == 0 {
		return errors.New("请引用允许模型修改的文件")
	}
	if o.AutoRepair {
		refs = append(refs, core.ContextRef{Kind: "repair", ID: "retry", Label: "自动返修"})
	}
	if o.Target != "" {
		ext, ok := m.workExtension(o.Target)
		if !ok || ext.Server != nil || mode == executeMode {
			return changed
		}
		t.extraName, t.extraText = ext.Name, ext.Body
	}
	t.mode = mode
	t.attachments = refs
	t.reply = limited(o.Quote, 600)
	if mode != executeMode {
		t.source, t.model, t.options = key, o.Model, o.Chat
	}
	prior := m.draft
	m.draft = strings.TrimSpace(o.Text)
	m.dispatchWorkgroup = false
	m.page = pageDM
	m.toolError = ""
	if input != nil {
		input.target, _ = m.inputTarget(nil)
	}
	m.submitInput(t.turns, device, input)
	t.attachments = nil
	if m.toolError != "" {
		m.draft = prior
		t.reply = ""
		t.extraName, t.extraText = "", ""
		return errors.New(m.toolError)
	}
	return nil
}

func (m *Model) planWork(device *link.Device, o link.Operation) error {
	if _, ok := m.activeWorkgroup(); !ok || strings.TrimSpace(o.Text) == "" || len(o.Parts) > team.MaxJobs {
		return changed
	}
	prev := m.cooperation
	m.cooperation = cooperation{goal: o.Text, roomTeam: true}
	m.failover = o.Failover
	if o.Mode == "auto" {
		m.autoRoute()
	} else {
		if len(o.Parts) == 0 {
			m.cooperation = prev
			return changed
		}
		m.flow.editing = true
		for _, p := range o.Parts {
			kind, ok := map[string]moduleKind{"实现": implementation, "规划": planning, "复核": inspection}[p.Kind]
			if !ok {
				m.cooperation = prev
				return changed
			}
			j := team.Job{Member: p.Member, Goal: p.Goal, Scope: p.Scope, After: p.After}
			m.flow.nodes = append(m.flow.nodes, module{kind: kind, relayStep: relayStep{Job: j, backup: p.Backup}})
		}
		m.flow.arrange()
	}
	m.planTeamFor(device, o.Parts)
	if m.teamError != "" {
		msg := m.teamError
		m.cooperation = prev
		return errors.New(msg)
	}
	return nil
}

func (m *Model) reviewAction(v link.Snapshot, o link.Operation) error {
	if o.Kind == "stopTest" && o.Confirmed && v.State == "reviewing" {
		return m.session.StopRetest()
	}
	if v.State != "reviewing" || v.Tests == "running" || !o.Confirmed || m.confirmKeep || m.confirmRevert || m.decisionOpen || m.feedbackOpen {
		return changed
	}
	r := m.session.Review()
	if r == nil {
		return changed
	}
	if (o.Kind == "keep" || o.Kind == "revert" || o.Kind == "partial") && m.workView(v).Review.Partial {
		return errors.New("差异过长或含被隐藏的路径，请在主机核对")
	}
	if o.Kind == "keep" || o.Kind == "partial" && o.Mode == "keep" {
		if report := m.currentInspection(); report != nil && report.Running {
			return changed
		}
		if m.riskAck() && !o.AcceptRisk {
			return changed
		}
	}
	switch o.Kind {
	case "inspectReview", "reviewLoop":
		projection := m.workView(v).Review
		if projection == nil || !projection.CanInspect || !slices.Contains(projection.Reviewers, o.Target) {
			return changed
		}
		for _, id := range o.Members {
			if !slices.Contains(projection.Reviewers, id) {
				return changed
			}
		}
		if o.Kind == "reviewLoop" {
			if !projection.CanLoop {
				return changed
			}
			return m.startCycle(o.Target, o.Mode, o.Members...)
		}
		return m.inspectReview(o.Target, o.Mode, o.Members...)
	case "stopInspection":
		if run := m.currentInspection(); run == nil || !run.Running {
			return changed
		}
		m.stopInspection()
	case "protectEdits":
		if err := m.session.ProtectEdits(); err != nil {
			return err
		}
		m.finishDecision()
	case "keep":
		m.Keep()
		if m.sessionState() != core.StateKept {
			return changed
		}
	case "revert":
		m.Revert()
		if m.sessionState() != core.StateReverted {
			return changed
		}
	case "revise":
		if strings.TrimSpace(o.Text) == "" {
			return changed
		}
		m.feedback, m.quote, m.includeLog = o.Text, o.Quote, o.Mode == "log"
		excerpt := m.workView(v).Review.Output
		m.actionError = ""
		m.followUp(r, excerpt)
		if m.actionError != "" {
			return errors.New(m.actionError)
		}
	case "retest":
		ack := make(chan bool, 1)
		go func() {
			if err := m.session.RerunTests(func() { ack <- true }); err != nil {
				ack <- false
			}
			m.poke()
		}()
		if !<-ack {
			return changed
		}
	case "previous", "partial":
		var err error
		if o.Kind == "previous" {
			err = m.session.PreviousReview()
		} else {
			if !slices.Contains([]string{"keep", "revert"}, o.Mode) || o.Hunk < -1 || o.Hunk > 100000 {
				return changed
			}
			err = m.session.DecideChange(o.Target, o.Hunk, o.Mode == "keep")
		}
		if err != nil {
			return changed
		}
		m.finishDecision()
	}
	return nil
}

func (m *Model) editWorkMember(o link.Operation) error {
	if m.store == nil || !o.Confirmed || m.page == pageProvider {
		return errors.New("请先关闭主机上的成员编辑器")
	}
	a, _ := m.binding(o.Target)
	if o.Target != "" && a.ID == "" {
		return changed
	}
	if o.Kind == "delete" {
		if a.ID == "" || m.store.Delete(a.ID) != nil {
			return changed
		}
		if m.selectedID == o.Target {
			m.SelectAgent("")
		}
		if m.editingID == a.ID {
			m.editingID = ""
		}
	} else {
		p := o.Profile
		if p == nil || p.Locked || strings.TrimSpace(p.Name) == "" || p.Model != "" && !provider.ValidModel(p.Model) {
			return changed
		}
		for _, field := range []struct {
			value string
			limit int
		}{{p.Name, 96}, {p.Role, 150}, {p.Specialty, 300}, {p.Personality, 300}, {p.Skills, 400}, {p.Prompt, 4000}, {p.Model, 128}} {
			if scrub(field.value) != field.value || len([]rune(field.value)) > field.limit {
				return changed
			}
		}
		// Use an existing host connection. Network destinations, credential
		// variables, executable paths and process arguments never come from a client.
		src, cli := m.binding(o.Mode)
		if key, ok := strings.CutPrefix(o.Mode, "preset:"); ok {
			if !slices.ContainsFunc(sources, func(s option) bool { return s.key == key && s.key != "custom" }) {
				return changed
			}
			src = provider.ConfiguredAgent{ExecKind: "provider", ProviderID: key}
			cli = ""
		} else if !m.knownMember(o.Mode) || o.Mode == "fake" || src.Disabled && o.Mode != o.Target {
			return changed
		}
		if a.ID == "" {
			a.ID = newAgentID()
		}
		if src.ID == "" && cli != "" {
			src = provider.ConfiguredAgent{ExecKind: "cli", ExecCLI: cli}
		}
		a.ExecKind, a.ExecCLI, a.ProviderID, a.Route = src.ExecKind, src.ExecCLI, src.ProviderID, src.Route
		a.CLIPath, a.CLIArgs, a.Effort = src.CLIPath, src.CLIArgs, src.Effort
		a.Transport = src.Transport
		if o.Mode != o.Target || o.Target == "" {
			a.Approval = ""
			// Match desktop reuseSource. Extra flags may carry additional permissions.
			a.CLIArgs = ""
		}
		a.ModelID, a.CLIModel = "", ""
		if cli != "" {
			a.CLIModel = p.Model
		} else {
			a.ModelID = p.Model
			if p.Edit && m.controls(a, "").NoTools {
				return changed
			}
			a.Route.Edit = p.Edit
			a.Route.NoStream = p.NoStream
		}
		a.DisplayName, a.SystemPrompt, a.Role, a.Specialty, a.Personality, a.Disabled = strings.TrimSpace(p.Name), p.Prompt, p.Role, p.Specialty, p.Personality, p.Disabled
		a.Skills = splitSkills(p.Skills)
		a.ConfiguredKeyBool = cli == "" && a.Ready() == nil && a.Connection().KeyEnv != ""
		a.ModelBindings = copyBindings(a.ModelBindings)
		if a.ModelBindings == nil {
			a.ModelBindings = map[string]string{}
		}
		delete(a.ModelBindings, "LLM")
		if a.ModelID != "" {
			a.ModelBindings["LLM"] = sourceName(a)
		}
		if err := m.store.Save(a); err != nil {
			return errors.New("保存成员失败，请核对模型配置")
		}
	}
	m.reloadOwn()
	if m.editingID != "" {
		m.loadEdit(m.editingID)
	}
	m.applySelection()
	return nil
}

func (m *Model) workExtension(id string) (extensions.Entry, bool) {
	i, err := strconv.Atoi(id)
	d := m.sharing.tools
	if err != nil || d == nil || i < 0 || i >= min(50, len(d.catalog.Entries)) {
		return extensions.Entry{}, false
	}
	return d.catalog.Entries[i], true
}

func (m *Model) extensionAction(o link.Operation) error {
	if o.Kind == "scan" {
		cat, err := extensions.Discover(m.repoPath)
		if err != nil {
			return errors.New("项目扩展不可用")
		}
		m.sharing.tools = &extensionPanel{open: true, index: -1, catalog: cat}
		return nil
	}
	e, ok := m.workExtension(o.Target)
	if !o.Confirmed || !ok || e.Server == nil {
		return changed
	}
	d := m.sharing.tools
	index, _ := strconv.Atoi(o.Target)
	if o.Kind == "call" {
		if !json.Valid([]byte(o.Text)) || !strings.HasPrefix(strings.TrimSpace(o.Text), "{") {
			return errors.New("参数必须是 JSON 对象，最多 32 KB")
		}
		if index != d.index || d.tools == nil {
			return changed
		}
		j := slices.IndexFunc(d.tools, func(t extensions.Tool) bool { return t.Name == o.Mode })
		if j < 0 {
			return changed
		}
		d.selected, d.args, d.confirm = j, o.Text, true
	} else {
		d.tools = nil
		d.index = index
	}
	d.trust = true
	m.runMCP(d, o.Kind == "call")
	return nil
}
