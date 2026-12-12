# Native shell v5.1

The v5.1 batch adds the Project → Workgroup → Task information architecture on top of v5, merges the audit's 5 visual fixes, and keeps the concurrent-edit protection fix from 4d14456 intact. It does not implement the collaboration board, delivery hub, real multi-agent fan-out execution, VLM/Omni/image/video calls, or Winkfold avatar rasterization/pack rendering beyond a local fallback placeholder.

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
   - P2-5d: board/delivery placeholders add a return path.

5. **Brand mark (Peter asset package)**
   - `internal/app/assets/brand/woody-mark-light.svg` and `woody-mark-dark.svg` (zero filter/animation) are embedded and selected by the active mygo theme for the top-bar 22dp mark. `icon.png` and mono/16 SVGs are copied into the asset folder for packaging follow-up; the running window uses the theme-bound SVG mark.

6. **Personalized Agent member fields (v5.2 foundation, partial UI)**
   - `provider.ConfiguredAgent` now carries stable `id`, `display_name`, `personality`, `specialty`, `skills`, `avatar_id`, exec kind/cli, and disabled flag; existing JSON records remain readable (id fallback remains). Save uses stable id (new random hex id for new members). UI exposes name/role, personality, skills, avatar-id placeholder, and provider/model binding/prompt; full v5.2 avatar picker (Winkfold 5-pack manifest, pinned/auto/custom image, clipPath verification/raster fallback, CLI runtime separation as “non-member runtime” section) is not fully implemented in this batch.

## Screenshots (real mygo window captures)

`docs/screenshots/v51-{1280,1024}-{dm,emptywg,newgroup,switcher,review,conflict,settings,board,delivery}-{light,dark}.png`

Covered states: real member rail with workgroup + group/personal dispatch (dm), honest empty workgroup, new-workgroup dialog, project switcher menu, provider/settings, review, conflict, board/delivery placeholders.

## Tests / verification

- `GOTOOLCHAIN=local /snap/bin/go build ./...` passed.
- `GOTOOLCHAIN=local /snap/bin/go vet ./...` passed.
- `GOTOOLCHAIN=local /snap/bin/go test ./...` passed (app/baseline/core/discover/perf/provider/redact/runner/workspace).
- `GOTOOLCHAIN=local /snap/bin/go test -race ./internal/core ./internal/baseline ./internal/runner ./internal/provider` passed.
- Added `internal/workspace/workspace_test.go` (project/workgroup creation, forbidden name, member dedupe).

## Limits / honest boundaries

- Workgroup dispatch records assignee/workgroup/task metadata but does not execute parallel multi-agent orchestration; execution still runs one selected agent through the existing session/runner.
- Board and delivery remain placeholders.
- Provider credentials remain booleans; no real provider call was made; no credentials/endpoints/real provider responses are recorded.
- Avatar picker/renderer is not complete: avatar_id is stored/displayed as a field and fallback is initial/avatar box; Winkfold SVG pack rendering/clipPath verification/raster cache from the v5.2 manifest is a follow-up. Winkfold MIT LICENSE/NOTICE are preserved at `internal/app/assets/avatars/winkfold/`.
- The new-project dialog creates registry entries and can open a git repo path; asset-folder projects are stored but have no material-binding workflow yet.
- Footer 1dp-step fix uses a shared footer structure; the previous probe showed left/right footer buttons aligned within the same row metrics in the tester, but real-window pixel review should confirm on Peter's side.
- Concurrent-edit protection is the 4d14456 implementation (already verified separately); this v5.1 batch does not change its semantics.
