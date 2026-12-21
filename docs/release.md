## Woody & Bullseye · 0.0.1 public preview

Woody runs projects, conversations and creative workflows on your computer. Bullseye connects to a paired Woody host. Start on a trusted network, verify the host and choose read-only access for monitoring.

- **Settings** — Ctrl+, or ⌘, on the Woody host opens model connections, appearance, layout, devices and updates. Choose a local CLI for its signed-in account, or a model API for a key or local endpoint. Desktop applications are launch shortcuts only.
- **Updates** — Open About & updates in either app. Checks are manual, include previews by default and contact GitHub. Desktop downloads are verified against the official release asset size and SHA-256 before you install them. Linux offers the portable archive. Use the release page to update an existing DEB/RPM. Check the publisher before opening any installer.
- **Follow-ups** — With a suggestion visible, focus the empty composer. Tab on desktop or Space on mobile fills an editable draft. Sending is a separate action.
- **Computer Use** — Review a single action or choose up to 3 or 6 actions. Only mark safe targets. Each decision sends a screenshot to your selected vision model.
- **Creative canvas** — SDXL masks, LoRA, ControlNet, video nodes and live queue previews. Models, local ComfyUI and FFmpeg are separate installations.

| Platform | Downloads |
| --- | --- |
| Windows x64 / ARM64 | `woody-ui` or `bullseye` setup EXE. No publisher signing. |
| macOS Intel / Apple Silicon | Universal DMG. Ad hoc signed, no Apple notarization. |
| Linux x64 / ARM64 | DEB, RPM or tar.gz. |
| Android ARM64 | Bullseye test APK. The AAB is for developers. Both use test signing, which can change between builds. |
| iPhone / iPad | Simulator ZIP for Xcode. The separate ARM64 device XCArchive is unsigned and needs Apple provisioning and signing before installation. No public IPA or TestFlight distribution. |

Use `woody-ui` on the computer running tasks and `bullseye` on any computer, phone or tablet connecting to it. Older clients used the `woody-companion` slug. When migrating between Linux packages, check installed package names and back up pairing data first.

Use `woody-headless` only for command-line operation. Verify the downloaded file against `SHA256SUMS` before installation. This preview is for testing. Back up local work and pairing settings before replacing an earlier build.

**中文说明**　桌面主机选 woody-ui，配对客户端选 Bullseye。空输入框内，桌面按 Tab、移动端按空格采纳追问，编辑后再发送。Android 选测试签名 APK，不保证覆盖安装。iOS 提供模拟器应用与待签名真机归档，不能直接装到手机。macOS 尚未公证，Windows 尚未做发布者签名。
