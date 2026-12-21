// Package upgrade discovers official builds. It never executes a download.
package upgrade

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const Page = "https://github.com/joei4cm/Woody/releases"
const feed = "https://api.github.com/repos/joei4cm/Woody/releases?per_page=50"
const maxSize = 512 << 20

// CI stamps these values from the app manifests and the checked-out commit.
var version = "0.0.1"
var revision string
var invalid = errors.New("invalid release")
var filename = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]+$`)
var tagPattern = regexp.MustCompile(`^(v[0-9]+\.[0-9]+\.[0-9]+)(?:_([0-9a-f]{6}))?$`)

func Current() string {
	sha := revision
	if info, ok := debug.ReadBuildInfo(); ok && sha == "" {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				sha = s.Value
			}
		}
	}
	tag := "v" + version
	if len(sha) >= 6 {
		tag += "_" + sha[:6]
	}
	return tag
}

type Asset struct {
	Name   string
	Size   int64
	Digest string
	URL    string `json:"browser_download_url"`
}

type release struct {
	Tag        string    `json:"tag_name"`
	Date       time.Time `json:"published_at"`
	Draft      bool
	Prerelease bool
	Assets     []Asset
}

type Result struct {
	Tag   string
	Asset Asset
}

func packages(product, platform, arch, v string) []string {
	if product != "woody" && product != "bullseye" || arch != "amd64" && arch != "arm64" {
		return nil
	}
	names := []string{product}
	if product == "woody" {
		names = append(names, "woody-ui")
	}
	var options []string
	for _, name := range names {
		switch platform {
		case "linux":
			options = append(options, name+"-"+v+"-linux-"+arch+".tar.gz")
		case "windows":
			options = append(options, name+"-setup-"+v+"-"+arch+".exe")
		case "darwin":
			options = append(options, name+"-"+v+".dmg")
		case "android":
			if name == "bullseye" && arch == "arm64" {
				options = append(options, name+"-"+v+".apk")
			}
		}
	}
	return options
}

func choose(items []release, current, product, platform, arch string, preview bool) (Result, error) {
	local := tagPattern.FindStringSubmatch(current)
	if local == nil || !semver.IsValid(local[1]) {
		return Result{}, invalid
	}
	var date time.Time
	for _, r := range items {
		if !r.Draft && r.Tag == current {
			date = r.Date
		}
	}
	var best release
	highest := local[1]
	for _, r := range items {
		match := tagPattern.FindStringSubmatch(r.Tag)
		if r.Draft || r.Prerelease && !preview || r.Tag == current || match == nil || !semver.IsValid(match[1]) || r.Date.IsZero() {
			continue
		}
		// Two hashes do not order builds. Do not downgrade a development
		// checkout or guess when its matching release is outside the feed.
		if match[1] == local[1] && (date.IsZero() || !r.Date.After(date)) {
			continue
		}
		if cmp := semver.Compare(match[1], highest); cmp > 0 || cmp == 0 && r.Date.After(best.Date) {
			best, highest = r, match[1]
		}
	}
	result := Result{Tag: best.Tag}
	for _, name := range packages(product, platform, arch, strings.TrimPrefix(highest, "v")) {
		for _, a := range best.Assets {
			if a.Name == name && a.valid(best.Tag) {
				result.Asset = a
				return result, nil
			}
		}
	}
	return result, nil
}

func (a Asset) valid(tag string) bool {
	hash, ok := strings.CutPrefix(a.Digest, "sha256:")
	b, err := hex.DecodeString(hash)
	return ok && err == nil && len(b) == sha256.Size && tagPattern.MatchString(tag) &&
		a.Size > 0 && a.Size <= maxSize && filename.MatchString(a.Name) &&
		a.URL == Page+"/download/"+tag+"/"+a.Name
}

func get(ctx context.Context, url string, timeout time.Duration) (io.ReadCloser, error) {
	client := http.Client{Timeout: timeout, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.Scheme != "https" || r.URL.User != nil || r.URL.Host != "release-assets.githubusercontent.com" {
			return invalid
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, invalid
	}
	return resp.Body, nil
}

func Check(ctx context.Context, product, platform, arch string, preview bool) (Result, error) {
	body, err := get(ctx, feed, 15*time.Second)
	if err != nil {
		return Result{}, err
	}
	defer body.Close()
	const size = 6 << 20
	data, err := io.ReadAll(io.LimitReader(body, size+1))
	var items []release
	if err != nil || len(data) > size || json.Unmarshal(data, &items) != nil || items == nil {
		return Result{}, invalid
	}
	return choose(items, Current(), product, platform, arch, preview)
}

func (r Result) Download(ctx context.Context) (string, error) {
	if !r.Asset.valid(r.Tag) {
		return "", invalid
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	body, err := get(ctx, r.Asset.URL, 10*time.Minute)
	if err != nil {
		return "", err
	}
	defer body.Close()
	return r.save(ctx, filepath.Join(home, "Downloads"), body)
}

func (r Result) save(ctx context.Context, parent string, body io.Reader) (string, error) {
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(parent, "Woody-Update-")
	if err != nil {
		return "", err
	}
	tmp := filepath.Join(dir, ".partial")
	dest := filepath.Join(dir, r.Asset.Name)
	defer os.Remove(dir)
	defer os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	n, readErr := io.Copy(io.MultiWriter(f, hash), io.LimitReader(body, r.Asset.Size+1))
	if f.Close() != nil || readErr != nil || n != r.Asset.Size || ctx.Err() != nil || fmt.Sprintf("sha256:%x", hash.Sum(nil)) != r.Asset.Digest {
		return "", invalid
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return dest, nil
}
