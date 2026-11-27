"""Build a bottom-edge correction for the active settings tab sprite."""

import argparse
from contextlib import ExitStack
from io import BytesIO
from pathlib import Path

from alpha_icons import open_png
from artwork_model import restore_bottom_edge
from atlas import PNG, density_key, effective_resources, find_atlases, stock_packages, tiles_by_page
from dbpf import write_overrides


ACTIVE_TAB = (PNG, 0, 0xa6bcada0fd7738df)


def encode(image):
    stream = BytesIO()
    image.save(stream, "PNG")
    return stream.getvalue()


def overrides(stock, hd):
    if ACTIVE_TAB in hd:
        yield ACTIVE_TAB, encode(restore_bottom_edge(open_png(stock, ACTIVE_TAB), open_png(hd, ACTIVE_TAB)))
    hd_tiles = tiles_by_page(find_atlases(hd))
    for page, tiles in sorted(tiles_by_page(find_atlases(stock)).items()):
        selected = [edges for edges, key in tiles.items() if key == ACTIVE_TAB]
        target = density_key(page)
        if not selected or target not in hd:
            continue
        original, current = open_png(stock, page), open_png(hd, target)
        if current.size != tuple(side * 2 for side in original.size):
            raise ValueError("Expected a double-resolution active tab atlas page")
        for edges in selected:
            rectangle = tuple(edge * 2 for edge in edges)
            if hd_tiles.get(target, {}).get(rectangle) != ACTIVE_TAB:
                raise ValueError("Expected the active tab at its doubled atlas rectangle")
            current.paste(restore_bottom_edge(original.crop(edges), current.crop(rectangle)), rectangle)
        yield target, encode(current)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--game", type=Path, required=True)
    parser.add_argument("--hd-package", type=Path, action="append", required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if args.output.resolve().is_relative_to(args.game.resolve()) or any(
            args.output.resolve() == path.resolve() for path in args.hd_package):
        parser.error("use a separate output outside the game installation")
    with ExitStack() as stack:
        stock, _ = effective_resources(stack, stock_packages(args.game))
        hd, _ = effective_resources(stack, args.hd_package)
        entries = list(overrides(stock, hd))
        if not entries:
            raise ValueError("No HD active tab artwork found")
        write_overrides(args.output, entries)
    print(f"Built {len(entries)} active-tab PNG overrides: {args.output}")


if __name__ == "__main__":
    main()
