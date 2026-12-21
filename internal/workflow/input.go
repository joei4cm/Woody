package workflow

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

const maxInputBytes = 8 << 20

// ImportInput accepts user-selected images and PCM audio. ImportMedia assigns
// a fresh name and normalizes images to PNG before they enter the library.
func ImportInput(dir *os.Root, data []byte) (string, error) {
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/webp":
	case "audio/wave", "audio/wav", "audio/x-wav":
		mime = "audio/wav"
	default:
		return "", ErrOutput
	}
	name, stored, err := ImportMedia(dir, mime, data)
	if err != nil {
		return "", err
	}
	// A compressed photo can exceed the adapter limit after conversion.
	if len(stored) > maxInputBytes {
		if err := Remove(dir, name); err != nil {
			return "", err
		}
		return "", ErrOutput
	}
	return name, nil
}

// Input revalidates the actual bytes sent to an adapter on every use.
func Input(dir *os.Root, name string) (string, []byte, error) {
	if !MediaName(name) {
		return "", nil, ErrStore
	}
	ext := filepath.Ext(name)
	if ext != ".png" && ext != ".wav" {
		return "", nil, ErrOutput
	}
	data, err := readRegular(dir, name, maxInputBytes)
	if err != nil {
		return "", nil, ErrStore
	}
	if ext == ".wav" {
		if !pcmWave(data) {
			return "", nil, ErrOutput
		}
		return "audio/wav", data, nil
	}
	if !bytes.HasSuffix(data, []byte("\x00\x00\x00\x00IEND\xae\x42\x60\x82")) {
		return "", nil, ErrOutput
	}
	if _, err := picture("image/png", data); err != nil {
		return "", nil, err
	}
	return "image/png", data, nil
}

// readRegular accepts a validated leaf name. Match the open handle to the
// original directory entry before reading, even in a shared library.
func readRegular(dir *os.Root, name string, limit int64) ([]byte, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, ErrStore
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, ErrStore
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, ErrStore
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != info.Size() {
		return nil, ErrStore
	}
	return data, nil
}
