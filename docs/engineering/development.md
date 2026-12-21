# Developing Woody

[Home](../../README.md) · [Quick start](../guides/quickstart.md) · [Docs](../README.md)

Woody is in alpha. Data formats and behavior can change. Questions, issues and feedback are welcome. Please open an issue before starting a code contribution. For a UI change, include the window size, platform, locale and steps to reproduce. Use fixture data for screenshots.

## Verify

Run these checks from the repository root with the Go toolchain specified in [go.mod](../../go.mod).

```sh
gofmt -l .
go vet ./...
go build ./...
go test ./... -count=1
```

The [CI workflow](../../.github/workflows/ci.yml) runs these checks on Linux. Device gestures, screen readers and battery behavior still require hardware testing.

```sh
go test -race ./internal/app ./internal/companion ./internal/workspace
go test ./internal/perf -run TestBench -v
go run ./cmd/woody-ui --shot board --dark --width 1280 --height 800 --out board.png
```

The screenshot command needs a display. On a headless Linux machine with Xvfb installed, prefix the command with `xvfb-run -a -s "-screen 0 1440x960x24"`.

[Performance methodology and raw samples](performance/perf.md) · [Native client builds](../devices/devices.md#构建与验证) · [Design and interaction checks](../design/README.md)

## CI builds

Open [desktop builds](https://github.com/joei4cm/Woody/actions/workflows/ci.yml) or [mobile builds](https://github.com/joei4cm/Woody/actions/workflows/companion.yml). Sign in to GitHub, select a successful run on `main` and download your target from **Artifacts**. Each workflow runs on pull requests, pushes to `main` and manual dispatch. A newer run for the same PR or ref cancels the older one. Packages expire after 7 days.

Replace `{app}` with `Woody` for the host or `Bullseye` for a client. Each download has its own checksum manifest. Only Woody includes `woody-headless`.

| Artifact | Contents |
| --- | --- |
| `{app}-windows-amd64`, `{app}-windows-arm64` | Windows setup EXE |
| `{app}-linux-amd64`, `{app}-linux-arm64` | DEB, RPM and tar.gz |
| `{app}-darwin-universal` | Ad hoc signed universal DMG for Apple silicon and Intel |
| `Bullseye-android-arm64` | Bullseye APK for testing and AAB, both debug-signed |
| `Bullseye-ios-simulator` | Zipped Bullseye app for the iOS simulator. The separate unsigned ARM64 XCArchive contains the linked Swift host, Go runtime, resources and privacy manifest for iPhone and iPad. |

Use builds from trusted commits. PRs can change the build scripts. After extracting the Actions download, check `SHA256SUMS` with `sha256sum -c SHA256SUMS` on Linux, `shasum -a 256 -c SHA256SUMS` on macOS or compare `Get-FileHash` results in PowerShell. The checksums detect damaged downloads. They do not authenticate the publisher. These are test builds with no release credentials or notarization. For an iPhone or iPad, run `mygo build -platform ios` on a Mac configured for the app’s Apple signing identity and provisioning profile.

To reproduce a package, use the corresponding runner OS and platform SDK. Run the [packaging script](../../.github/actions/package/build.sh) from the repository root with Bash, including Git Bash on Windows. For example, on Linux run the following commands.

```sh
go install "github.com/egoist/mygo/cmd/mygo@$(go list -m -f '{{.Version}}' github.com/egoist/mygo)"
export PATH="$(go env GOPATH)/bin:$PATH"
bash .github/actions/package/build.sh linux/amd64
```

The script prints its output directory under `dist/`. [Woody](../../cmd/woody-ui/mygo.json) and [Bullseye](../../mygo.json) have separate app identifiers and entry points.

## Repository map

| Area | Source |
| --- | --- |
| Desktop, mobile and terminal entry points | [woody-ui](../../cmd/woody-ui/) · [woody-companion](../../cmd/woody-companion/) · [woody-headless](../../cmd/woody-headless/) |
| Session lifecycle and conflict detection | [core](../../internal/core/) · [baseline](../../internal/baseline/) |
| Projects, agents and workgroups | [workspace](../../internal/workspace/) · [team](../../internal/team/) |
| Models, CLI discovery and execution | [provider](../../internal/provider/) · [discover](../../internal/discover/) · [agent](../../internal/agent/) · [runner](../../internal/runner/) |
| Paired devices and distributed work | [link](../../internal/link/) · [fleet](../../internal/fleet/) · [push](../../internal/push/) |
| Native views, shared controls and localization | [app](../../internal/app/) · [assets](../../internal/app/assets/) · [companion](../../internal/companion/) · [locale](../../internal/locale/) |
| Integrations and redaction | [forge](../../internal/forge/) · [extensions](../../internal/extensions/) · [redact](../../internal/redact/) |

## Trust and storage

- **Local files.** Explicit saves under `~/.woody/sessions/` are plaintext and may contain private conversations, drafts and previous file contents. Review the data before saving. Treat traces and project metadata as sensitive even when diagnostic values are redacted.
- **Models.** The provider catalog records whether a key was configured. Avoid including secrets in prompts, test output and file references. Real providers receive the context you send. The scripted demo needs no real model calls.
- **Local tools.** CLI agents, verification commands, multiplexers and stdio MCP servers can run programs with your OS permissions. Listing tools can start a server. Only use trusted projects, binaries and servers. Tool approvals cover requests the adapter reports.
- **Recovery.** Execution snapshots the working tree. Concurrent edits can block automatic recovery. Resolve flagged conflicts before retrying. Generic CLI writes require tracing. The Claude adapter can fall back to step attribution when tracing is unavailable at startup. A detected mid-run tracing failure blocks automatic recovery and retry.
- **Devices.** Sharing starts disabled. A new pairing code defaults to full workbench access, including execution, settings, keep and revert. Choose read-only **before** generating the code for an observer. Revoke devices on the host. Review [host delegation](../devices/host-pool.md) before enabling autonomous handoff.
- **GitHub.** Use the least access required. Review the target repository, branch, commit and outgoing text before authorizing a write. See [the Issue workflow](../collaboration/issue-delivery.md).

## Platform and feature limits

Linux with X11 is the tested desktop baseline. Windows and macOS builds do not provide Linux process tracing. The [local group runner](../collaboration/teams.md) and [cross-host scheduler](../devices/host-pool.md) have different checkout, execution and recovery requirements. Media generation routes and image/video delivery remain placeholders. Pairing uses a reachable host endpoint such as Tailscale Serve. Woody does not include a hosted connection relay.

## Licenses

No project license has been selected. All rights reserved until a license is added. Third-party components retain their own terms, including [mygo](https://github.com/egoist/mygo) (MIT), [fonts](../../internal/app/assets/fonts/README.md) (SIL OFL), [provider marks](../../internal/app/assets/providers/README.md) and the bundled Winkfold avatars ([license](../../internal/app/assets/avatars/winkfold/LICENSE) and [notice](../../internal/app/assets/avatars/winkfold/NOTICE)).

## Preview publishing

The initial public preview is version 0.0.1. Internal development packages previously used 0.1.0. Treat the preview as a clean test install. Mobile build 101 follows the old Android version code 100. Test signing keys can differ, so preserve your work before changing builds.

After the CI and Bullseye push runs **on main** both succeed, tag that exact tip with `v0.0.1_` followed by the first six lowercase hexadecimal characters of its SHA. The [release job](../../.github/workflows/release.yml) uses only successful main runs for that SHA. It checks both architectures and uploaded package checksums, disambiguates the Windows CLI names, creates a draft, then compares GitHub asset digests before publishing as a prerelease. Inspect a failed draft before retrying.

The [device packaging test](../../.github/actions/package/archive_test.go) runs in a temporary copy of the pinned mygo source on macOS. It calls the same device bundler as the CLI and checks the executable and privacy metadata. Revalidate the integration on every mygo upgrade. Use the normal signed mygo build on a provisioned Mac for device distribution.

Set `WOODY_TEST_SCREENSHOTS` to an absolute directory and run `go test ./internal/app ./internal/companion -run 'Test(NotebookPromptKeyboard|NextMobileDraft)$' -count=1` to capture synthetic keyboard and draft states. The Linux amd64 package job uploads these separately as `composer-ux`.
