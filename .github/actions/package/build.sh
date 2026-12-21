#!/usr/bin/env bash
# Run at the repository root with the mygo CLI on PATH.
set -euo pipefail
platform=${1:?expected a mygo platform}
target=${platform/\//-}
arch=${platform#*/}
mkdir -p dist
# Never pick up artifacts left by a different target, rerun or signing setup.
work=$(mktemp -d dist/build.XXXXXXXX)
out="$work/packages"
mkdir "$out"
# Embed the exact build identity, even when the platform tool strips VCS info.
stamp=internal/upgrade/ci_version.go
[[ ! -e "$stamp" ]] || exit 1
trap 'rm -f "$stamp"' EXIT
python3 - "$stamp" <<'PY'
import json, pathlib, re, subprocess, sys
version = json.loads(pathlib.Path("mygo.json").read_text())["version"]
assert version == json.loads(pathlib.Path("cmd/woody-ui/mygo.json").read_text())["version"]
assert re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version)
sha = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
assert re.fullmatch(r"[0-9a-f]{40}", sha)
pathlib.Path(sys.argv[1]).write_text(f'package upgrade\n\nfunc init() {{ version, revision = "{version}", "{sha}" }}\n')
PY
cli="$work/woody-headless"

case "$platform" in
  linux/amd64|linux/arm64|windows/amd64|windows/arm64|darwin/universal)
    mygo build -platform "$platform" -o "../../$work/host" ./cmd/woody-ui
    mygo build -platform "$platform" -o "$work/companion"
    for app in host companion; do
      dir="$work/$app/$target"
      case "$platform" in
        linux/*)
          [[ $(dpkg-deb -f "$dir"/*.deb Architecture) == "$arch" ]]
          cp "$dir"/*.tar.gz "$dir"/*.deb "$dir"/*.rpm "$out/"
          ;;
        windows/*)
          cp "$dir"/*-setup-*.exe "$out/"
          ;;
        darwin/*)
          codesign --verify --deep --strict "$dir"/*.app
          cp "$dir"/*.dmg "$out/"
          ;;
      esac
    done

    # Upload archives on Unix so extraction preserves executable permissions.
    case "$platform" in
      windows/*)
        GOOS=windows GOARCH="$arch" go build -trimpath -o "$out/woody-headless.exe" ./cmd/woody-headless
        ;;
      *)
        if [[ "$platform" == darwin/* ]]; then
          for cpu in amd64 arm64; do
            GOARCH="$cpu" go build -trimpath -o "$cli-$cpu" ./cmd/woody-headless
          done
          lipo -create "$cli-amd64" "$cli-arm64" -output "$cli"
          codesign --force --sign - "$cli"
        else
          GOOS=linux GOARCH="$arch" go build -trimpath -o "$cli" ./cmd/woody-headless
        fi
        tar -czf "$out/woody-headless-$target.tar.gz" -C "$work" woody-headless
        ;;
    esac
    ;;
  android/arm64)
    mygo build -platform "$platform" -o "$work"
    cp "$work"/android/bullseye-*.{apk,aab} "$out/"
    "$ANDROID_HOME/build-tools/36.0.0/apksigner" verify "$out"/*.apk
    ;;
  ios/simulator)
    mygo build -platform "$platform" -o "$work"
    # Preserve the bundle structure and executable bit inside the Actions ZIP.
    codesign --verify --deep --strict "$work"/ios-simulator/*.app
    ditto -c -k --keepParent "$work"/ios-simulator/*.app "$out/bullseye-simulator.zip"
    bash .github/actions/package/device.sh "$work"
    ;;
  *)
    echo "Unsupported target: $platform" >&2
    exit 1
    ;;
esac

# A download is either the Woody host or the Bullseye remote client.
mkdir "$out/Bullseye"
for file in "$out"/bullseye*.*; do
  [[ -s "$file" ]] || exit 1
  mv "$file" "$out/Bullseye/"
done
case "$platform" in
  android/*|ios/*) ;;
  *)
    mkdir "$out/Woody"
    mv "$out"/woody-* "$out/Woody/"
    ;;
esac
for brand in "$out"/*; do
(
  cd "$brand"
  for file in *; do
    [[ -f "$file" && -s "$file" ]] || { echo "Missing or empty package: $file" >&2; exit 1; }
  done
  if command -v sha256sum >/dev/null; then
    sha256sum * > SHA256SUMS
  else
    shasum -a 256 * > SHA256SUMS
  fi
  cat SHA256SUMS
)
done
echo "Packages: $out"
if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
  printf 'target=%s\ndirectory=%s\n' "$target" "$out" >> "$GITHUB_OUTPUT"
fi
