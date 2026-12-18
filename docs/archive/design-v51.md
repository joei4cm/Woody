# Native shell v5.1

> 历史记录 · 反映当时的功能和限制。当前操作请查看[文档首页](../README.md)。

The v5.1 batch adds the Project → Workgroup → Task information architecture on top of v5, merges the audit's 5 visual fixes, and keeps the concurrent-edit protection fix from 4d14456 intact (plus the torn-sample and pure-user-edit follow-ups). The collaboration board and the code side of the delivery hub are real registry-backed views; still not implemented: spatial pin canvas, cross-agent handoff chains, image/video delivery, real multi-agent fan-out execution, VLM/Omni/image/video calls, custom-image avatars, and the full v5.2 avatar-object schema (mode/seed/palette/shape).

## Implemented

1. **Four-layer model (core + local registry)**
   - `internal/core/types.go`: `Task` gains `project_id`, `workgroup_id`, `assignee {kind,id}`; `AssigneeKind` is `workgroup|agent`. Provider is not an assignee.
   - `internal/core/session.go`: `SetAssignment(projectID, workgroupID, assignee)` copies assignment into the next drafted task.
   - `internal/workspace/workspace.go`: JSON registry (`~/.woody/workspace.json` by default) for `Project`, `Workgroup`, `TaskRecord`. Project names reject agent/provider names (claude/codex/anthropic/openai/gemini/nova/lin/mina/scripted fake etc.). Workgroup members are deduped real IDs; task records upsert and attach to the workgroup.

2. **Data-honesty / no fake members in normal mode**
   - Normal mode shows no Nova/Lin/Mina and no scripted-fake row. The scripted fake is available only as `[测试夹具] scripted fake` when fixture mode is on (`--fixture` or `WOODY_FIXTURE=1`), used for screenshots/measurement.
   - Real member list = locally discovered CLIs + saved configured members (`~/.woody/providers.json`). Unknown/empty workgroup is an honest empty state: “当前项目还没有工作组” + “+ 新建工作组”.

3. **Navigation / IA (native mygo)**
   - Header shows a real project switcher (`<project> · <代码库/素材目录/混合目录> ▾`) with menu actions `+ 打开代码仓库` / `+ 新建素材项目`. Dirty baseline-protection pill remains.
   - Left rail Group A: `工作组 · <项目名>` + `+ 新建`, rows show name / task count / member summary, honest empty state.
   - Left rail Group B: `成员 Agent（真实状态）` with `重新扫描` / `+ 新建`; rows show avatar initial, name, `本机 CLI · <version>` or `角色 · 来源：provider/model`, and a right status label (`已就绪/未验证/未登录/未安装/已配置`).
   - Rail footer is a single full-width settings button (`设置 · Provider 与外观` at >=1120dp, `设置 · Provider` at narrow widths) with `⌘,`; density control moved into Settings (audit P0-1).
   - Composer shows breadcrumb `项目 / 工作组：X` or `项目 / 成员：X`, task strip (when task records exist), dispatch row `派发给：整个工作组… / 个人…`, and ⌘↵ send.
   - Placeholders keep “占位 · 第二批” and add “返回对话 ⌘1” (delivery also has “查看当前代码审查”).

4. **Settings / audit fixes (P0/P1/P2)**
   - P0-1: density moved to Settings → “外观与密度” (compact/standard/comfortable); rail footer is one settings entry.
   - P0-2: member name + role/specialty share one 2-column row; five-modality route slots render as a compact 2-column card grid; system prompt area remains visible.
   - P1-4a: catalog search has a FormField label “搜索模型”.
   - P1-4b: Nova/Lin/Mina seed chips removed; saved real members appear as editable chips when present.
   - P1-4c: settings subheader has “← 返回工作区 (Esc)”.
   - P1-4d: footer uses an explicit 1px top line + row structure to avoid the 1dp cross-column step.
   - P2-5a: send icon uses 14px in the 28px circular button.
   - P2-5b: 1024 conflict footer text becomes “解决冲突前锁定重试”.
   - P2-5c: diff line-number column has a 1px right hairline; review footer shares the same footer structure.
   - P2-5d: board/delivery pages keep a return path (“返回对话 ⌘1”).

7. **Collaboration board (real, registry-backed)**
   - Five kanban columns 待办 / 进行中 / 待验收 / 已交付 / 已收尾 mapped over the workspace registry's task records; every session-reported status has a column, and each card keeps its own status pill plus assignee (整组 / 成员) and an updated-at stamp, so grouping never hides state. Empty projects get an honest empty state; the footer states plainly: dispatch happens in the conversation, execution is single-writer, the board only mirrors the registry, no parallel dispatch.
   - `TaskRecord` gained `updated_at` (RFC3339, backward-compatible); the app caches task records per project instead of re-reading the JSON per frame.

8. **Delivery hub (code side real)**
   - 代码交付（当前）reads the live session: task description, state pill, review file list, test status, and a jump into the review. 交付历史 lists closed tasks (kept/reverted/failed/cancelled) from the registry. 图像 / 视频交付 keeps an honest “占位 · 第二批” block: the five-modality routes are configurable, only LLM text executes, nothing pretends to call a provider.

5. **Brand mark (bundled asset package)**
   - `internal/app/assets/brand/woody-mark-light.svg` and `woody-mark-dark.svg` (zero filter/animation) are embedded and selected by the active mygo theme for the top-bar 22dp mark. `icon.png` and mono/16 SVGs are copied into the asset folder for packaging follow-up; the running window uses the theme-bound SVG mark.

6. **Personalized Agent members (create / edit / disable / delete / avatars)**
   - `provider.ConfiguredAgent` carries stable `id`, `display_name`, `personality`, `specialty`, `skills`, `avatar_id`, exec kind/cli, and `disabled`; existing JSON records without these fields still load (id fallback remains, `disabled` reads false). Save keeps the stable id (new random 16-hex id only for new members). Credentials stay boolean.
   - Settings page: name + role/specialty, personality, skills, provider/model binding, prompt; delete goes through a confirmation dialog; 停用/启用 saves immediately.
   - Rail: member rows show the display name (never overwritten by the provider/CLI name), pinned avatar, `已停用` state for disabled members (not selectable), and honest `已删除成员` labels for workgroup entries referencing a deleted member. Disabled members are excluded from the new-workgroup picker.
   - Avatars: the bundled v5.2 sample manifest, packaged verbatim — five Winkfold packs (blocks/doodles/pixels/profiles/stamps), 30 pieces, embedded offline at `internal/app/assets/avatars/winkfold/` with upstream MIT LICENSE/NOTICE. The picker shows a 40dp preview, an `自动` chip (deterministic hash pick by member id), and a 6-per-row grid of all 30 pieces. Rendering goes through mygo `ui.Image`; the art is verified filter-free, style-free, and free of external references, including the clipPath pixels pack. Unknown ids (or a failed parse) fall back to the deterministic initial-letter box; nothing is fetched remotely.

## Screenshots (real mygo window captures)

`docs/archive/screenshots/v51-{1280,1024}-{dm,emptywg,newgroup,switcher,review,conflict,settings,board,delivery}-{light,dark}.png`

Covered states: real member rail with workgroup + group/personal dispatch (dm), honest empty workgroup, new-workgroup dialog, project switcher menu, provider/settings, review, conflict, real board (kanban over fixture task records), real delivery (history + honest image/video placeholder).

## Tests / verification

- `GOTOOLCHAIN=local /snap/bin/go build ./...` passed.
- `GOTOOLCHAIN=local /snap/bin/go vet ./...` passed.
- `GOTOOLCHAIN=local /snap/bin/go test ./...` passed (app/baseline/core/discover/perf/provider/redact/runner/workspace).
- `GOTOOLCHAIN=local /snap/bin/go test -race ./internal/core ./internal/baseline ./internal/runner ./internal/provider` passed; `go test -race -count=2 ./internal/app ./internal/workspace` passed.
- Added `internal/workspace/workspace_test.go` (project/workgroup creation, forbidden name, member dedupe), `internal/app/avatars_test.go` (30-piece bundle parses, filter/style/external-ref free, unknown id falls back, auto pick stable), `internal/provider` personalized-field round-trip + pre-v5.1 config compatibility.

## Limits / honest boundaries

- Workgroup dispatch records assignee/workgroup/task metadata but does not execute parallel multi-agent orchestration; execution still runs one selected agent through the existing session/runner.
- The board mirrors the registry faithfully but dispatch and execution still live in the conversation: one task, one selected member, single-writer. Kanban cards, handoff chains, and a spatial pin canvas are not implemented.
- Provider credentials remain booleans; no real provider call was made; no credentials/endpoints/real provider responses are recorded.
- Avatars cover the bundled 30-piece sample manifest: pinned id, deterministic auto pick, and initial-letter fallback all render offline. The full v5.2 avatar object (`mode auto|pinned|custom_image`, seed, palette, bg_color, shape, custom_image_path), the remaining upstream pieces beyond the bundled 30-piece sample set, an LRU raster cache, and 1024 AvatarStack 3+N are follow-ups. Nothing is fetched remotely.
- The new-project dialog creates registry entries and can open a git repo path; asset-folder projects are stored but have no material-binding workflow yet.
- Footer 1dp-step fix uses a shared footer structure; the previous probe showed left/right footer buttons aligned within the same row metrics in the tester, but real-window pixel review should confirm it on a real display.
- Concurrent-edit protection: 4d14456 semantics, the torn-sample fix (empty truncate-window sample no longer self-clashes; reconcile prefers a complete event-time snapshot without resurrecting deleted paths), and the pure-user concurrent-edit fixes: a run with no process behind it never claims disk writes (revert keeps the user's bytes instead of wiping them), and a revert over a preserved-only user edit succeeds and names the preserved files in `changes.reverted` instead of raising a false conflict gate. Verified against an external repro package (overlay `pureuser` test and `useronly-repro.sh` stub replays).
- 面3 presentation: a reverted task with preserved user edits reports `restored:true` + `preserved_files:[…]` while the tree still differs from the baseline (`baseline_equal:false`). The event data is there; the exact UI wording is still to be aligned in review.
