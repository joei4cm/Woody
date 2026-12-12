# Woody 原创品牌标志规范 · 牛仔帽 + 马鞭 W（v1.0）

> **当前状态**：**设计稿与全套 `mygo` 矢量/母图资源已完成并自检**；原生窗口与构建图标接入**待 White 合入并在本机实机验证**（勿将本设计稿当作已落地原生截图）。

---

## 一、构图与探索结论（3 方向对比）

围绕用户明确构图——**一顶牛仔帽，下方由一条马鞭组成字母 W**——完成 3 组原创矢量方向并在浅/深画布下对比：

1. **方向 A · 几何先锋（Frontier Monogram，推荐主选）**：
   - 上半部：雕塑感实心牛仔帽（经典 cattleman 双峰凹槽帽顶 + 暖金帽带 + 上翘弧形帽檐）。
   - 下半部：一条连续渐细的实体马鞭从左侧皮革手柄（带尾环与金箍）起笔，一气呵成折出锐利饱满的字母 `W`，右端收尖微扬并配干脆鞭梢。
   - 选型理由：在 16px/24px 极小尺寸、单色 `ui.Icon`、顶栏 20–24dp 与 1024px 桌面应用图标间具有最强的轮廓一致性与辨识度。
2. **方向 B · 皮革徽章（Craft Heritage Crest，备选）**：暖皮革缝线圆角徽章外框 + 马鞭回卷尾花；大尺寸手作温度高，但 16/24px 需剥离虚线外框与尾卷。
3. **方向 C · 一笔线构（Kinetic Line Glyph，备选）**：等宽圆角几何线稿；轻量极简但 1024px 应用图标体量感弱于方向 A。

---

## 二、可接入 `mygo v0.11.1` 的资源清单

根目录：`/home/michael/.orca/bots/peter/work/woody-brand-logo/`

| 用途 | 文件路径 | 规格与接入方式 |
| --- | --- | --- |
| **原生应用图标母图** | `resources/icon.png` | `1024×1024` RGBA 透明圆角 PNG，直接替换仓库 `resources/icon.png` 供 `mygo build` 生成桌面/Dock 图标 |
| **应用图标矢量源** | `resources/woody-app-icon.svg` | `1024×1024` 纯矢量，零 `<filter>`、零外链 |
| **顶栏自适应彩色标** | `svg/woody-mark-color.svg` | `24×24` viewBox，含 `@media (prefers-color-scheme: dark)`，供 `ui.Image` 使用 |
| **顶栏显式浅/深双标** | `svg/woody-mark-light.svg` / `svg/woody-mark-dark.svg` | `100×100` 纯静态填充（无 `<style>`），供 `mygo` 主题切换显式绑定，避免平台忽略 SVG 媒体查询 |
| **单色功能图标** | `svg/woody-mark-mono.svg` | `24×24` `currentColor` 纯单色（负空间帽带切口），供 `ui.Icon` 使用 |
| **16px 微型精简标** | `svg/woody-mark-16.svg` | `16×16` `currentColor` 加粗微调版，适用于极小标签、状态徽章与 Favicon |
| **横向品牌组合标** | `svg/woody-lockup-light.svg` / `svg/woody-lockup-dark.svg` | `336×72` 标志 + `Woody / AGENT DEVELOPMENT ENVIRONMENT`，用于关于页/启动空态/文档 |
| **设计评审图** | `shots/logo-exploration-sheet.png`、`shots/logo-master-stress-test.png` | 2× 高分实渲校验图（3 方向对比 + 浅/深/16–1024px 压力测试） |

---

## 三、颜色、留白与使用约束

- **浅色画布色值**：牛仔帽 `#B5471F`（深部 `#963816`）、暖金帽带/金箍 `#E6A845`、马鞭皮柄 `#7D4224`、马鞭本体 `#26221E`（与 Studio Cedar 主墨色统一）。
- **深色画布色值**：牛仔帽 `#E5754C`（深部 `#C85A32`）、暖金帽带/金箍 `#F2C55C`、马鞭皮柄 `#B86D42`、马鞭本体 `#F5EFE6`。
- **应用图标底板**：暖深黑曜渐变 `#28211C → #100D0B` + 暖雪松顶部微光 + `4px` 10% 白色内高光边，确保在浅色与深色系统 Dock 均稳重锐利。
- **最小留白与尺寸**：顶栏彩色标最小 `20×20dp`（推荐 `22×22dp`）；`16×16dp` 仅用 `woody-mark-16.svg`；四周保留至少 `20%` 图标宽度的净空，禁止拉伸或把文字压入帽檐下方。
- **零 `<filter>` 约束**：全套 SVG 严格不使用 `<filter>`、外链资源或位图内嵌，保障 `mygo` 跨平台解析一致。

---

## 四、White 接入与实机复核清单

1. 用 `resources/icon.png` 替换仓库应用图标母图；
2. 顶栏左侧品牌标替换为方向 A（按当前应用浅/深主题选用 `woody-mark-light.svg` / `woody-mark-dark.svg` 或自适应 `woody-mark-color.svg`），单色处使用 `woody-mark-mono.svg` / `woody-mark-16.svg`；
3. 实机回传：浅/深主题下顶栏 1280/1024 实机截图 + 桌面/窗口图标缩略图，由 Peter 复核清晰度、对齐与浅深对比度。
