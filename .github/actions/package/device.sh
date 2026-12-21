#!/usr/bin/env bash
# Run after building the simulator target. Never export an unsigned app
# under an installable IPA name.
set -euo pipefail
root=$PWD
work=$root/$1
archive="$work/Bullseye.xcarchive"
apps="$archive/Products/Applications"
mkdir -p "$apps"
# mygo v0.11 exposes no command to archive without provisioning. Add
# a packaging test in an isolated module copy, leaving cache and CLI intact.
module=$(go list -m -f '{{.Dir}}' github.com/egoist/mygo)
test -f "$module/cmd/mygo/ios.go"
cp -R "$module" "$work/tool"
chmod u+w "$work/tool/cmd/mygo"
cp .github/actions/package/archive_test.go "$work/tool/cmd/mygo/woody_archive_test.go"
WOODY_ROOT="$root" WOODY_ARCHIVE="$apps" go -C "$work/tool" test -tags woody_archive -run '^TestWoodyDeviceBundle$' -timeout 14m -count=1 ./cmd/mygo
app="$apps/Bullseye.app"
python3 - "$archive" "$app" <<'PY'
import datetime, pathlib, plistlib, subprocess, sys
archive, app = map(pathlib.Path, sys.argv[1:])
info = plistlib.loads((app / 'Info.plist').read_bytes())
assert info['CFBundleIdentifier'] == 'dev.woody.companion'
assert info['CFBundleSupportedPlatforms'] == ['iPhoneOS']
assert 'pairing QR' in info['NSCameraUsageDescription'] and info['NSLocalNetworkUsageDescription']
assert (app / 'PrivacyInfo.xcprivacy').is_file()
binary = app / info['CFBundleExecutable']
subprocess.run(['lipo', binary, '-verify_arch', 'arm64'], check=True)
props = {k: info[k] for k in ['CFBundleIdentifier', 'CFBundleShortVersionString', 'CFBundleVersion']}
props.update(ApplicationPath='Applications/Bullseye.app', Architectures=['arm64'])
meta = dict(ArchiveVersion=2, ApplicationProperties=props, CreationDate=datetime.datetime.now(datetime.timezone.utc).replace(tzinfo=None), Name='Bullseye', SchemeName='Bullseye')
(archive / 'Info.plist').write_bytes(plistlib.dumps(meta))
PY
ditto -c -k --keepParent "$archive" "$work/packages/bullseye-ios-arm64-unsigned.xcarchive.zip"
