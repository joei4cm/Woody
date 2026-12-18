# Native design v2

> 历史记录 · 反映当时的功能和限制。当前操作请查看[文档首页](../README.md)。

The native mygo interface uses the neutral light/dark palette and cedar accent in `internal/app/assets/tokens.json`, adapted from the v2 token palette. The existing desktop appearance and high-contrast overrides remain in effect.

- `header` combines repository switching, branch and protection status with the Woody mark, centers the DM/Provider segmented control, and keeps density at the right. Header and control heights follow the three density presets.
- The roster, composer, plan, review, failure and Provider pane headers share the density-specific subheader height and bottom hairline; Provider explanations are in the content area.
- The footer uses density-specific height and controls; the composer send row uses the same density-specific control height.
- Agent and model selections use inset rounded active surfaces. Agent status is a semantic dot and text; installed-but-unverified and not-logged-in remain separate states.
- Virtualized event, model and diff lists retain `ui.List` and have 16 dp of bottom padding. The model list keeps its scroll state across frames; the last row and padding were checked by scrolling a native window to the end.
- The DM notice no longer duplicates repository protection, and unverified login is a quiet line. Snapshot protection is still described at plan confirmation and before revert.
- Actions no longer prepend a play triangle; the Provider comparison input and action share a row.
- Plan steps use a soft surface, diff files use a segmented selector, and conflict files are single-line monospace rows beneath a soft danger notice.

The original eleven captures are in `screenshots/before-v2/`; matching new files are in `screenshots/`. All captures use a 1280 × 800 native window on `DISPLAY=:0`; the focus capture uses the automation plugin to focus the repository selector. The two icon sheets are unchanged.

Verification includes the full Go build, vet and test suite, native light/dark and density captures, and the real scripted-agent task used by the performance harness. Performance data and measurement limitations are recorded in `perf.md`. The diff presentation mark ends when the review view is built, not at GPU scanout; the scripted agent can produce a sub-millisecond first progress result rounded to zero. GPU memory is unavailable per process on this host.
