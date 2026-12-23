# 设计索引

[文档首页](../README.md) · [工作台全览](workbench.md) · [界面素材](../media/README.md)

| 设计问题 | 规范与证据 | 实现入口 |
| --- | --- | --- |
| 如何在成员配置、长对话与创作画布之间切换？ | [工作流、成员与长对话](studio-focus.md) | [画布回归](../../internal/app/studio_canvas_ux_test.go) · [触控连线](../../internal/companion/canvas_plane_test.go) · [实时协作](../../internal/companion/canvas_live_test.go) · [三方合并](../../internal/workflow/canvas_merge_test.go) |
| 第一次使用、引用作品、任务异常与手机审批如何衔接？ | [关键流程复查](flow-audit.md) | [附件与草稿](../../internal/app/media_input_test.go) · [审批保护](../../internal/companion/approval_test.go) |
| 怎样在长对话里找回线索、接手运行中的任务？ | [日常工作三轮复查](daily-work.md) | [对话回归](../../internal/app/daily_work_test.go) · [接续回归](../../internal/companion/daily_work_test.go) |
| 如何复查一次完整操作？ | [三轮 UX 对照与前后截图](ux-audit.md) | [桌面回归](../../internal/app/work_center_test.go) · [移动回归](../../internal/companion/style_test.go) |
| 如何识别 Woody？ | [标志、留白与最小尺寸](brand.md) | [品牌文件](../../internal/app/assets/brand/) |
| 怎样读懂项目与任务？ | [页面结构与快捷键](workbench.md) · [任务搜索](../guides/find-tasks.md) | [命令搜索](../../internal/app/palette.go) · [移动任务列表](../../internal/companion/history.go) |
| 如何表达状态变化？ | [自然主题、图标与动效](motion.md) | [主题色](../../internal/app/assets/nature.go) · [过渡与减弱动态效果](../../internal/app/assets/motion.go) |
| 如何适配不同设备？ | [触控、软键盘、字号与对比度](ergonomics.md) | [共享控件](../../internal/app/assets/workbench.go) · [字体](../../internal/app/assets/typefaces.go) |
| 如何验证多语言？ | [18 种语言与从右到左布局](i18n.md) | [语言目录](../../internal/locale/catalog/) |

早期方案、历史截图和已完成的体验审查单独收录于[历史档案](../archive/README.md)。修改共享控件时，请同时检查桌面窄窗口、手机竖屏和横屏、平板分屏，以及长译文和大字号。
