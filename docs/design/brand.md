# Woody 与 Bullseye

| Woody · 主机 | Bullseye · 配对客户端 |
| --- | --- |
| <img src="../../internal/app/assets/brand/woody-mark-color.svg" width="184" alt="Woody 戴着牛仔帽，红领巾下方是黄格纹的 W"> | <img src="../../internal/app/assets/brand/bullseye-mark-color.svg" width="184" alt="Bullseye 的马耳长在鬃毛两侧，W 的两只蹄子各有一枚金色蹄铁"> |
| 帽檐向右扬起，双眼向右看，领巾位于下巴下方，露出笑脸。W 的两肩是牛纹马甲，右边一笔接出皮鞭。 | 两耳与头顶相连。鼻子下方只有缰绳，金色蹄铁位于 W 的两个落脚点。 |

两款应用共用 W 的轮廓、深棕描边与眼睛高光。客户端的主机切换按钮使用 Bullseye 标志，连接目标和项目名由文字标明。

## 图标来源

| 用途 | Woody | Bullseye |
| --- | --- | --- |
| 矢量母版 | [牛仔](../../internal/app/assets/brand/woody-mark-color.svg) | [小马](../../internal/app/assets/brand/bullseye-mark-color.svg) |
| 安装图标 | [主机 PNG](../../cmd/woody-ui/resources/icon.png) | [客户端 PNG](../../resources/icon.png) |
| 应用内小标 | [顶栏与会话](../../internal/app/assets/svg/color/woody-mark-color.svg) | [配对与工作台](../../internal/app/assets/brand/bullseye-compact.svg) |
| 系统专用 | [托盘](../../internal/app/assets/brand/icon.png) | [Android 自适应前景](../../cmd/woody-companion/bullseye-foreground.png) |

两份安装图标均为 1024 × 1024。Android 自适应图标以浅奶油色为底，前景的马耳、马尾和蹄铁保持在 108 dp 画布中央直径 66 dp 的安全区内。iOS 由 mygo 合成不透明底色。应用内小标随当前主题切换，省去格纹、缝线和细碎的金属装饰，保留双眼和脸部轮廓。系统托盘使用小标导出的 96 像素 PNG。

## 修改与验证

编辑母版时同步检查两种小标。在仓库根目录用 Inkscape 导出并提交 PNG。普通构建直接读取已提交的文件。

§§§sh
bash deploy/export-brand.sh
go test ./internal/app/assets ./internal/app ./internal/companion -run 'Test(LauncherMarks|IconInventory|BullseyeHeader)$'
§§§

在浅色和深色主题下检查 22、24、32 像素。重点看眼睛是否分开、马耳是否连着头部，以及 W 下方的缺口是否清楚。检查系统图标时分别启动主机和客户端，核对图标与名称。
