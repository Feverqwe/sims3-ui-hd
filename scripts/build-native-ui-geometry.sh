#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 1 ]]; then
    echo "Usage: $0 output.bin" >&2
    exit 2
fi

output=$(realpath -m -- "$1")
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
temp=$(mktemp -d)
trap 'rm -rf -- "$temp"' EXIT

assemble() {
    local source=$1 name=$2
    shift 2
    as --32 -I "$root/patches" --defsym UI_SCALE_150=1 "$@" \
        -o "$temp/$name.o" "$root/patches/$source.S"
}

assemble ui-geometry-150 entry
assemble native-checkbox checkbox
assemble native-hud-buttons hud
assemble native-compound-sheets sheets
assemble native-standard-slider slider
assemble legacy-slider-atlas legacy-slider
assemble compact-nine-slice-mask compact-mask
assemble frame-preferred-size preferred
assemble frame-preferred-size layout --defsym PROJECT_LAYOUT=1 --defsym PREVIOUS_PREFERRED=0x128e000
assemble dialog-slice-scale dialog
assemble button-slice-scale button
assemble scrollbar-geometry-150 scrollbar
assemble std-fallback-frame fallback
assemble browser-page-zoom browser-zoom
assemble browser-scrollbar-install browser-install
assemble browser-scrollbar-arrow browser-arrow
assemble browser-scrollbar-bevel browser-bevel
assemble browser-scrollbar-thumb-length browser-length
assemble browser-scrollbar-thumb-position browser-position
ld -m elf_i386 --section-start=.text=0 -e browser_scrollbar_install \
    -o "$temp/browser-scrollbars.elf" "$temp/browser-install.o" "$temp/browser-arrow.o" \
    "$temp/browser-bevel.o" "$temp/browser-length.o" "$temp/browser-position.o"
objcopy --only-section=.text -O binary "$temp/browser-scrollbars.elf" "$temp/scrollbar.bin"
assemble browser-scrollbar-view browser-view -I "$temp"

# Link at the first address after the verified stock-relative native profile.
ld -m elf_i386 --section-start=.text=0x12bb000 -e 0x12bb000 \
    -o "$temp/ui-geometry.elf" "$temp/entry.o" "$temp/checkbox.o" "$temp/hud.o" \
    "$temp/sheets.o" "$temp/slider.o" "$temp/preferred.o" "$temp/layout.o" "$temp/dialog.o" "$temp/button.o" \
    "$temp/scrollbar.o" "$temp/fallback.o" "$temp/browser-zoom.o" "$temp/browser-view.o" \
    "$temp/legacy-slider.o" "$temp/compact-mask.o"
objcopy --only-section=.text -O binary "$temp/ui-geometry.elf" "$output"
