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
    # Preserve the desktop package slug and Android application ID.
    for file in "$work"/android/woody-companion-*.{apk,aab}; do
      cp "$file" "$out/bullseye-${file##*/woody-companion-}"
    done
    "$ANDROID_HOME/build-tools/36.0.0/apksigner" verify "$out"/*.apk
    ;;
  ios/simulator)
    mygo build -platform "$platform" -o "$work"
    # Preserve the bundle structure and executable bit inside the Actions ZIP.
    codesign --verify --deep --strict "$work"/ios-simulator/*.app
    ditto -c -k --keepParent "$work"/ios-simulator/*.app "$out/bullseye-simulator.zip"
    # mygo requires an Apple identity to export a device IPA. Compile the Go
    # archive against the device SDK separately without provisioning secrets.
    sdk=$(xcrun --sdk iphoneos --show-sdk-path)
    clang=$(xcrun --sdk iphoneos --find clang)
    GOOS=ios GOARCH=arm64 CGO_ENABLED=1 CC="$clang -target arm64-apple-ios17.0 -isysroot $sdk" \
      go build -trimpath -buildmode=c-archive -o "$work/companion-ios-arm64.a" ./cmd/woody-companion
    ;;
  *)
    echo "Unsupported target: $platform" >&2
    exit 1
    ;;
esac

(
  cd "$out"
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
echo "Packages: $out"
if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
  printf 'target=%s\ndirectory=%s\n' "$target" "$out" >> "$GITHUB_OUTPUT"
fi
