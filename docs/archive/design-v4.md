# Native workbench v4

> 历史记录 · 反映当时的功能和限制。当前操作请查看[文档首页](../README.md)。

The v4 pass compares the native workbench with Orca's compact pane density and Cindy's form and surface rules. It keeps the existing task, recovery, conflict, and event behavior.

## Required corrections

1. Provider fields use one helper: a 12.5 dp medium label, a 6 dp gap, the control, then an optional 11.5 dp hint. The agent name label is above its input.
2. Both provider panes use a 16 dp horizontal inset. Single-line inputs are 32 dp high at standard density, 28 dp compact and 36 dp comfortable, with an 8 dp radius, 10 dp horizontal padding, and centered text. The search and name fields share top and bottom edges.
3. The bound-model credential state has no bordered badge. It uses a 6 dp dot, a 6 dp gap, and 12 dp medium text. A found credential still says that only a real call proves connectivity.
4. The DM composer is an inset rounded card with a 12 dp radius, elevated surface, control border, and light shadow. Its shortcut stays at the lower left and its 28 dp circular send button at the lower right. The old full-width divider is gone.
5. Both provider panes use the same 48 dp footer helper, 44 dp compact and 52 dp comfortable. Their content centers are level in the layout test.
6. Agent rows are 44 dp high and center the status against the row. Selected text stays on the shared axis, with the 2.5 dp cedar mark inset at left 2 dp. Status dots use a 6 dp gap.
7. The conflict footer places the locked-retry notice on the left and groups the disabled retry with the primary resolve action on the right.

## Shared visual changes

The header is 40 dp and each subheader is 36 dp at standard density, totaling 76 dp. Compact and comfortable use 38/34 and 44/40. The window still draws one shared subheader hairline. Surfaces use the explicit base, elevated, and subtle colors, and text uses the explicit five-step palette rather than opacity. Counts and timestamps use interface type with tabular figures; code, diffs, paths, branches, commands, and shortcuts remain monospace. User messages are compact right-aligned bubbles. Diff rows use a 40 dp numbered gutter, a 1 dp divider, and an 18 dp marker column. Responsive widths are 212/312, 240/356, and 260/396, with provider splits of 0.44, 0.45, and 0.44.

## Evidence and limits

The previous captures are unchanged in `docs/archive/screenshots/before-v4/`. New native captures are the eight light/dark DM, review, provider, and conflict images, two density images, `focus-ring.png`, and the three `narrow-1024-*.png` images. Layout tests cover field order, input height, insets, footer centers, row height, diff gutter width, breakpoints, and narrow-window clipping. Native keyboard checks confirmed Tab order, the focus ring, Space and Enter mode activation, and the send shortcut. The composer is anchored to the pane bottom so its send control shares the footer center; the tests measure that result rather than proving every intermediate device pixel. Allocation checks remain fixture-specific and do not prove every live state avoids new per-frame allocations.
