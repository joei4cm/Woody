# Native workbench v3

> 历史记录 · 反映当时的功能和限制。当前操作请查看[文档首页](../README.md)。

The v3 workbench uses native mygo controls and the existing task and recovery flows. Its palette is in `internal/app/assets/tokens.json`; geometry and density settings are in `internal/app/tokens.go`.

1. Headers and section content share a 16 dp inset; agent and model rows combine an 8 dp margin with an 8 dp inset.
2. All column subheaders use the same 40/44/48 dp helper. One window-wide hairline joins them; at standard density its lower edge is at 92 dp.
3. Footers use 48/52/56 dp heights with centered actions. The DM composer docks at the bottom, and the provider catalog has an information footer.
4. The header separates the Woody mark, repository, protection status, mode selector and density control.
5. Agent and credential statuses use small vector dots; selected rows use a rounded surface and cedar indicator.
6. Subtle and default borders use translucent light and dark colors.
7. Cedar marks selection and the high-intent DM setup action; ordinary primary actions use ink.
8. Review tabs show change counts, diff rows separate line numbers and markers, and the test drawer meets the footer.
9. Conflict rows retain the user-content notice; disabled retry is left of the resolve action.
10. Provider search and editor inputs align; bound models use a cedar label, comparisons use a quiet container, and delete is a ghost action.
11. The 960–1119, 1120–1399 and 1400+ dp breakpoints set the roster and DM widths and provider split. The narrow header shortens its protection label.
12. Existing button semantics and keyboard shortcuts remain in place.

`internal/app/layout_v3_test.go` checks density sizes, breakpoint values and review controls within window bounds. The `docs/archive/screenshots/before-v3/` archive preserves the eleven previous captures. Current images are captured from native windows at 1280 × 800 dp, with `narrow-1024.png` at 1024 × 720 dp. Both use the display's 2× device scale. The application accepts `--width` and `--height` for window-size verification.
