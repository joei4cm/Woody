# Woody

Woody is an agent-centered development environment (Agent ADE): one native desktop window where you talk with AI agents, organize work into projects and workgroups, dispatch tasks, review agent changes against a concurrent-edit-protected baseline, and deliver the result — while your own edits to the same repository stay protected.

> **Status: internal Alpha.** Core flows are implemented and tested; several capabilities are honest placeholders or not built yet. The sections below say exactly which is which. No project license has been chosen yet — see [License](#license).

**中文概述**：Woody 是一个以 Agent 为中心的开发环境。原生单窗口（Go + [mygo](https://github.com/egoist/mygo)，非 WebView）承载完整流程：与个性化 Agent 成员对话、按项目/工作组组织任务、协作看板查看进度、代码交付与验收。全程带并发编辑保护——Agent 停止或回退时，你同时改过的文件永远不会被覆盖，冲突会显式上报并阻断重试。图像/视频等多模态交付、多 Agent 并行执行尚未实现，界面中如实标注为占位。

## Screenshots

Real captures of the native window. These were taken in fixture mode: the sample data on screen is scripted demo data, and the window labels it as such.

| Main conversation | Collaboration board | Delivery |
| --- | --- | --- |
| ![dm light](docs/screenshots/v51-1280-dm-light.png) | ![board dark](docs/screenshots/v51-1280-board-dark.png) | ![delivery light](docs/screenshots/v51-1280-delivery-light.png) |

More states (review, conflict, provider/settings, new-workgroup dialog, empty states, 1024-width, dark variants) live in [`docs/screenshots/`](docs/screenshots/).

## What works today (implemented and tested)

### Conversational agent runs with concurrent-edit protection

- Task lifecycle: planned → running → reviewing → kept / reverted / failed / cancelled, driven entirely by an event stream.
- Baseline and footprint: every run snapshots the worktree. On failure, cancel, or revert, only paths the task itself touched are restored. A file you edited while the agent worked is never overwritten: it is reported in `conflict_files[]` with `workspace_dirty: true`, and it sets a stop-gate that blocks drafting and retrying until you resolve it explicitly.
- Write attribution: when an agent runs as a traced subprocess (opt-in `SubprocessAgent` interface), its disk writes are paired with the events that explain them. A run with no process boundary never claims disk writes, so pure user edits survive a revert intact and are named in `changes.reverted.preserved_files`.
- Torn-write safety: a truncate-then-write observed mid-flight cannot cause a false conflict; complete event-time snapshots reconcile safely, and deleted files are not resurrected.
- A failing test keeps the change in `reviewing` for your decision. Only an explicit keep leaves changes in the worktree — none of these paths ever creates a git commit.

### Real CLI agents

- Discovery of local CLIs (`claude`, `codex`, `agy`, `pi`) with login status (`missing`, `installed_unverified`, `not_logged_in`, `ready`).
- `claude -p` headless runs with stream-json output. Every launch appends a redacted record to `woody-trace.jsonl`: agent name, redacted command, session id, event-type counts, exit code, duration. Token values are never written; a configured custom endpoint is recorded as configured, not as its URL.

### Projects, workgroups, personalized agents

- Local registry (JSON on disk) of projects, workgroups, members, and tasks, with project/workgroup/assignee metadata and update timestamps.
- Personalized members: stable id, display name, personality, specialty, skills, provider/model binding, system prompt; create / edit / disable / delete with confirmation. Existing pre-v5.1 records still load.
- Avatars: 30 bundled offline SVG avatars (five Winkfold packs, MIT — upstream `LICENSE` and `NOTICE` preserved), deterministic auto-pick by member id, and an initial-letter fallback. Nothing is fetched remotely.

### Collaboration board and delivery

- Board: a kanban view (待办 / 进行中 / 待验收 / 已交付 / 已收尾) over the task registry — a faithful mirror that keeps each card's real status visible.
- Delivery: live code-review state (task description, state pill, review file list, test status, jump to review) plus closed-task history from the registry.
- Dispatch: assigning a task to a workgroup or member is recorded as real registry metadata; execution is single-writer — one task runs on one selected agent.

### Providers

- Offline models.dev catalog cache (`internal/provider/catalog.json`) with a small built-in fallback.
- Configured provider agents are local JSON records: `provider_id`, `model_id`, `configured_key_bool`, prompt fields. The key value is never stored and never logged.

## Honest placeholders and known limits

| Area | State |
| --- | --- |
| Image / video delivery | Labeled placeholder in the UI (占位 · 第二批). Not implemented. |
| Non-LLM modality routes (VLM / Omni / image-gen / video-gen) | Configuration slots only; no real calls. |
| Multi-agent fan-out, handoff chains between agents | Not implemented; execution is single-writer. |
| Spatial pin canvas, kanban card dragging | Not implemented. |
| Custom avatar images, full avatar object schema, AvatarStack | Not implemented; the bundled 30-piece set only. |
| Project asset-folder material binding | Registry entry only; no binding workflow. |
| Project license | Not chosen yet. |

The design line and per-feature verification logs are in [`docs/design-v51.md`](docs/design-v51.md) (and the earlier `docs/design-v*.md` revisions).

## Getting started

Requirements:

- Go **1.27.3+** (`go.mod` pins the 1.27 line)
- Linux with an X11 display (the tested platform; the UI is native mygo — no webview, no Node)
- Any small git repository to work on

Clone and run the window:

```sh
git clone https://github.com/joei4cm/Woody
cd Woody
go run ./cmd/woody-ui
```

Fixture mode shows the scripted fake agent and demo data, visibly labeled as such inside the window:

```sh
go run ./cmd/woody-ui --fixture    # or WOODY_FIXTURE=1
```

Single-screen captures (used for all screenshots in this repo):

```sh
go run ./cmd/woody-ui --shot board --dark --width 1280 --height 800 --out board.png
```

### Headless walkthrough (scripted agent — no provider involved)

Prepare a scratch repository:

```sh
rm -rf /tmp/woody-fixture
cp -r testdata/tiny /tmp/woody-fixture
cd /tmp/woody-fixture && git init -q && git add -A \
  && git -c user.email=you@example.com -c user.name=you commit -qm init
```

Keep a successful change:

```sh
WOODY_FAKE_AGENT=happy go run ./cmd/woody-headless run /tmp/woody-fixture "add Sub" --keep
# last line: state kept — add.go now contains func Sub, with the event stream printed above
```

Revert restores the baseline exactly (re-create the fixture first, then):

```sh
WOODY_FAKE_AGENT=happy go run ./cmd/woody-headless run /tmp/woody-fixture "add Sub" --revert
# last lines: state reverted / baseline_equal true
```

A failing test stays in review (fresh fixture again):

```sh
WOODY_FAKE_AGENT=fail_test go run ./cmd/woody-headless run /tmp/woody-fixture "break Add"
# ends at: state reviewing, with test.finished exit_code 1
```

`WOODY_FAKE_AGENT` values: `happy` adds `Sub` and passes; `fail_test` breaks `Add`, reports the failing test, and stays in `reviewing`; `fail_agent` writes a broken file and exits non-zero — the baseline is restored on its own.

Discover local CLIs:

```sh
go run ./cmd/woody-headless discover
```

## Verification

```sh
go build ./...
go vet ./...
go test ./...
go test -race ./internal/app ./internal/workspace
go test ./internal/perf -run TestBench -v    # prints the timing report
```

All green under Go 1.27.x at the time of writing.

## Privacy

- Provider credentials are stored as booleans; the key value is never stored and never logged.
- Trace records are redacted: a custom endpoint appears as configured, never as its URL.
- The scripted-agent and fixture flows make no provider calls. Nothing in this repo's tests calls a real provider.

## Repository layout

| Path | What it is |
| --- | --- |
| `cmd/woody-ui` | The native desktop window |
| `cmd/woody-headless` | Headless runner: `run` / `discover` / `providers`, JSON event stream on stdout |
| `cmd/woody-measure`, `cmd/woody-promptcheck` | Measurement and prompt checks |
| `internal/core` | Session and task state machine, assignment metadata |
| `internal/baseline` | Concurrent-edit footprint: write attribution, conflict gate, restore |
| `internal/agent`, `internal/runner` | Agent interface; real CLI runner (stream-json) |
| `internal/fakeagent` | Scripted agent for tests and fixture mode |
| `internal/provider` | Offline models.dev catalog; provider records with boolean credentials |
| `internal/redact` | Scrubs tokens and endpoints from logs |
| `internal/workspace` | Local registry: projects, workgroups, members, tasks |
| `internal/discover` | Local CLI agent discovery |
| `internal/app` | The native UI, avatars, brand and icon assets |
| `docs/` | Design docs (v2 → v5.1), performance notes, screenshots |

## Third-party

- [mygo](https://github.com/egoist/mygo) — MIT.
- Winkfold sample avatars (`internal/app/assets/avatars/winkfold/`) — MIT; the upstream `LICENSE` and `NOTICE` are bundled alongside the assets.
- `golang.org/x/*` modules — BSD-style licenses, per their sources (see `go.sum`).

## License

No project license has been chosen yet. Until one is added, all rights are reserved by default; bundled third-party assets remain under their own licenses listed above.

## Contributing

This is an internal Alpha: data formats and behavior will change without notice. Issues and discussion are welcome. For code changes, please open an issue first — the honesty tables above describe what is intentionally not built yet.
