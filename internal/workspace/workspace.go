// Package workspace keeps the project → workgroup → task registry as local
// JSON beside the provider store. Names are real business or directory
// names: an agent or provider name is never a project.
package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// nowRFC3339 is a variable so tests can pin the stamp.
var nowRFC3339 = func() string { return time.Now().Format(time.RFC3339) }

// Project kinds. A git repo opens with its worktree protected; an asset
// folder is a plain directory a future batch can bind materials to.
const (
	KindGitRepo     = "git_repo"
	KindAssetFolder = "asset_folder"
	KindHybrid      = "hybrid"
)

// Project is one working object: a local directory and its business name.
type Project struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	RootPath string `json:"root_path"`
}

// Workgroup is a sub-team of one project. It is real only when the user
// created it; an empty list is the honest empty state.
type Workgroup struct {
	ID             string   `json:"id"`
	ProjectID      string   `json:"project_id"`
	Name           string   `json:"name"`
	MemberAgentIDs []string `json:"member_agent_ids"`
	TaskIDs        []string `json:"task_ids"`
}

// TaskRecord is the registry's line about one task: where it belongs, who
// it was dispatched to, and the last state the session reported.
type TaskRecord struct {
	Issue        int    `json:"issue,omitempty"`
	Pull         int    `json:"pull,omitempty"`
	Branch       string `json:"branch,omitempty"`
	Parts        []Part `json:"parts,omitempty"`
	ParentID     string `json:"-"`
	Note         string `json:"-"`
	ID           string `json:"id"`
	ProjectID    string `json:"project_id"`
	WorkgroupID  string `json:"workgroup_id,omitempty"`
	AssigneeKind string `json:"assignee_kind,omitempty"`
	AssigneeID   string `json:"assignee_id,omitempty"`
	Description  string `json:"description"`
	Status       string `json:"status"`
	UpdatedAt    string `json:"updated_at,omitempty"`
}

// Part records an assigned unit of work. Handoff text is kept in the live
// session only. The persisted record holds scope, owner and dependency state.
type ModulePosition struct {
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	Number int     `json:"number"`
}

type Part struct {
	// Opaque runtime identity for project-local, accepted work statistics.
	PracticeKey string          `json:"practice_key,omitempty"`
	Layout      *ModulePosition `json:"layout,omitempty"`
	Member      string          `json:"member"`
	Goal        string          `json:"goal"`
	Scope       string          `json:"scope,omitempty"`
	After       []int           `json:"after,omitempty"`
	Status      string          `json:"status"`
	Note        string          `json:"-"`
}

type data struct {
	Projects   []Project    `json:"projects"`
	Workgroups []Workgroup  `json:"workgroups"`
	Tasks      []TaskRecord `json:"tasks"`
}

// Store is the JSON file behind one machine's registry.
type Store struct {
	mu   sync.Mutex
	path string
	d    data
}

// Open reads path, creating an empty registry when the file is not there.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.d); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, append(raw, '\n'), 0o644)
}

// Projects lists registered projects, oldest first.
func (s *Store) Projects() []Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Project(nil), s.d.Projects...)
}

// Workgroups lists one project's workgroups, oldest first.
func (s *Store) Workgroups(projectID string) []Workgroup {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Workgroup
	for _, w := range s.d.Workgroups {
		if w.ProjectID == projectID {
			out = append(out, w)
		}
	}
	return out
}

// Tasks lists one project's task records, oldest first.
// RecentTasks returns a bounded, newest-first snapshot across projects.
func (s *Store) RecentTasks(limit int) []TaskRecord {
	if limit <= 0 {
		return nil
	}
	s.mu.Lock()
	rows := append([]TaskRecord(nil), s.d.Tasks...)
	s.mu.Unlock()
	stamps := make(map[string]time.Time, len(rows))
	for _, t := range rows {
		stamps[t.ID], _ = time.Parse(time.RFC3339, t.UpdatedAt)
	}
	sort.SliceStable(rows, func(i, j int) bool { return stamps[rows[i].ID].After(stamps[rows[j].ID]) })
	return append([]TaskRecord(nil), rows[:min(limit, len(rows))]...)
}

func (s *Store) Tasks(projectID string) []TaskRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []TaskRecord
	for _, t := range s.d.Tasks {
		if t.ProjectID == projectID {
			out = append(out, t)
		}
	}
	return out
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("名称不能为空")
	}
	for _, a := range sForbidden {
		if strings.EqualFold(name, a) {
			return "", errors.New("项目名不能是代理或提供方名称")
		}
	}
	return name, nil
}

// sForbidden is the agent and provider names a project must not take.
var sForbidden = []string{
	"claude", "claude code", "codex", "pi", "antigravity", "agy",
	"anthropic", "openai", "google", "gemini", "deepseek", "scripted fake",
	"nova", "lin", "mina",
}

// CreateProject registers a project. The name must be a business or
// directory name; agent and provider names are refused.
func (s *Store) CreateProject(name, kind, root string) (Project, error) {
	name, err := cleanName(name)
	if err != nil {
		return Project{}, err
	}
	switch kind {
	case KindGitRepo, KindAssetFolder, KindHybrid:
	default:
		return Project{}, errors.New("未知的项目类型")
	}
	root = strings.TrimSpace(root)
	if root == "" {
		return Project{}, errors.New("本地路径不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.d.Projects {
		if p.RootPath == root {
			return Project{}, errors.New("这个目录已经是项目")
		}
	}
	p := Project{ID: newID(), Name: name, Kind: kind, RootPath: root}
	s.d.Projects = append(s.d.Projects, p)
	if err := s.saveLocked(); err != nil {
		return Project{}, err
	}
	return p, nil
}

// CreateWorkgroup adds a workgroup to a project. Members are real agent ids;
// duplicates are dropped.
func (s *Store) CreateWorkgroup(projectID, name string, members []string) (Workgroup, error) {
	name, err := cleanName(name)
	if err != nil {
		return Workgroup{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, p := range s.d.Projects {
		if p.ID == projectID {
			found = true
			break
		}
	}
	if !found {
		return Workgroup{}, errors.New("项目不存在")
	}
	seen := map[string]struct{}{}
	clean := make([]string, 0, len(members))
	for _, m := range members {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if _, dup := seen[m]; dup {
			continue
		}
		seen[m] = struct{}{}
		clean = append(clean, m)
	}
	w := Workgroup{ID: newID(), ProjectID: projectID, Name: name, MemberAgentIDs: clean}
	s.d.Workgroups = append(s.d.Workgroups, w)
	if err := s.saveLocked(); err != nil {
		return Workgroup{}, err
	}
	return w, nil
}

// RecordTask upserts a task line and files it under its workgroup.
func (s *Store) RecordTask(rec TaskRecord) error {
	if rec.ID == "" {
		return errors.New("任务没有 id")
	}
	if rec.UpdatedAt == "" {
		rec.UpdatedAt = nowRFC3339()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	replaced := false
	for i := range s.d.Tasks {
		if s.d.Tasks[i].ID == rec.ID {
			s.d.Tasks[i] = rec
			replaced = true
			break
		}
	}
	if !replaced {
		s.d.Tasks = append(s.d.Tasks, rec)
	}
	for i := range s.d.Workgroups {
		w := &s.d.Workgroups[i]
		if w.ProjectID != rec.ProjectID {
			continue
		}
		if rec.WorkgroupID != "" && w.ID != rec.WorkgroupID {
			continue
		}
		if !containsID(w.TaskIDs, rec.ID) {
			w.TaskIDs = append(w.TaskIDs, rec.ID)
		}
	}
	return s.saveLocked()
}

// SetTaskStatus updates one task's recorded state.
func (s *Store) SetTaskStatus(id, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.Tasks {
		if s.d.Tasks[i].ID == id {
			s.d.Tasks[i].Status = status
			break
		}
	}
	_ = s.saveLocked()
}

func containsID(ids []string, id string) bool {
	for _, got := range ids {
		if got == id {
			return true
		}
	}
	return false
}

// KindLabel is the Chinese type tag the switcher shows.
func KindLabel(kind string) string {
	switch kind {
	case KindGitRepo:
		return "代码库"
	case KindAssetFolder:
		return "素材目录"
	case KindHybrid:
		return "混合目录"
	default:
		return kind
	}
}

// SortByName orders projects by name for the switcher.
func SortByName(ps []Project) {
	sort.Slice(ps, func(i, j int) bool { return ps[i].Name < ps[j].Name })
}
