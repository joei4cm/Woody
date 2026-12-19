#!/usr/bin/env bash
# From the repository root. Inkscape 1.2+ is only needed to regenerate PNGs.
set -euo pipefail
brand=internal/app/assets/brand
export_png() {
  inkscape "$1" --export-type=png --export-width="$2" --export-filename="$3" "${@:4}"
}
export_png "$brand/woody-mark-color.svg" 1024 cmd/woody-ui/resources/icon.png --export-area=-40:-40:1064:1064
export_png "$brand/bullseye-mark-color.svg" 1024 resources/icon.png --export-area=-96:-96:1120:1120
# The central 66 dp circle of Android's 108 dp adaptive layer is safe for all masks.
export_png "$brand/bullseye-mark-color.svg" 1024 cmd/woody-companion/bullseye-foreground.png --export-area=-512:-512:1536:1536
export_png internal/app/assets/svg/color/woody-mark-color.svg 96 "$brand/icon.png"
