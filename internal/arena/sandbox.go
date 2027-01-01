package arena

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"woody/internal/agent"
)

var (
	imageReference  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@-]{0,254}$`)
	imageDigest     = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
	errDocker       = errors.New("local sandbox unavailable")
	errVerification = errors.New("unsupported sandbox verification")
	errInput        = errors.New("invalid sandbox snapshot")
)

type dockerCLI struct {
	binary, host, config string
	env                  []string
}

// The selected context may refer to another computer. Resolve it locally,
// reject remote endpoints, and use a fresh empty CLI config for every run.
// In particular, Docker otherwise copies proxy credentials to each container.
func localDocker(ctx context.Context) (dockerCLI, error) {
	binary, err := exec.LookPath("docker")
	if err != nil || !filepath.IsAbs(binary) || runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(binary), ".exe") {
		return dockerCLI{}, errDocker
	}
	d := dockerCLI{binary: binary, env: []string{}}
	for _, k := range []string{"SYSTEMROOT", "WINDIR", "USERPROFILE", "HOME", "TMP", "TEMP", "TMPDIR", "XDG_RUNTIME_DIR"} {
		if val := os.Getenv(k); val != "" {
			d.env = append(d.env, k+"="+val)
		}
	}
	cmd := exec.CommandContext(ctx, binary, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
	cmd.Env = slices.Clone(d.env)
	for _, k := range []string{"DOCKER_CONFIG", "DOCKER_CONTEXT", "DOCKER_HOST"} {
		if val := os.Getenv(k); val != "" {
			cmd.Env = append(cmd.Env, k+"="+val)
		}
	}
	host, err := smallOutput(cmd)
	if err != nil || !localEndpoint(host) {
		return dockerCLI{}, errDocker
	}
	d.host = host
	d.config, err = os.MkdirTemp("", "woody-docker-")
	if err != nil {
		return dockerCLI{}, errDocker
	}
	return d, nil
}

func localEndpoint(s string) bool {
	if strings.ContainsAny(s, "\r\n\t?#") {
		return false
	}
	if runtime.GOOS == "windows" {
		pipe, ok := strings.CutPrefix(s, "npipe:////./pipe/")
		return ok && pipe != "" && !strings.ContainsAny(pipe, "/\\")
	}
	return strings.HasPrefix(s, "unix:///") && !strings.HasPrefix(s, "unix:////")
}

func (d dockerCLI) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, d.binary, append([]string{"--config", d.config, "--host", d.host}, args...)...)
	cmd.Env = d.env
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

func smallOutput(cmd *exec.Cmd) (string, error) {
	var buf bytes.Buffer
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil || buf.Len() > 4096 {
		return "", errDocker
	}
	return strings.TrimSpace(buf.String()), nil
}

// InspectImage resolves a local tag once for confirmation. A declared VOLUME
// would create writable storage outside the size-limited tmpfs, so refuse it.
func InspectImage(ctx context.Context, name string) (string, error) {
	if !imageReference.MatchString(name) {
		return "", errDocker
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := localDocker(ctx)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(d.config)
	return d.inspect(ctx, name)
}

func (d dockerCLI) inspect(ctx context.Context, name string) (string, error) {
	raw, e := smallOutput(d.command(ctx, "image", "inspect", "--format", `{{.Id}} {{.Os}} {{if index .Config "Volumes"}}1{{else}}0{{end}}`, name))
	fields := strings.Fields(raw)
	if e != nil || len(fields) != 3 || !imageDigest.MatchString(fields[0]) || fields[1] != "linux" || fields[2] != "0" {
		return "", errDocker
	}
	return fields[0], nil
}

func safePath(name string) bool {
	return fs.ValidPath(name) && len(name) <= 2048 && !strings.ContainsAny(name, "\\:\x00\r\n") &&
		!strings.Contains("/"+strings.ToLower(name)+"/", "/.git/")
}

// Rebuild the archive from plain files only. There are no links, devices,
// modes inherited from the checkout, host paths or shared writable caches.
func snapshotTar(files map[string][]byte) (*bytes.Reader, error) {
	if len(files) == 0 || len(files) > 12000 {
		return nil, errInput
	}
	size := 0
	names := make([]string, 0, len(files))
	for name, data := range files {
		if name == "." || !safePath(name) || len(data) > 64<<20-size {
			return nil, errInput
		}
		size += len(data)
		names = append(names, name)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, name := range names {
		b := files[name]
		if w.WriteHeader(&tar.Header{Name: name, Mode: 0600, Typeflag: tar.TypeReg, Size: int64(len(b))}) != nil {
			return nil, errInput
		}
		if _, err := w.Write(b); err != nil {
			return nil, errInput
		}
	}
	if w.Close() != nil {
		return nil, errInput
	}
	return bytes.NewReader(buf.Bytes()), nil
}

// The shell script is constant. Project paths and the validated command are
// only positional arguments. The in-container watchdog also survives host
// shutdown. No host directory, daemon socket, or credential is mounted.
const sandboxScript = `ulimit -v 2097152
umask 077
mkdir -p /tmp/home /tmp/project
cd /tmp/project
tar -xf -
cd "./$1"
shift
exec "$@" </dev/null`

func containerArgs(name, image string) []string {
	return []string{"create", "--rm", "--pull=never", "--no-healthcheck", "--name", name, "--interactive",
		"--network=none", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--read-only",
		"--user=65534:65534", "--workdir=/tmp", "--tmpfs=/tmp:rw,nosuid,nodev,exec,size=512m,mode=1777",
		"--log-driver=none", "--pids-limit=96", "--memory=1536m", "--memory-swap=1536m", "--cpus=2",
		// Independent limits also apply on rootless engines without cgroups.
		"--ulimit=nproc=96:96", "--ulimit=cpu=70:70",
		"--ulimit=fsize=134217728:134217728", "--ulimit=nofile=512:512", "--ulimit=core=0:0",
		"--entrypoint=/bin/sh", image, "-ec", `exec env -i PATH="$PATH" "$@"`, "woody"}
}

func sandboxArgs(name, image, dir string, argv []string) []string {
	args := append(containerArgs(name, image),
		"HOME=/tmp/home", "TMPDIR=/tmp", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOENV=off", "GOMAXPROCS=2", "GOMEMLIMIT=512MiB", "GOCACHE=/tmp/cache", "GOPATH=/tmp/go", "CGO_ENABLED=0",
		"PYTEST_DISABLE_PLUGIN_AUTOLOAD=1", "PYTHONDONTWRITEBYTECODE=1",
		"timeout", "-s", "KILL", "75", "/bin/sh", "-ec", sandboxScript, "woody", dir)
	return append(args, argv...)
}

type sandboxOutput struct {
	data     bytes.Buffer
	cancel   context.CancelFunc
	overflow bool
}

func (o *sandboxOutput) Write(p []byte) (int, error) {
	if len(p) > 4<<20-o.data.Len() {
		o.overflow = true
		o.cancel()
		return len(p), nil
	}
	return o.data.Write(p)
}

// Verify runs the original host-selected test command in a disposable
// container. A test failure has a numeric summary and a nil error. Infrastructure
// failures, empty suites and cancellations are not evidence about the agent.
func Verify(ctx context.Context, imageID string, files map[string][]byte, v agent.Verification) (bool, string, error) {
	argv, kind, dir := verificationArgs(v)
	if kind == "" || !imageDigest.MatchString(imageID) {
		return false, "", errVerification
	}
	if err := ctx.Err(); err != nil {
		return false, "", err
	}
	input, e := snapshotTar(files)
	if e != nil {
		return false, "", e
	}
	ctx, stop := context.WithTimeout(ctx, 90*time.Second)
	defer stop()
	d, e := localDocker(ctx)
	if e != nil {
		return false, "", e
	}
	defer os.RemoveAll(d.config)
	if id, e := d.inspect(ctx, imageID); e != nil || id != imageID {
		return false, "", errDocker
	}
	name := "woody-eval-" + strings.ToLower(rand.Text())
	// Creation can be slow on a cold engine. It receives no source data
	// and cannot run code. Let it finish even on cancellation so we can
	// remove its container, then recheck the grant before feeding stdin.
	if err := ctx.Err(); err != nil {
		return false, "", err
	}
	createCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	id, e := smallOutput(d.command(createCtx, sandboxArgs(name, imageID, dir, argv)...))
	done()
	if e != nil || !imageDigest.MatchString("sha256:"+id) {
		return false, "", errDocker
	}
	cmd := d.command(ctx, "start", "--attach", "--interactive", id)
	cmd.Stdin = input
	out := &sandboxOutput{cancel: stop}
	cmd.Stdout = out
	if kind == "unittest" {
		cmd.Stderr = out
	} else {
		cmd.Stderr = io.Discard
	}
	runErr := cmd.Run()
	if runErr != nil {
		// Docker can outlive its client when a run is cancelled.
		cleanup, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = d.command(cleanup, "rm", "--force", "--volumes", id).Run()
	}
	if out.overflow {
		return false, "", errDocker
	}
	if err := ctx.Err(); err != nil {
		return false, "", err
	}
	code := 0
	if runErr != nil {
		var exit *exec.ExitError
		if !errors.As(runErr, &exit) {
			return false, "", errDocker
		}
		code = exit.ExitCode()
	}
	return summarize(kind, out.data.Bytes(), code)
}
