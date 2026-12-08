# Woody

Woody is an agent IDE. This repository is the headless engineering slice plus a one-window native smoke test. It is not an internal Alpha release. Passing this slice does not make Alpha publishable.

The acceptance write-up, shared by both stages, is [`/home/michael/.orca/bots/harry/work/woody-alpha/ACCEPTANCE.md`](/home/michael/.orca/bots/harry/work/woody-alpha/ACCEPTANCE.md).

- Stage A is this slice: a scripted agent, the event stream, the baseline, and the three timings. Passing it only means the slice passed.
- Stage B is the release gate: a local agent driven from Woody, a real provider with a custom prompt, recorded first-response numbers, and the unguided walkthrough. The canvas, the board, and handing work between two agents come after this batch and are not part of the gate.

## Toolchain

Every build, test, and run uses `/snap/bin/go`, which is Go 1.27.4. `/usr/bin/go` is 1.26.8 and is not used. `go.mod` declares `go 1.27.3`, so the module stays on the 1.27 line. Commands below set `GOTOOLCHAIN=local` so the snap toolchain is the one that runs.

```sh
cd /home/michael/codes/Woody
export PATH="/snap/bin:$PATH"
export GOTOOLCHAIN=local
```

## Stage A: the headless slice

Prepare a fixture first. The script copies the tiny module, commits it, and adds an untracked `LOCAL_NOTES.txt` containing `do-not-touch`. The copy in `testdata/tiny` is what the unit tests use; the acceptance copy is the one the script reads.

```sh
/home/michael/.orca/bots/harry/work/woody-alpha/scripts/prepare-fixture.sh /tmp/woody-fixture
```

The scripted agent is selected with `WOODY_FAKE_AGENT`:

| value | what it does |
| --- | --- |
| `happy` | adds `Sub` and `TestSub`, runs `go test .`, exits 0 |
| `fail_test` | makes `Add` return `a+b+1`, leaves the edit, reports the failing test |
| `fail_agent` | writes a broken `add.go`, exits 2, emits no diff |

`fail_test` stays in `reviewing`. Keeping it takes an explicit confirmation; reverting restores the baseline. `fail_agent` and a cancel restore the baseline on their own. `LOCAL_NOTES.txt` is never touched.

```sh
export WOODY_FAKE_AGENT=happy
go run ./cmd/woody-headless run /tmp/woody-fixture "add Sub" --keep
```

The last line is `state kept`. The events on stdout, in order, include `repo.opened`, `task.started`, `task.plan_ready`, `task.step_updated`, `task.diff_ready`, `test.finished`, and `changes.kept`. `add.go` then contains `func Sub`.

```sh
/home/michael/.orca/bots/harry/work/woody-alpha/scripts/prepare-fixture.sh /tmp/woody-fixture
go run ./cmd/woody-headless run /tmp/woody-fixture "add Sub" --revert
```

The last lines are `state reverted` and `baseline_equal true`. Both edited files are back to the fixture text, and `LOCAL_NOTES.txt` still says `do-not-touch`.

```sh
WOODY_FAKE_AGENT=fail_test go run ./cmd/woody-headless run /tmp/woody-fixture "break Add"
WOODY_FAKE_AGENT=fail_agent go run ./cmd/woody-headless run /tmp/woody-fixture "break the file"
```

`fail_test` ends at `state reviewing` and prints `test.finished` with a non-zero `exit_code`. It does not print `task.failed`. `fail_agent` ends at `state failed`, prints `task.failed` with `restored: true`, and `baseline_equal true`.

### The conflict stop-gate

Failure and cancel restore only the paths the task itself touched, and the baseline snapshot holds tracked and untracked files alike. A touched file that was changed again after the agent stopped — a concurrent user write — is never overwritten: it stays as the user left it, is reported in `conflict_files[]` with `workspace_dirty: true`, and sets a stop-gate. While the gate is set, drafting and re-running a task are refused (headless prints `retry_blocked true`); the user resolves the conflict, `ResolveConflicts` re-captures the current tree as the new baseline, and only then can a task start again. Paths the task never touched keep the user's edits, including untracked files. A failing test still stays in `reviewing` and triggers no restore.

Nothing on these paths creates a git commit. Keeping a change leaves it in the worktree.

### Tests

```sh
go build ./...
go vet ./...
go test ./...
```

All three are green under Go 1.27.4. The core tests cover the happy path, a revert that keeps a pre-existing dirty edit, `fail_test`, `fail_agent`, a cancel after a partial write, a second task being refused, the same-file conflict on failure, cancel, and revert (the user's write is kept, `conflict_files` and `workspace_dirty` are reported, retry is refused until resolve), and a clean failure restore that leaves the user's untracked edits and new files alone.

### The three timings

```sh
go test ./internal/perf -run TestBench -v
```

The test prints three lines and does not fail on a duration:

```text
repo.open 7 ms
diff.present 4 ms
agent.first_progress 0 ms
window.interactive N/A (headless measurement; the window smoke is cmd/woody-ui)
```

Those numbers are from one run on this machine (`Linux 7.0.0-48-generic`, `go version go1.27.4 linux/amd64`, the command above). `agent.first_progress` is sub-millisecond because the scripted plan returns immediately. They are a record, not a limit.

`repo.open` is from the open call to `repo.opened`. `diff.present` is the time to build the unified diff after the run. `agent.first_progress` is from the plan call to `task.plan_ready`. This run is headless, so `window.interactive` is not part of it.

`WOODY_PERF=1` makes `woody-headless` write `woody-perf.json` in the working directory before it returns. The file is the JSON form of `Snapshot()`: an array of `{name, elapsed_ms}`. Go 1.27.4 has no exported exit hook, so the file is written by the command itself rather than by one.

## The window

```sh
GOTOOLCHAIN=local /snap/bin/go run ./cmd/woody-ui
```

Run it with `DISPLAY=:0`. No xvfb. The window is native mygo UI (package `ui`, not a webview). It opens a repository, lists the local agents, takes a task through plan, run, review and keep or revert, and has a provider page for the models.dev catalog and a system prompt. `WOODY_PERF=1` writes `woody-perf.json`, including `window.interactive`, before it returns.

`--shot dm --out f.png` draws one fixed screen and saves it, for the shots under `docs/screenshots`. The names are `dm`, `review`, `conflict`, `provider` and `stream`; `--dark` draws the dark appearance.

How the window was measured, and the numbers before and after the list change, are in [`docs/perf.md`](docs/perf.md).

## Local agents

```sh
go run ./cmd/woody-headless discover
```

Prints one JSON object per CLI (`claude`, `codex`, `agy`, `pi`) with `id`, `name`, `binary_path`, `version`, `status`, and `detection`. `status` is `missing`, `installed_unverified`, `not_logged_in`, or `ready`. `installed_unverified` means the binary is there but the probe could not tell whether anyone is signed in; a DM is still allowed. `configured_key_bool` is not used here.

```sh
go run ./cmd/woody-headless run /tmp/woody-fixture "add Sub" --agent claude --keep
```

This runs `claude -p` headless in the fixture, with `--output-format stream-json`. Each launch is appended to `woody-trace.jsonl`: agent name, redacted command, session id, event-type counts, exit code, and duration. A token value is never written. `ANTHROPIC_BASE_URL` is recorded as `自定义端点已配置`, not as the URL.

## Providers

The catalog cache is `internal/provider/catalog.json`, fetched from models.dev and trimmed to id, name, env, and models. It is the offline fallback. `Builtin()` is a smaller fallback with the Anthropic entry only, used when no cache is loaded.

```sh
WOODY_CATALOG=internal/provider/catalog.json go run ./cmd/woody-headless providers
```

`configured_key_bool: true` means a credential was found in the environment. It does not mean the endpoint answered. Whether it answers is only known from a real call.

A configured provider agent is a local JSON file (`list`, `save`, `delete` on `provider.Store`). The record holds `provider_id`, `model_id`, `configured_key_bool`, `prompt_id`, `prompt_name`, and `system_prompt`. The key itself is not stored and not logged.

## Not done

- No real Neon call. There is no Neon credential, and none is invented.
- Stage B's unguided walkthrough, the five-person timing, and the same-file conflict check on a live session are not done. The conflict stop-gate itself is implemented headlessly with behavior tests (see "The conflict stop-gate" above); what Stage B still owes is watching it work on a real session.
- The canvas, the board, and a handoff between two agents are fields on the task (`source`, `handoff`, `writeback`) and are not implemented.
