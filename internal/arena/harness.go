package arena

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed bridge.py
var harnessBridge string

var (
	errHarness   = errors.New("offline harness failed")
	modelName    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/+-]{0,199}$`)
	harnessNames = []string{"codex", "claude", "opencode"}
)

type Driver struct {
	ID     string
	Digest string
}

func (d Driver) Tag() string { return "woody-arena:" + d.ID }
func (d Driver) valid() bool {
	return slices.Contains(harnessNames, d.ID) && imageDigest.MatchString(d.Digest)
}
func (d Driver) Supports(model string) bool {
	return d.valid() && modelName.MatchString(model) && !strings.Contains(model, "..")
}

// Only local, explicitly tagged images are eligible. The link protocol never
// accepts a command line, driver image, binary path, bridge code or API URL.
func DiscoverDrivers(ctx context.Context) []Driver {
	ctx, stop := context.WithTimeout(ctx, 6*time.Second)
	defer stop()
	d, err := localDocker(ctx)
	if err != nil {
		return nil
	}
	defer os.RemoveAll(d.config)
	var found []Driver
	for _, name := range harnessNames {
		drv := Driver{ID: name}
		if drv.Digest = d.driverID(ctx, drv.Tag()); drv.valid() {
			found = append(found, drv)
		}
	}
	return found
}

func (d dockerCLI) driverID(ctx context.Context, tag string) string {
	raw, e := smallOutput(d.command(ctx, "image", "inspect", "--format", `{{.Id}} {{.Os}} {{if index .Config "Volumes"}}1{{else}}0{{end}} {{json .RepoTags}}`, tag))
	parts := strings.SplitN(raw, " ", 4)
	var tags []string
	if e != nil || len(parts) != 4 || !imageDigest.MatchString(parts[0]) || parts[1] != "linux" || parts[2] != "0" || json.Unmarshal([]byte(parts[3]), &tags) != nil || !slices.Contains(tags, tag) {
		return ""
	}
	return parts[0]
}

// Current rechecks the tag as well as pinning execution to the frozen ID.
// An administrator can remove a tag to disable future admissions.
func (drv Driver) Current(ctx context.Context) bool {
	if !drv.valid() {
		return false
	}
	d, e := localDocker(ctx)
	if e != nil {
		return false
	}
	defer os.RemoveAll(d.config)
	return d.driverID(ctx, drv.Tag()) == drv.Digest
}

func driverArgs(name, image string) []string {
	return append(containerArgs(name, image), "HOME=/tmp", "TMPDIR=/tmp", "LANG=C.UTF-8",
		"timeout", "-s", "KILL", "95", "python3", "-I", "-B", "-u", "-c", harnessBridge)
}

// A driver is a client of one fixed, text-only model grant. It cannot forward
// arbitrary requests, choose the model, supply tools, or access credentials.
type Generate func(context.Context, string) (string, error)

func (drv Driver) Invoke(ctx context.Context, model, prompt string, generate Generate) error {
	if !drv.Supports(model) || len(prompt) == 0 || len(prompt) > 32000 || !utf8.ValidString(prompt) || generate == nil {
		return errHarness
	}
	return drv.session(ctx, false, func(ctx context.Context, in io.Writer, out io.Reader) error {
		return drv.exchange(ctx, model, prompt, generate, in, out)
	})
}

func (drv Driver) session(ctx context.Context, autonomous bool, exchange func(context.Context, io.Writer, io.Reader) error) error {
	lifetime := 100 * time.Second
	if autonomous {
		lifetime = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, lifetime)
	defer cancel()
	d, err := localDocker(ctx)
	if err != nil {
		return errHarness
	}
	defer os.RemoveAll(d.config)
	if d.driverID(ctx, drv.Tag()) != drv.Digest || ctx.Err() != nil {
		return errHarness
	}
	name := "woody-driver-" + strings.ToLower(rand.Text())
	create, done := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	args := driverArgs(name, drv.Digest)
	if autonomous {
		args = append(containerArgs(name, drv.Digest), "HOME=/tmp", "TMPDIR=/tmp", "LANG=C.UTF-8", "timeout", "-s", "KILL", "295", "python3", "-I", "-B", "-u", "-c", autonomousBridge)
	}
	id, err := smallOutput(d.command(create, args...))
	done()
	if err != nil || !imageDigest.MatchString("sha256:"+id) {
		return errHarness
	}
	success := false
	defer func() {
		if !success {
			cleanup, finish := context.WithTimeout(context.Background(), 5*time.Second)
			defer finish()
			_ = d.command(cleanup, "rm", "--force", "--volumes", id).Run()
		}
	}()
	cmd := d.command(ctx, "start", "--attach", "--interactive", id)
	in, err := cmd.StdinPipe()
	if err != nil {
		return errHarness
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return errHarness
	}
	defer out.Close()
	if cmd.Start() != nil {
		return errHarness
	}
	// A misbehaving bridge cannot keep the host blocked on either pipe.
	closePipes := context.AfterFunc(ctx, func() { _ = in.Close(); _ = out.Close() })
	defer closePipes()
	err = exchange(ctx, in, out)
	_ = in.Close()
	if err != nil {
		cancel()
	}
	waited := cmd.Wait()
	if err != nil {
		return err
	}
	if waited != nil || ctx.Err() != nil {
		return errHarness
	}
	success = true
	return nil
}

func readFrame(scanner *bufio.Scanner, v any) bool {
	if !scanner.Scan() || !utf8.Valid(scanner.Bytes()) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(scanner.Bytes()))
	dec.DisallowUnknownFields()
	return dec.Decode(v) == nil && dec.Decode(new(any)) == io.EOF
}

func (drv Driver) exchange(ctx context.Context, model, prompt string, generate Generate, in io.Writer, out io.Reader) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	enc := json.NewEncoder(in)
	enc.SetEscapeHTML(false)
	if enc.Encode(map[string]string{"harness": drv.ID, "model": model, "prompt": prompt}) != nil {
		return errHarness
	}
	scan := bufio.NewScanner(out)
	scan.Buffer(nil, 256<<10)
	var req struct{ System, Prompt string }
	if !readFrame(scan, &req) || req.Prompt != prompt || strings.TrimSpace(req.System) == "" || len(req.System) > 4096 || strings.ContainsRune(req.System, 0) || ctx.Err() != nil {
		return errHarness
	}
	reply, err := generate(ctx, req.System)
	if err != nil {
		return err
	}
	if ctx.Err() != nil || len(reply) > 128<<10 || strings.TrimSpace(reply) == "" || !utf8.ValidString(reply) || enc.Encode(map[string]string{"text": reply}) != nil {
		return errHarness
	}
	var end struct{ Result string }
	if !readFrame(scan, &end) || strings.TrimSpace(end.Result) != strings.TrimSpace(reply) || scan.Scan() || scan.Err() != nil {
		return errHarness
	}
	return nil
}
