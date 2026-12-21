package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"woody/internal/redact"
)

// Each explicit save creates a new immutable snapshot. The allowlist never
// includes reference bodies, member configuration, or project bindings.
type noteHeader struct {
	Title string
	Saved time.Time
}
type savedNote struct {
	Header  noteHeader
	Version int
	Draft   string
	Turns   []noteTurn
}
type noteTurn struct {
	Name, Question, Answer string
	Files                  string `json:",omitempty"`
}
type noteEntry struct {
	id, title string
	saved     time.Time
}
type noteLibrary struct {
	open              bool
	entries           []noteEntry
	deleting, problem string
	saved             bool
}

const noteLimit = 2 << 20
const libraryLimit = 32

func (m *Model) noteRoot(create bool) (*os.Root, error) {
	return m.privateRoot("notebooks", create)
}
func (m *Model) privateRoot(folder string, create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(filepath.Dir(m.appearancePath), 0700); err != nil {
			return nil, err
		}
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(m.appearancePath))
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(parent, folder)
	roots := []string{m.repoPath}
	for _, p := range m.projects {
		roots = append(roots, p.RootPath)
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		resolved, err := filepath.EvalSymlinks(root)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if rel, err := filepath.Rel(resolved, dir); err == nil && filepath.IsLocal(rel) {
			return nil, errors.New("存档目录不能位于当前仓库内")
		}
	}
	if create {
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, errors.New("请选择安全的存档目录，不能使用符号链接")
	}
	return os.OpenRoot(dir)
}

func noteID(data []byte) string { return fmt.Sprintf("%x.json", sha256.Sum256(data)) }

func readNote(dir *os.Root, id string) (savedNote, error) {
	var note savedNote
	invalid := errors.New("存档损坏或版本不匹配，当前内容未更改")
	if len(id) != 69 || !strings.HasSuffix(id, ".json") || filepath.Base(id) != id {
		return note, invalid
	}
	st, err := dir.Lstat(id)
	if err != nil || !st.Mode().IsRegular() || st.Size() > noteLimit {
		return note, invalid
	}
	f, err := dir.Open(id)
	if err != nil {
		return note, invalid
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, noteLimit+1))
	if err != nil || len(data) > noteLimit || noteID(data) != id || json.Unmarshal(data, &note) != nil || note.Version != 1 || note.Header.Saved.IsZero() {
		return savedNote{}, invalid
	}
	return note, nil
}

func (m *Model) openNotes() {
	l := &m.research.library
	*l = noteLibrary{open: true}
	dir, err := m.noteRoot(false)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		l.problem = "本机记录不可读"
		return
	}
	defer dir.Close()
	entries, err := os.ReadDir(dir.Name())
	if err != nil {
		l.problem = "本机记录不可读"
		return
	}
	for _, file := range entries {
		if !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		if len(l.entries) >= libraryLimit {
			l.problem = "本机存档已满，请先删除旧存档"
			break
		}
		h, err := readNoteHeader(dir, file.Name())
		if err != nil {
			l.problem = "本机记录不可读"
			continue
		}
		l.entries = append(l.entries, noteEntry{file.Name(), h.Title, h.Saved})
	}
	slices.SortFunc(l.entries, func(a, b noteEntry) int { return b.saved.Compare(a.saved) })
}

func (m *Model) archiveNote(n *notebook) error {
	if n == nil || n.cancel != nil || len(n.turns) == 0 && strings.TrimSpace(n.draft) == "" {
		return errors.New("没有可保存的消息")
	}
	dir, err := m.noteRoot(true)
	if err != nil {
		return err
	}
	defer dir.Close()
	files, err := os.ReadDir(dir.Name())
	if err != nil {
		return err
	}
	if len(files) >= libraryLimit {
		return errors.New("本机存档已满，请先删除旧存档")
	}
	red := redact.Environment()
	s := savedNote{Version: 1, Header: noteHeader{Saved: time.Now()}, Draft: red.String(n.draft)}
	for _, t := range n.turns {
		s.Turns = append(s.Turns, noteTurn{red.String(t.name), red.String(t.question), red.String(t.answer), t.files})
	}
	title := s.Draft
	if len(s.Turns) > 0 {
		title = s.Turns[0].Question
	}
	s.Header.Title = limited(title, 44)
	data, err := json.Marshal(s)
	if err != nil || len(data) > noteLimit {
		return errors.New("本机存档类型或大小异常")
	}
	id := noteID(data)
	f, err := dir.OpenFile(id, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = dir.Remove(id)
		return err
	}
	return nil
}

func (m *Model) useNote(id string, remove bool) error {
	dir, err := m.noteRoot(false)
	if err != nil {
		return err
	}
	defer dir.Close()
	s, err := readNote(dir, id)
	if err != nil {
		return err
	}
	if remove {
		return dir.Remove(id)
	}
	m.newNotebook()
	n := m.research.current
	n.draft, n.isolated, n.reveal = s.Draft, true, true
	for _, t := range s.Turns {
		n.turns = append(n.turns, exchange{name: t.Name, question: t.Question, answer: t.Answer, files: t.Files})
	}
	m.page = pageResearch
	m.panels().Editor.Hidden = false
	m.research.library = noteLibrary{}
	return nil
}

// Only decode the leading summary when opening the shelf. A full library
// can contain 64 MiB of history. Validate the entire snapshot before use.
func readNoteHeader(dir *os.Root, id string) (noteHeader, error) {
	var h noteHeader
	errInvalid := errors.New("本机记录不可读")
	info, err := dir.Lstat(id)
	if err != nil || len(id) != 69 || !info.Mode().IsRegular() || info.Size() > noteLimit {
		return h, errInvalid
	}
	f, err := dir.Open(id)
	if err != nil {
		return h, err
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 4096))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return h, errInvalid
	}
	if key, err := d.Token(); err != nil || key != "Header" || d.Decode(&h) != nil || h.Saved.IsZero() {
		return h, errInvalid
	}
	return h, nil
}
