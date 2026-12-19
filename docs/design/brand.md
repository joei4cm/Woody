# Woody 与 Bullseye

| Woody · 主机 | Bullseye · 配对客户端 |
| --- | --- |
| <img src="../../cmd/woody-ui/resources/icon.png" width="184" alt="Woody 的牛仔帽、双眼、红领巾和金色警星"> | <img src="../../resources/icon.png" width="184" alt="Bullseye 的马耳位于头顶，W 底部两只蹄子上各有一枚金色蹄铁"> |
| 帽檐向右扬起，眼睛朝右看。红领巾遮住下半张脸，牛纹马甲和黄色格纹衬衫组成 W。 | 马耳紧贴头顶的鬃毛。口鼻下方只有缰绳，两枚金色蹄铁位于 W 底部。 |

## 应用图标

[透明底定稿](../media/design/woody-bullseye.png)左侧是 Woody，右侧是 Bullseye。两端分别从这张原图导出，使用各自的居中位置和留白。

| 用途 | Woody | Bullseye |
| --- | --- | --- |
| 1024 × 1024 安装图标 | [主机 PNG](../../cmd/woody-ui/resources/icon.png) | [客户端 PNG](../../resources/icon.png) |
| 应用内小标 | [顶栏](../../internal/app/assets/svg/color/woody-mark-color.svg) | [配对与工作台](../../internal/app/assets/brand/bullseye-compact.svg) |
| 系统专用 | [托盘](../../internal/app/assets/brand/icon.png) | [Android 自适应前景](../../cmd/woody-companion/bullseye-foreground.png) |

Android 自适应图标以浅奶油色为底，前景的马耳、马尾和蹄铁保持在 108 dp 画布中央直径 66 dp 的安全区内。iOS 由 mygo 合成不透明底色。应用内小标随当前主题切换，简化格纹和缝线，保留双眼、领巾和马耳。托盘使用 Woody 小标导出的 96 像素 PNG。

## 重新导出与验证

更换原图时，先在[导出工具](../../deploy/brand/main.go)中核对画布尺寸、中心点和取景范围，再同步调整小标。普通构建直接读取已提交的 PNG。

```sh
bash deploy/export-brand.sh
go test ./internal/app/assets ./internal/app ./internal/companion -run 'Test(LauncherMarks|CompactMarks|IconInventory|BullseyeHeader)$'
```

在浅色和深色背景下检查 16、24、32 和 48 像素图标。核对两端的名称与图标，确保帽檐和马耳完整、领巾清晰，W 的两个落脚点没有糊在一起。
