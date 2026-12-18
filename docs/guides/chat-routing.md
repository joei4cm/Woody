# 在私聊里切换模型和供应商

[观看 14 秒原生界面演示](../media/video/route-tour.mp4) · [查看 1080p 对话](../media/agents/lean-1080.png) · [返回工作台导览](../design/workbench.md)

## 用另一个模型继续讨论

1. 在「询问」或「规划」里点发送键旁的模型名。菜单贴着输入框上沿打开。空间不足时，菜单会翻到可见的一侧，草稿和聊天记录都留在原位。
2. **点选模型，拖动下方滑杆。** 当前档位显示在右上角。可以点刻度或文字，滑杆获得焦点后可用方向键逐档调整。长译名会保留首尾标签和当前值。模型较多时，点击放大镜搜索。
3. 「上下文窗口」按接入提供固定档位、本地滑杆或容量信息。点击档位后下次发送生效，选「自动」撤销覆盖。空间足够时，输入框旁会显示手选档位或已用百分比。「更多参数」可填输出上限、温度和模型 ID，也可关闭流式回复。菜单打开时点击输入框就能继续写，按 Esc 逐层收起。
4. 点菜单顶部的接入名称切换供应商，刷新图标可获取模型。更换来源会清空上一来源的临时参数。API 需要有效的模型 ID，CLI 可以留空。右上角的回转箭头恢复「跟随成员」。输入不合法时菜单内提示错误，原先有效的设置保留。
5. 手机上点对话顶栏的模型名，输入框上方展开触控菜单。选择主机提供的接入，按需填写模型名。滑动调节推理强度，点选窗口档位，下方查看用量，点回输入框收起。

**发送前注意接收方。** 所选接入会收到当前成员的提示词、本轮请求、保留的历史和引用资料。切换本身不会发送消息。进入「执行」后使用成员已保存的配置和权限。群聊、分工和自动接力沿用各自的成员设置。

![输入框上方直接选择模型、推理档位和窗口](../media/agents/lean-params.png)

[窄窗口下切换档位](../media/agents/chat-context.png) · [本地模型滑杆](../media/agents/chat-local.png) · [展开更多参数](../media/agents/chat-details.png)

桌面交互参考了两张公开的 Antigravity 界面截图。[桌面应用的输入框](https://github.com/geeta-gwalior/Antigravity_2.0/blob/main/img/Desktop_app.png)把模型和推理档位放在同一个入口。[IDE 的模型菜单](https://github.com/justlovemaki/AIClient2API/blob/main/.github/pr-assets/antigravity-free-tier-models-2026-10-16.png)在模型行旁边显示可选强度。Woody 另设了供应商切换、窗口用量和更多参数。

| 参数 | 生效范围 |
| --- | --- |
| 推理强度 | 按模型与执行引擎显示。Codex、Claude、Pi、ACP 和 API 使用各自的参数。同一项在不同接入下可能有不同档位。 |
| 上下文窗口 | 在「询问」「规划」的当前对话生效。切换模型或供应商时清除手选档位。成员默认值和执行权限保留。 |
| 输出上限 | API 使用正整数，必须小于上下文窗口。 |
| 温度 | API 支持 0 到 1。手动指定推理强度时清除温度，避免同时提交两项。 |
| 关闭流式回复 | 对本次私聊的 API 接入生效。成员已经关闭流式时继续沿用。 |

具体模型可能只接受部分选项。遇到参数错误，可先恢复默认，再逐项调整。切换接入不会自动发送消息。桌面端在已选择的接入被停用或 API 地址变化后要求重新选择。

[手机上的参数设置 · 320 × 700](../media/agents/lean-phone.png)

## 为什么不同接入的档位不同

**用 Codex 订阅账号时**，先在菜单里选具体模型。Woody 启动时读取主机 `CODEX_HOME/models_cache.json` 中可见的型号、推理档位和窗口元数据，默认目录为 `~/.codex`。没有可用的缓存时使用 [Codex 公开目录快照](https://github.com/openai/codex/blob/ad154261c00d36014c6224c2ccedfca0832681e0/codex-rs/models-manager/models.json)。选「跟随 CLI」时，Woody 不假设 CLI 最终会用哪个型号。

- **标准与扩展**分别取 `context_window` 和 `max_context_window`。这两项是 Codex 提供的默认值和可配置上限。两者不同时，Woody 将它们做成两个固定档位。主机校验型号和选择，再给当次 `codex exec` 传 `-c model_context_window=…`。「自动」保留 CLI 自身配置，展示目录中的参考容量。[Codex 的配置处理](https://github.com/openai/codex/blob/ad154261c00d36014c6224c2ccedfca0832681e0/codex-rs/models-manager/src/model_info.rs)会限制可用上限。
- **GPT-6.3 Astra** 在上述公开 Codex 快照中提供 272K 和 872K，推理强度包含极高、最高、超强和持续。高强度可能消耗更多额度，持续模式可能长时间运行。模型选择和强度选择独立。
- **400K 和 1M 的示例**使用测试目录模拟这两个值。下图展示同一套控件如何跟随目录变化。真实账号的档位以本机模型目录为准。

![模拟目录提供的 400K 和 1M 两档，当前选择 1M](../media/agents/chat-tiers.png)

**通过 OpenAI API 直连时**，[Astra 6.3 的 API 目录](https://github.com/anomalyco/models.dev/blob/55021560532731edd8704bf85ab87042de0b272f/models/openai/gpt-6.3-astra.toml)标注总窗口 1,050,000 tokens。[Responses 请求](https://github.com/openai/openai-python/blob/main/src/openai/types/responses/response_create_params.py)没有用于切换容量的参数，因此只展示容量，推理强度可调至 Max。其他仅报告容量的接入也只显示用量。

**通过本机 Ollama 时**，Woody 对回环地址的 `/v1` 接入查询 [`/api/show`](https://github.com/ollama/ollama/blob/main/docs/api.md#show-model-information)。确认本地权重并识别架构上限后，可在 1,024 到模型上限之间按约 1,024 token 的步长拖动，最高受 Woody 的 400 万保护值限制。手选后通过原生 `/api/chat` 的 `options.num_ctx` 传入该值。「自动」恢复原来的兼容接口。实际加载长度还受可用内存限制。远端地址、云端转发、未知上限及暂未适配的本地服务不提供滑杆。

## 怎样读懂窗口用量

示例画面使用模拟回包。演示视频中的初始窗口有 272,000 个 token，上轮使用 74,380 个，约占 27%，剩余 197,620 个。进度条在 85% 时变成琥珀色。统计只取当前对话中与接入和模型匹配的最近一次成功回复，不累加历史轮次。未发送的草稿、下一轮新引用和工具调用都会改变实际可用空间。

- **容量**优先使用运行时报告，其次使用「获取模型」返回的窗口字段，再查对应公开端点的模型目录。内置数据来自 [models.dev 固定版本](https://github.com/anomalyco/models.dev/tree/55021560532731edd8704bf85ab87042de0b272f)，覆盖 6 家供应商的 655 条记录。按模型 ID 精确匹配，优先读取供应商的 `limit.context`，缺失时读取其引用的基础模型。自定义网关不会直接套用同名公开模型的上限。
- **已用**优先读取 [ACP 会话报告](https://github.com/agentclientprotocol/agent-client-protocol/blob/main/docs/rfds/session-usage.mdx)中的 `used` 和 `size`。API 使用上轮总 token 数或输入与输出之和，按协议处理缓存。默认本地 Ollama 在回复后查询 `/api/ps` 的实际加载长度。Claude Code 单模型结果可提供用量和窗口，Codex CLI 通常只报告用量。
- **缺少数据**时显示「未报告」或「—」。只有容量和用量都可用时，才显示百分比和进度条。切换接入、模型或窗口档位时隐藏不匹配的用量。配对设备由主机提供统计数字。
- **发送前**先为 API 输出留空间，保留系统提示、本轮问题和明确引用，再从最近的完整问答开始填充。预检按 Unicode 字符数估算，未知窗口时使用内部保护值。界面只展示来源明确的 token 数据。

用量交互参考 [Antigravity CLI 状态栏示例](https://github.com/google-antigravity/antigravity-cli/tree/main/examples/statusline)与 [T3 Code 的用量面板](https://github.com/pingdotgg/t3code/blob/main/apps/web/src/components/chat/ThreadDetailsUsage.tsx)。

## 通过订阅账号接入

「成员与设置 → 订阅」列出可选的本机接入。先在主机上安装并登录对应 CLI，然后重新扫描。点一项只会更改正在编辑的草稿，检查后再保存。模型目录仍可用于浏览模型，API 密钥仍由主机环境变量提供。

![订阅入口、安装状态和本机连接检查](../media/agents/lean-account.png)

| 账号 | 本机命令 | 可选的 ACP 入口 |
| --- | --- | --- |
| OpenAI / ChatGPT | `codex login` | `codex-acp` |
| Anthropic / Claude | `claude auth login` | `claude-agent-acp` |
| Google / Antigravity | 在本机完成 Antigravity 登录 | `antigravity acp --process-per-session` |
| xAI / Grok Build | 在本机完成 Grok Build 登录 | `grok agent stdio` |

请在 CLI 中核对实际账号、授权方式与费用。网页订阅是否包含 CLI 额度取决于供应商和套餐。Woody 不读取浏览器登录信息，也不会把订阅换成 API 密钥。xAI 的独立 API 入口使用 `XAI_API_KEY`。

ACP 连接检查会建立临时会话读取模型能力。询问和规划阶段拒绝额外授权。确认执行后可设置逐次确认、自动批准授权范围内的文件操作或拒绝额外权限。详见[执行路径和审批规则](agent-runtime.md)。

启动参数参考 [ACP 注册表](https://github.com/agentclientprotocol/registry) 和 [Grok Build](https://github.com/xai-org/grok-build)。

## 1080p 下的布局与动效

参考 [T3 Code 的工作区截图](https://github.com/pingdotgg/t3code#readme)，将常用模型操作放到输入区，减轻顶栏信息量。默认使用紧凑密度，顶栏和对话栏从 44 + 38 dp 调整到 40 + 34 dp，常用控件从 32 dp 调整到 28 dp。设置表单最大宽度为 820 dp。手机保留触摸尺寸。在「成员与设置 → 外观」可切换紧凑、标准或宽舒，选择保存在本机。

| 1920 × 1080 屏幕下的模拟缩放 | 原生渲染窗口 |
| --- | --- |
| 100% | [改动前](../media/design/before-1080.png) · [改动后](../media/agents/lean-1080.png) |
| 125% | [1536 × 864](../media/agents/lean-125.png) |
| 150% | [1280 × 720](../media/agents/lean-150.png) |

按钮反馈用时 120 ms，切页和弹窗用时 190 ms，位移最多 2 dp。飞鸟、海浪、沙丘与星夜保留在自然主题场景中。系统开启减少动态效果时提供静态反馈。

截图和视频使用示例对话、离线模型列表和模拟安装状态。视频的光标与点击圈用于说明操作。验证使用本地 HTTP 服务、ACP 测试进程与原生 UI 测试器，未使用真实付费账号或物理移动设备。
