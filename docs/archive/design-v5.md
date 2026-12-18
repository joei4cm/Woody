# Native shell v5

> 历史记录 · 反映当时的功能和限制。当前操作请查看[文档首页](../README.md)。

The first batch changes the shell and information architecture. It does not implement the collaboration board, delivery hub, or any VLM, Omni, image, or video call. Inter and JetBrains Mono are not installed; the window asks for them and falls back to system-ui plus the embedded Noto Sans CJK face, and to Liberation Mono, DejaVu Sans Mono, then monospace.

## Implemented

1. Light and dark OKLCH palettes from tokens-v5.json, 40/36/48 dp geometry, spacing 3/4/5, radii 14/8/6, and tabular figures.
2. Header: project and protected local changes, 对话 / 协作板 / 交付物, active job, and ⌘K. ⌘1/⌘2/⌘3, ⌘,, ⌘↵, and Esc are wired.
3. Left rail: project space, discovered CLI states, personalized agents with role, modality badges, and status. Selection and DM behavior stay.
4. Provider settings moved to 设置 · Provider. Credentials remain a boolean, connectivity still requires a real call, and logs stay redacted. Five modality slots can be saved. Only the existing text call runs; the other four slots say so.
5. Diff rows use a 44 dp right-aligned number slot, a 20 dp centered sign column, and 12 dp before the code. The send control is a filled upward arrow.

## Placeholder, batch two

协作板 and 交付物 are labeled 占位 · 第二批. They create no task and perform no handoff. The captures are:

- Implemented screens: docs/archive/screenshots/v5-{1280,1024}-{dm,review,conflict,settings}-{light,dark}.png
- Placeholder screens: docs/archive/screenshots/v5-{1280,1024}-{board,delivery}-{light,dark}.png

The previous top-level captures are in docs/archive/screenshots/before-v5/. Older archives stay in before-v2, before-v3, and before-v4.

## Limits

At 1024 dp the settings label reads 设置 · … because the rail is 212 dp and also holds the density control. The shortcut ⌘, still opens it. The 1024 review footer keeps 运行测试, 撤销改动, and 保留改动 inside the window. No new dependency or webview was added. ui.List and Cache() remain in place.
