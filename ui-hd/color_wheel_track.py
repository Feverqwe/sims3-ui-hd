"""Preserve the HD track's logical dimensions for the legacy color-wheel slider."""

import argparse
from contextlib import ExitStack
from io import BytesIO
from pathlib import Path
from struct import pack

from PIL import Image

from atlas import DENSITY_GROUP, KEY, PNG, RECT, UITX, density_key, effective_resources, read_map, read_page
from dbpf import resource, write_overrides

TRACK_MAP = UITX, 0, 0xcf8d26a10195aa16
TRACK = PNG, 0, 0x047baf8543877ea2
# A dedicated atlas page whose logical dimensions equal its physical dimensions.
TRACK_PAGE = PNG, 0x41544c31, TRACK[2]


def track_pixels(catalog, page, edges):
    left, top, right, bottom = edges
    with Image.open(BytesIO(read_page(catalog, page))) as image:
        if left < 1 or top < 1 or right >= image.width or bottom >= image.height:
            raise ValueError("The HD track has no one-texel border")
        return image.crop((left - 1, top - 1, right + 1, bottom + 1)).convert("RGBA")


def valid_full_size_track(catalog, stock, candidate):
    if candidate.source != TRACK or candidate.page != TRACK_PAGE or TRACK_PAGE not in catalog:
        return False
    original = next((tile for tile in stock.tiles if tile.source == TRACK), None)
    if original is None or (page := density_key(original.page)) not in catalog:
        return False
    expected = track_pixels(catalog, page, tuple(2 * edge for edge in original.edges))
    actual = track_pixels(catalog, candidate.page, candidate.edges)
    return actual.size == expected.size and actual.tobytes() == expected.tobytes()


def track_overrides(catalog):
    if TRACK_PAGE in catalog:
        raise ValueError("The dedicated color-wheel atlas page already exists")
    if TRACK_MAP not in catalog:
        raise ValueError("Missing HD color-wheel atlas map")
    atlas = read_map(resource(*catalog[TRACK_MAP]))
    matches = [tile for tile in atlas.tiles if tile.source == TRACK]
    if len(matches) != 1 or matches[0].page[1] != DENSITY_GROUP:
        raise ValueError("Expected one tagged color-wheel track tile")
    tile = matches[0]
    left, top, right, bottom = tile.edges
    width, height = right - left, bottom - top
    if (width, height) != (400, 20):
        raise ValueError(f"Expected a 400×20 HD track, got {width}×{height}")

    # Copy a one-texel border as well, preserving the existing sampling at
    # tile edges. Allocate a small power-of-two backing for the legacy path.
    encoded = BytesIO()
    extracted = track_pixels(catalog, tile.page, tile.edges)
    new_page = Image.new("RGBA", (512, 32))
    new_page.paste(extracted, (0, 0))
    new_page.save(encoded, "PNG")

    entries = 8 + KEY.size * len(atlas.pages)
    new_key = KEY.pack(TRACK_PAGE[2], TRACK_PAGE[0], TRACK_PAGE[1])
    data = bytearray(pack("<I", len(atlas.pages) + 1) + atlas.data[4:entries]
                     + new_key + atlas.data[entries:])
    offset = tile.offset + KEY.size
    data[offset - KEY.size:offset] = new_key
    RECT.pack_into(data, offset, 1, 1, width + 1, height + 1)
    updated = read_map(data)
    for before, after in zip(atlas.tiles, updated.tiles, strict=True):
        if after.source != before.source:
            raise ValueError("The color-wheel delta changes an atlas source ID")
        expected = (TRACK_PAGE, (1, 1, width + 1, height + 1)) if before == tile else (before.page, before.edges)
        if (after.page, after.edges) != expected:
            raise ValueError("The color-wheel delta changes unexpected atlas coordinates")
    return [(TRACK_MAP, bytes(data)), (TRACK_PAGE, encoded.getvalue())]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--atlas", type=Path, required=True, help="tagged HD UI atlas package")
    parser.add_argument("--overlay", type=Path, action="append", default=[])
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    sources = [args.atlas, *args.overlay]
    if args.output.resolve() in {path.resolve() for path in sources}:
        parser.error("choose an output path separate from the input packages")
    with ExitStack() as stack:
        catalog, _ = effective_resources(stack, sources)
        overrides = track_overrides(catalog)
    write_overrides(args.output, overrides)


if __name__ == "__main__":
    main()
