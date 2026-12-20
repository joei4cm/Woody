# 从提问到接手任务，三轮体验检查

[设计索引](README.md) · [操作指南](../guides/find-tasks.md)

检查从 [2b1d0f8](https://github.com/joei4cm/Woody/commit/2b1d0f88bf03e9c041e652b2a4d7e54d515409ea) 开始。给自己三个任务：只提问不改仓库、从多个项目找回一条记录、在平板上处理另一台主机的请求。截图由 MyGo 测试渲染器生成，项目、主机和聊天内容使用模拟数据。

## 第一轮 · 看入口和信息层次

| 参考材料 | 观察 | 用在 Woody / Bullseye 的判断 |
| --- | --- | --- |
| [Antigravity 2.0 桌面截图，第三方发布](https://github.com/geeta-gwalior/Antigravity_2.0/blob/main/img/Desktop_app.png) | 空白页把项目、输入和模型集中在视线中央 | 在 1080p 首屏能否一眼找到输入框和当前模式？ |
| [Orca 官方聊天与终端对照图](https://github.com/stablyai/orca/blob/main/docs/assets/readme-features/chat-or-terminal.poster.jpg) | 聊天压缩过程信息，终端保留执行细节 | 询问时是否还显示与执行相关的工具？ |
| [Grok Build 终端任务面板指南](https://github.com/xai-org/grok-build/blob/main/crates/codegen/xai-grok-pager/docs/user-guide/23-dashboard.md) | 区分实时和历史任务，按状态组织 | 查找时能否看出哪些事项需要处理？ |
| [Cindy 桌面消息操作栏源码](https://github.com/makecindy/cindy/blob/main/apps/desktop/src/renderer/components/chat/MessageActionBar.tsx) | 常用操作和菜单动作分开 | 手机没有悬停，能否把工具栏留给当前消息？ |
| [Alma 平板](https://github.com/yetone/alma-releases/releases/tag/v0.4.2902) 与 [手机布局修复记录](https://github.com/yetone/alma-releases/releases/tag/v0.4.2903) | 展开侧栏后需重新核对内容边距 | 侧栏展开后，待办能否完整放入剩余空间？ |

前两项用于视觉对照，后三项用于核对交互思路。未安装五款产品做横向性能测试。

## 第二轮 · 按相同任务复查

| 修改前 | 修改后 |
| --- | --- |
| ![询问模式出现重构和修复建议](../media/workbench/woody-ask-before.png) | ![询问模式只给出只读问题](../media/workbench/woody-ask.png) |
| ![平板右侧显示配对表单](../media/workbench/bullseye-tablet-before.png) | ![平板右侧显示四项待办](../media/workbench/bullseye-tablet-inbox.png) |
| <img src="../media/workbench/bullseye-actions-before.png" alt="两排相同的操作" width="250"> | <img src="../media/workbench/bullseye-actions.png" alt="只展开所选消息的操作" width="250"> |

1. **发起提问。** 1920 × 1080 下，原先顶部留白最多 112，输入区明显偏上。空白对话现在随可用高度调整，已有任务的页面仍靠上。快捷建议高度从 30 降至 26，点击只写草稿。切到规划时提供拆解需求和验收条件，切到执行才显示项目测试。
2. **查找任务。** 工作中心直接搜索当前列表，筛选项同步显示匹配数量。搜索框位置固定，方向键选择，回车只打开选中项。若后台完成导致重新排序，选择跟随原记录。记录消失则取消选择。验收与审查发现问题使用不同标签。
3. **接手任务。** 平板在已配对、未选中主机时，左侧列主机，右侧展示待办和正在执行的工作。示例中三台主机的四项待办都在首屏。「＋ 主机」进入配对，返回可回到工作中心。手机展开历史消息时收起最新消息的操作栏，消息被替换后取消展开。

## 第三轮 · 换尺寸、语言和状态

| 检查条件 | 下次改动时的验收标准 |
| --- | --- |
| 1920 × 1080、1120 × 760 桌面 | 首屏建议不抢输入框的视觉焦点，点击后草稿可编辑，无请求发出 |
| 850 × 660 德语项目页、夜间工作中心 | 任务状态可区分，切换筛选不会移动搜索框。搜索 PR #107 不应命中 PR #1070 或 Issue #107 |
| 1024 × 744、768 × 744 平板 | 待办位于主机栏右侧，两边留白至少 15，触控高度至少 48。添加主机后可取消 |
| 390 × 844、320 × 658 手机 | 操作图标保留 48 的触控范围。展开旧消息并引用，核对草稿引用的原文 |
| 18 种语言目录 | 新增文案齐全、占位符一致、待审查与待验收不同名。人工抽查中、德文渲染 |

运行针对性回归测试：

```sh
go test ./internal/app ./internal/companion ./internal/locale -run 'Test(WorkCenter|DraftIdeas|TabletInbox|MessageActions|CompanionAppearance|Catalogs|SourceMessages)'
```

**下一轮需要实测**：平板键盘弹出和分屏切换时能否保持阅读位置，长主机名截断后能否有把握地辨认设备，以及低电量设备上的主题动效、审批倒计时和后台唤醒成本。静态截图不能回答这些问题。
