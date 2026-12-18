# Woody

[![CI](https://github.com/joei4cm/Woody/actions/workflows/ci.yml/badge.svg)](https://github.com/joei4cm/Woody/actions/workflows/ci.yml)

Woody is an agent-centered development environment: a native desktop app where you run AI coding agents on a real repository, review their changes as diffs with tests, and keep or revert them — while concurrent edits of your own are detected and never overwritten.

Woody 以 Agent 为中心：在一个原生桌面窗口里把编码任务交给 AI Agent，按 diff 与测试结果验收，Agent 停止或回退时你同时改过的文件不会被覆盖，冲突显式上报。Go + [mygo](https://github.com/egoist/mygo) 实现，无 WebView。

**Status: internal Alpha.** The run, review and recovery flows have local regression coverage. Several visible features are deliberate placeholders — see [Status](#status). No project license has been chosen yet.

## Workspace tour

[iOS 和 Android 锁屏通知、审批与任务跳转](docs/ux-polish/mobile-push.md)

[后台运行、登录自启、Linux 服务与长期信任](docs/ux-polish/resident-host.md)

[手机离线后的跨主机协作、自动分配与恢复](docs/ux-polish/host-pool.md)

[跨主机对话、项目依赖、大文件交付与验收](docs/ux-polish/distributed-delivery.md)

[GitHub Issue、多 Agent 分工、Worktree、PR 与 CI 审查](docs/ux-polish/issue-delivery.md)

[跨项目会话、项目工作流与面板布局](docs/ux-polish/viewsets.md)

[多台主机与手机、平板、桌面端配对指南](docs/ux-polish/devices.md)

[成员模型、连续私聊、头脑风暴与项目扩展](docs/ux-polish/workbench.md)

[协作画布与模块分工](docs/ux-polish/flow.md) · [连线与执行状态演示 · 11.5 秒](docs/ux-polish/flow.mp4)

[Pal、消息操作与自动接力](docs/ux-polish/pals-and-relay.md) · [V0.8 与 V0.9 · 成员接入与群聊](docs/ux-polish/gateways-and-rooms.md) · [工作组并行协作与提示词](docs/ux-polish/teams.md) · [V0.6 与 V0.7 使用指南](docs/ux-polish/workflow.md) · [早期界面中文导览 · 64 秒](docs/ux-polish/woody-tour.mp4) · [UX 变更文档与快捷键](docs/ux-polish/README.md)

Use the palette in the top bar to choose Forest, Ocean, Dunes or Starry Night. Each supports light, dark and system appearance. Your selection is saved locally.

![Nature themes](docs/ux-polish/picker.png)

These captures use the native mygo renderer and labeled fixture data. The tour runs the scripted agent against a temporary Git repository.

| Plan confirmation | Collaboration board | File review |
| --- | --- | --- |
| ![Plan](docs/ux-polish/dm.png) | ![Task details](docs/ux-polish/detail.png) | ![Focused review](docs/ux-polish/night.png) |

Previous versions are archived in [docs/screenshots](docs/screenshots/).

## Status

Implemented and tested:

- [Woody Companion](docs/ux-polish/devices.md) for multi-host chat, group discussions, task graphs, execution, review and member settings. Sharing is off by default. **New pairing codes grant full workbench access, including keep and revert, unless you select read-only before generating a code.**
- Searchable model picker with on-demand endpoint discovery and temporary overrides for private questions and plans
- Independent brainstorming with a synthesis turn and editable task assignments on the canvas
- [Project extensions](docs/ux-polish/workbench.md) with declarative plugin manifests, Skill and prompt previews, and manual MCP tool calls over stdio or Streamable HTTP. **Only trust known servers. Listing tools over stdio launches a program with your user permissions.**
- A visual workspace to assign modules, wire dependencies, run independent branches in parallel and follow live handoffs
- Editable relays with optional planning and review, one to four implementation steps, and opt-in failover to approved providers or local CLI harnesses. Each replacement starts from completed work in a fresh worktree.
- Per-member API and local CLI settings, streaming replies, usage estimates and opt-in edits to approved files
- Workgroup discussions with mentions, quotes, facilitated summaries, optional local history and conversion to reviewable task plans
- Group execution with per-task Git worktrees, dependency handoffs, scoped changes and a shared review. Up to three workers can run concurrently.
- Phase-specific prompts, reusable role instructions and offline preview in the member editor
- Per-project and per-member conversations, explicit references, read-only questions and editable plans
- Optional [local conversation and review saves](docs/ux-polish/workflow.md#离开前保存重启后继续) with draft isolation, history search and checkout validation on resume
- Review feedback with diff quotes and test output, round comparisons and rollback, file and hunk decisions, and per-project verification commands
- Conversation-driven task lifecycle — plan → confirm → diff → test → keep / revert / fail / cancel — as a JSON event stream, from a scripted agent or a real `claude -p` CLI run
- Concurrent-edit protection: each run snapshots the worktree; failure, cancel, and revert restore only paths the task touched; files you edited while the agent worked are reported in `conflict_files[]` and set a gate that blocks retry until you resolve it
- Generic CLI execution requires write tracing. Claude can fall back to step attribution if tracing is unavailable at startup. A known mid-run trace failure blocks automatic recovery and retry.
- Local CLI discovery (`claude`, `codex`, `agy`, `pi`) with login status; redacted per-run traces (`woody-trace.jsonl`) that never record token values or endpoint URLs
- Projects, workgroups, and personalized agent members in a local registry, with 30 bundled offline avatars and create / edit / disable / delete flows
- Collaboration board — search, filter, inspect and reuse task descriptions; delivery view with live code-review state and closed-task history
- Offline models.dev provider catalog; provider records store whether a key is configured — never the key itself

Not implemented (visible placeholders or absent):

- Group execution currently requires a clean tracked checkout and supports ordinary non-executable files only. Remote workers and resuming an interrupted batch are not supported.
- Image / video delivery and non-LLM modality routes (VLM / Omni / image-gen / video-gen) — UI placeholders and configuration slots only, no real calls
- Self-hosted connection relay, spatial pin canvas, kanban card dragging
- Custom avatar images (the 30 bundled Winkfold avatars only; your own image files are not supported yet)

## Requirements

- Go 1.27.3+ (`go.mod` pins the 1.27 line)
- Linux with an X11 display (the tested platform)
- Install `strace` and allow process tracing for local CLI write attribution
- Any small git repository to work on

## Quick start

```sh
git clone https://github.com/joei4cm/Woody
cd Woody
go run ./cmd/woody-ui
```

Fixture mode shows the scripted fake agent and demo data, labeled in the window:

```sh
go run ./cmd/woody-ui --fixture    # or WOODY_FIXTURE=1
```

Headless run with the scripted agent — prepare a scratch repo, keep a change, revert it:

```sh
rm -rf /tmp/woody-fixture && cp -r testdata/tiny /tmp/woody-fixture
cd /tmp/woody-fixture && git init -q && git add -A \
  && git -c user.email=you@example.com -c user.name=you commit -qm init
cd - >/dev/null
WOODY_FAKE_AGENT=happy go run ./cmd/woody-headless run /tmp/woody-fixture "add Sub" --keep
# last line: state kept — add.go now contains func Sub
```

```sh
rm -rf /tmp/woody-fixture && cp -r testdata/tiny /tmp/woody-fixture
cd /tmp/woody-fixture && git init -q && git add -A \
  && git -c user.email=you@example.com -c user.name=you commit -qm init
cd - >/dev/null
WOODY_FAKE_AGENT=happy go run ./cmd/woody-headless run /tmp/woody-fixture "add Sub" --revert
# last lines: state reverted / baseline_equal true
```

`WOODY_FAKE_AGENT` also accepts `fail_test` (breaks the code, reports the failing test, stays in `reviewing`) and `fail_agent` (dies mid-write; the baseline restores itself). With `--agent claude` the same command runs the real Claude CLI headlessly.

Single-screen captures, as used for every screenshot in this repo:

```sh
go run ./cmd/woody-ui --shot board --dark --width 1280 --height 800 --out board.png
```

## Verify

```sh
go build ./...
go vet ./...
go test ./...
go test -race ./internal/app ./internal/workspace
go test ./internal/perf -run TestBench -v    # prints the timing report
```

CI runs gofmt, vet, tests and build on pull requests and pushes to main. Race and performance checks can be run separately. Per-feature verification logs: [`docs/design-v51.md`](docs/design-v51.md).

## Privacy

- Explicit local saves in `~/.woody/sessions/` are plaintext and may include private conversations or previous file contents. Review the data before saving.
- Provider keys are stored as booleans (`configured_key_bool`); the value is never stored or logged.
- Traces are redacted: a custom endpoint is recorded as configured, never as its URL.
- The scripted-agent and fixture flows make no provider calls, and no test in this repo calls a real provider.

## Layout

| Path | What it is |
| --- | --- |
| `cmd/woody-ui` | The native desktop window |
| `cmd/woody-headless` | Headless runner: `run` / `discover` / `providers`, JSON events on stdout |
| `internal/core` | Session and task state machine |
| `internal/baseline` | Concurrent-edit footprint: attribution, conflict gate, restore |
| `internal/agent`, `internal/runner` | Agent interface; real CLI runner (stream-json) |
| `internal/team` | Parallel scheduling, temporary worktrees, dependency handoff and combined verification |
| `internal/workspace` | Local registry: projects, workgroups, members, tasks |
| `internal/provider` | Offline models.dev catalog, provider settings and Messages, Responses, Chat Completions and Gemini adapters |
| `internal/redact` | Scrubs tokens and endpoints from logs |
| `internal/app` | The native UI, avatars, brand assets |
| `docs/` | Design docs (v2 → v5.1), performance notes, screenshots |

## Contributing

Internal Alpha — data formats and behavior will change without notice. Issues and discussion are welcome; for code changes, please open an issue first. The [Status](#status) section describes what is intentionally not built yet.

## License

No project license has been chosen yet; until one is added, all rights are reserved. The [bundled fonts](internal/app/assets/fonts/README.md) use the SIL Open Font License 1.1. Other third-party assets keep their own licenses, including [mygo](https://github.com/egoist/mygo) (MIT) and the Winkfold sample avatars (`internal/app/assets/avatars/winkfold/`, MIT — upstream `LICENSE` and `NOTICE` preserved).
