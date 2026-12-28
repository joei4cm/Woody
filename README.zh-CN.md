<h1 align="center"><img src="cmd/woody-ui/resources/icon.png" width="42" alt=""> Woody</h1>

<p align="center">在一个原生工作台里写代码、安排行程、创作图片和短片。</p>
<p align="center"><a href="README.md">English</a> · <a href="docs/README.md">文档</a> · <a href="docs/media/video/project-tour.mp4">项目演示</a> · <a href="docs/engineering/development.md">参与开发</a></p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/media/tour/night-zh-Hans.png">
  <img src="docs/media/tour/overview-zh-Hans.png" alt="Woody 项目概览，展示离线同步目标、验收标准、成员和最近任务">
</picture>

**Woody** 是用 Go 和 [mygo](https://github.com/egoist/mygo) 构建的原生 Agent 工作台。你可以在会话中查阅多个项目，选定仓库后，让本地 CLI 或模型 API 参与分工。变更完成后，对照代码差异和测试结果决定保留、返修或回退。

每台设备都会根据你的选择调整追问建议。打开 [Computer Use](docs/guides/computer-use.md)，可以逐步确认操作，也可以标出允许点击的位置，让 Woody 连续完成几步。

在桌面或 Bullseye 上写下创意，让 Agent [编排分镜和运镜](docs/guides/native-workflows.md#从一句话到可编辑的短片)。复用角色和场景参考图，在时间轴上[试听混音、调整转场与运动曲线](docs/guides/native-workflows.md#预演镜头与移动画中画)，导出时可开启[自动试片和成片抽检](docs/guides/native-workflows.md#自动试片和成片抽检)。生成失败后可先核对修复方案，再继续执行。支持本机 ComfyUI、FFmpeg 和云端 [Higgsfield、TapNow](docs/guides/native-workflows.md#云端生成)。在配对设备间[协作编辑画布](docs/guides/native-workflows.md#多端实时协作)、共享指定素材、合并分支并复用[节点缓存](docs/guides/native-workflows.md#在分支上试镜头查看每个节点的结果)。

## 试跑

执行任务的电脑安装 **Woody**（`woody-ui`）。用齿轮或 Ctrl+, / ⌘, 打开设置，接入本机 CLI 或模型 API，启动桌面应用，或检查更新。

在另一台电脑、手机或平板上使用 <img src="resources/icon.png" width="24" alt=""> **[Bullseye](docs/devices/devices.md)** 配对 Woody 主机，接续对话、审查代码、审批任务，也能[让主机生成图片和短片，随时取回文件](docs/guides/native-workflows.md#在手机或平板接续)。

[下载预发布版本](https://github.com/joei4cm/Woody/releases)，支持 Windows、macOS、Linux、Android 和 iOS 模拟器。iOS 真机归档需 Apple 签名。[选包说明](docs/release.md)

准备 Go 1.27.3 及以上版本、Git 和图形桌面。主机端已在 Linux X11 验证，直接追踪 CLI 写入需要 `strace`。追踪不可用时，桌面端会在[临时 Git 副本](docs/guides/agent-runtime.md)内执行可信 CLI。

```sh
git clone https://github.com/joei4cm/Woody.git
cd Woody
go run ./cmd/woody-ui --fixture
```

演示使用脚本成员，无需模型密钥。去掉 `--fixture` 即可[接入自己的成员](docs/guides/workbench.md)，也可[在临时仓库验证保留和回退](docs/guides/quickstart.md)。

## 从分工到验收

| [协作画布](docs/collaboration/flow.md) | [代码审查](docs/collaboration/issue-delivery.md) | [手机与平板](docs/devices/devices.md) |
| --- | --- | --- |
| ![模块连线与执行顺序](docs/media/collaboration/flow.png) | ![代码差异和测试输出](docs/media/workbench/night.png) | <img src="docs/media/tour/tasks-zh-Hans.png" width="150" alt="手机任务列表"> |
| 指派不同成员，连接前置依赖。 | 从 Issue 跟进工作树、PR 和 CI。 | 在配对设备上查看、审批和验收。 |

按 **Ctrl K** 或 **⌘ K** [搜索项目和任务](docs/guides/find-tasks.md)。试试 `#42` 或 `Iris 待验收`。搜索在本机完成。

**Alpha 版本。** 共享默认关闭。新配对默认授予完整控制权限，只需查看时请先选择只读。连接外部工具前请了解[数据和权限边界](docs/engineering/development.md#trust-and-storage)。

**许可。** 项目尚未选定许可证，保留所有权利。[第三方许可说明](docs/engineering/development.md#licenses)
