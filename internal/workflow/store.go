package workflow

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const MaxText = 256 << 10

var namePattern = regexp.MustCompile(`^Woody-[0-9]{8}-[0-9]{6}-[A-Z2-7]{12}\.(md|ics|png|mp4|wav|job)$`)
var ErrStore = errors.New("workflow storage failed")

func Recent(dir *os.Root) ([]string, error) {
	list, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, file := range list {
		if file.Type().IsRegular() && namePattern.MatchString(file.Name()) {
			names = append(names, file.Name())
		}
	}
	slices.Reverse(names)
	return names, nil
}

func Read(dir *os.Root, name string) ([]byte, error) {
	if !namePattern.MatchString(name) {
		return nil, ErrStore
	}
	limit := int64(MaxText)
	switch filepath.Ext(name) {
	case ".png", ".wav":
		limit = MaxPNG
	case ".mp4":
		limit = MaxMP4
	case ".job":
		limit = 1024
	}
	fi, err := dir.Lstat(name)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, ErrStore
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, ErrStore
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, ErrStore
	}
	return data, nil
}

func filename(ext string) string {
	return "Woody-" + time.Now().Format("20060102-150405") + "-" + rand.Text()[:12] + ext
}

func write(dir *os.Root, name string, b []byte) error {
	tmp := rand.Text() + ".part"
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return ErrStore
	}
	defer dir.Remove(tmp)
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if closed := f.Close(); err != nil || closed != nil {
		return ErrStore
	}
	// Publish without replacing a file created concurrently by another host UI.
	if dir.Link(tmp, name) != nil {
		return ErrStore
	}
	return nil
}

func Save(dir *os.Root, ext string, data []byte) (string, error) {
	if (ext != ".md" && ext != ".ics") || len(data) > MaxText || len(data) == 0 {
		return "", ErrStore
	}
	name := filename(ext)
	return name, write(dir, name, data)
}

// Only the acknowledgement and output type survive a restart. Neither
// prompts nor source paths are needed to resume an existing operation.
func Remember(dir *os.Root, j Job) (string, error) {
	if !idPattern.MatchString(j.ID) {
		return "", ErrJob
	}
	data, _ := json.Marshal(j)
	name := filename(".job")
	return name, write(dir, name, data)
}

func (e Engine) Collect(ctx context.Context, dir *os.Root, name string) (string, error) {
	data, err := Read(dir, name)
	var job Job
	if err != nil || filepath.Ext(name) != ".job" || json.Unmarshal(data, &job) != nil {
		return "", ErrStore
	}
	for delay := time.Second; ; delay = min(10*time.Second, delay*2) {
		b, err := e.Result(ctx, job)
		if err != nil {
			return "", err
		}
		if b != nil {
			ext := ".png"
			if job.Video {
				ext = ".mp4"
			}
			dest := strings.TrimSuffix(name, ".job") + ext
			if err = write(dir, dest, b); err != nil {
				return "", err
			}
			dir.Remove(name)
			return dest, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(delay):
		}
	}
}

func Remove(dir *os.Root, name string) error {
	if !namePattern.MatchString(name) {
		return ErrStore
	}
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return ErrStore
	}
	if err := dir.Remove(name); err != nil {
		return err
	}
	if MediaName(name) {
		if records, err := openVersions(dir); err == nil {
			_ = records.Remove(name + ".parent")
			records.Close()
		}
	}
	return nil
}

// Block reads only a previously admitted immutable output. Never follow a
// link substituted for a library entry or read more than a single block.
func Block(dir *os.Root, name string, size, offset, count int) ([]byte, error) {
	if !namePattern.MatchString(name) || filepath.Ext(name) == ".job" || offset < 0 || offset >= size || size > MaxMP4 || count < 1 || count > 1<<20 {
		return nil, ErrStore
	}
	st, err := dir.Lstat(name)
	if err != nil || !st.Mode().IsRegular() || st.Size() != int64(size) {
		return nil, ErrStore
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, ErrStore
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return nil, ErrStore
	}
	data := make([]byte, min(size-offset, count))
	if _, err := f.ReadAt(data, int64(offset)); err != nil {
		return nil, ErrStore
	}
	return data, nil
}
