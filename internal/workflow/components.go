package workflow

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"woody/internal/redact"
)

// Components contain only inert templates. A saved component must round trip
// without changing the receiving canvas or carrying a file or device grant.
type Component struct {
	Name, Template string
}
type ComponentLibrary []Component

const componentFile = "components.json"
const libraryLimit = 4 << 20

func (l ComponentLibrary) Valid() bool {
	if len(l) > 48 {
		return false
	}
	safe := redact.Environment()
	total := 0
	for i, v := range l {
		total += len(v.Template)
		if total > libraryLimit || !utf8.ValidString(v.Name) || v.Name == "" || strings.TrimSpace(v.Name) != v.Name || strings.IndexFunc(v.Name, unicode.IsControl) >= 0 || utf8.RuneCountInString(v.Name) > 64 || safe.String(v.Name) != v.Name || safe.String(v.Template) != v.Template {
			return false
		}
		if _, err := ParseTemplate(v.Template); err != nil {
			return false
		}
		for _, old := range l[:i] {
			if strings.EqualFold(old.Name, v.Name) {
				return false
			}
		}
	}
	b, err := json.Marshal(l)
	return err == nil && len(b) <= libraryLimit
}

// Persist the candidate first. A failed write cannot replace the open
// library or make a failed deletion look successful.
func (l *ComponentLibrary) Change(name, raw string, save func(ComponentLibrary) error) error {
	name = strings.TrimSpace(name)
	i := slices.IndexFunc(*l, func(v Component) bool { return strings.EqualFold(v.Name, name) })
	next := slices.Clone(*l)
	if raw == "" {
		if i < 0 {
			return ErrPlan
		}
		next = slices.Delete(next, i, i+1)
	} else {
		if i >= 0 {
			return ErrPlan
		}
		next = slices.Insert(next, 0, Component{name, raw})
	}
	if !next.Valid() {
		return ErrPlan
	}
	if save != nil && save(next) != nil {
		return ErrStore
	}
	*l = next
	return nil
}

func ReadLibrary(dir *os.Root) (ComponentLibrary, error) {
	st, err := dir.Lstat(componentFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > libraryLimit {
		return nil, ErrStore
	}
	f, err := dir.Open(componentFile)
	if err != nil {
		return nil, ErrStore
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, libraryLimit+1))
	var list ComponentLibrary
	if err != nil || len(data) > libraryLimit || json.Unmarshal(data, &list) != nil || !list.Valid() {
		return nil, ErrStore
	}
	return list, nil
}
func (l ComponentLibrary) Save(dir *os.Root) error {
	if !l.Valid() {
		return ErrPlan
	}
	b, err := json.Marshal(l)
	if err != nil {
		return ErrStore
	}
	tmp := rand.Text() + ".stage"
	if err := write(dir, tmp, b); err != nil {
		return err
	}
	if dir.Rename(tmp, componentFile) != nil {
		dir.Remove(tmp)
		return ErrStore
	}
	return nil
}
