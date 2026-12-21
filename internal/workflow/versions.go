package workflow

import (
	"errors"
	"os"
	"slices"
)

const versionDir = ".versions"
const maxVersions = 128

// Keep parent records outside Recent. Never redirect a metadata write via
// a symlink in the library, even one pointing to another local directory.
func openVersions(dir *os.Root) (*os.Root, error) {
	info, err := dir.Lstat(versionDir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrStore
	}
	records, err := dir.OpenRoot(versionDir)
	if err != nil {
		return nil, ErrStore
	}
	opened, err := records.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		records.Close()
		return nil, ErrStore
	}
	return records, nil
}

// RecordParent links a new output to its source. The same source can have
// many edits, but write publishes each child's record only once.
func RecordParent(dir *os.Root, child, parent string) error {
	if !MediaName(child) || !MediaName(parent) || child == parent {
		return ErrStore
	}
	info, err := dir.Lstat(child)
	if err != nil || !info.Mode().IsRegular() {
		return ErrStore
	}
	ancestors, err := Versions(dir, parent)
	if err != nil || slices.Contains(ancestors, child) {
		return ErrStore
	}
	if err := dir.Mkdir(versionDir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return ErrStore
	}
	records, err := openVersions(dir)
	if err != nil {
		return ErrStore
	}
	defer records.Close()
	return write(records, child+".parent", []byte(parent))
}

// Versions returns the most recent available ancestors, oldest first,
// ending with name. A deleted source leaves its descendants usable.
func Versions(dir *os.Root, name string) ([]string, error) {
	if !MediaName(name) {
		return nil, ErrStore
	}
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrStore
	}
	names := []string{name}
	records, err := openVersions(dir)
	if errors.Is(err, os.ErrNotExist) {
		return names, nil
	}
	if err != nil {
		return nil, ErrStore
	}
	defer records.Close()
	for len(names) < maxVersions {
		data, err := readRegular(records, name+".parent", 128)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		name = string(data)
		if err != nil || !MediaName(name) || slices.Contains(names, name) {
			return nil, ErrStore
		}
		info, err := dir.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil || !info.Mode().IsRegular() {
			return nil, ErrStore
		}
		names = append(names, name)
	}
	slices.Reverse(names)
	return names, nil
}
