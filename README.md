<h1 align="center"><img src="cmd/woody-ui/resources/icon.png" width="42" alt=""> Woody</h1>

<p align="center">One native workspace for code, personal planning and creative work.</p>

<p align="center">
  <a href="https://github.com/joei4cm/Woody/actions/workflows/ci.yml"><img alt="CI and desktop packages" src="https://github.com/joei4cm/Woody/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/joei4cm/Woody/actions/workflows/companion.yml"><img alt="Bullseye builds" src="https://github.com/joei4cm/Woody/actions/workflows/companion.yml/badge.svg"></a>
</p>

<p align="center"><a href="README.zh-CN.md">简体中文</a> · <a href="docs/README.md">Docs</a> · <a href="docs/media/video/project-tour.mp4">Project tour</a> · <a href="docs/engineering/development.md">Contributing</a></p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/media/tour/night-en.png">
  <img src="docs/media/tour/overview-en.png" alt="Woody project overview with a sync brief, acceptance criteria, two agents and recent tasks">
</picture>

**Woody** brings local agent CLIs and model APIs into one desktop app built with Go and [mygo](https://github.com/egoist/mygo). Ask a question across projects, choose a repository for changes, then review the diff and test results before keeping or reverting the work.

Follow-up suggestions learn from your choices on each device. With [Computer Use](docs/guides/computer-use.md), review each action or mark one-time click targets for a short guided run.

Turn a brief into an editable [storyboard](docs/guides/native-workflows.md#从一句话到可编辑的短片) on desktop or Bullseye. Reuse character and scene references, [preview audio, transitions and motion curves](docs/guides/native-workflows.md#预演镜头与移动画中画), then [compare two takes](docs/guides/native-workflows.md#自动试片和成片抽检) before export. Review proposed fixes before retrying a failed render. Generate locally with ComfyUI and FFmpeg or use [Higgsfield and TapNow](docs/guides/native-workflows.md#云端生成). [Share canvases](docs/guides/native-workflows.md#多端实时协作) and selected assets across paired devices, then merge branches and reuse verified results.

## Try it locally

Install **Woody** (`woody-ui`) on the computer that runs tasks. Open **Settings** with Ctrl+, or ⌘, to connect an agent CLI or a model API, launch a desktop tool or check for updates.

Pair <img src="resources/icon.png" width="24" alt=""> **[Bullseye](docs/devices/devices.md)** on another computer, phone or tablet with a Woody host to resume chats, review changes, approve tasks and [pick up files or run creative workflows](docs/guides/native-workflows.md#在手机或平板接续).

[Download the preview](https://github.com/joei4cm/Woody/releases) for Windows, macOS, Linux, Android and the iOS simulator. The iOS device archive requires Apple signing. [Package guide](docs/release.md)

Use **Go 1.27.3+**, Git and a desktop display. Linux with X11 is the tested host. Linux uses `strace` for direct CLI write tracking. Without tracing, trusted desktop CLI tasks use a [temporary Git copy](docs/guides/agent-runtime.md).

```sh
git clone https://github.com/joei4cm/Woody.git
cd Woody
go run ./cmd/woody-ui --fixture
```

The demo uses a scripted agent and needs no API key. Run `go run ./cmd/woody-ui` for your own projects. [First task and headless demo →](docs/guides/quickstart.md)

## Work across agents and devices

| [Plan together](docs/collaboration/flow.md) | [Review changes](docs/collaboration/issue-delivery.md) | [Pick up on mobile](docs/devices/devices.md) |
| --- | --- | --- |
| ![Agent dependencies](docs/media/collaboration/flow.png) | ![File diff and test output](docs/media/workbench/night.png) | <img src="docs/media/tour/tasks-en.png" width="150" alt="Bullseye task list"> |
| Assign modules and connect dependencies. | Follow an Issue through a worktree, PR and CI. | Check progress or approve a step from a paired device. |

Press **Ctrl K** or **⌘ K** to [find a project or task](docs/guides/find-tasks.md). Try `#42` or `Iris review`. Searching stays on the device.

**Alpha.** Sharing is off by default. New pairing codes grant full control unless you choose read-only first. Read the [security and platform notes](docs/engineering/development.md#trust-and-storage) before connecting real tools or devices.

**License.** No project license has been selected. All rights reserved. [Third-party notices](docs/engineering/development.md#licenses)
