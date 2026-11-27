"""Find DLC PNGs whose atlas, mask, or override roles affect archive staging."""

import argparse
from collections import Counter
from pathlib import Path
from struct import unpack_from
from xml.etree import ElementTree as ET

from atlas import PNG, UITX, key_text, read_map, stock_packages
from build_shipped_thumbnail_art import GAME
from dbpf import index, resource, resource_prefix
from density_records import base_density_records, grouped_density_table
from model_thumbnail_inventory import parse_key
from report_json import read_json, write_json
from resize import LAYOUT


def scan(game, inventory, manifest, originals=None):
    from scan_dlc_art import archive_source

    rows = [row for row in inventory["resources"] if row["kind"] == "ui_png" and row["state"] != "identical"]
    if not rows:
        return dict(layout_count=0, counts={}, rows=[])
    keys = {parse_key(row["key"]) for row in rows}
    doubled_sizes = {parse_key(row["key"]): tuple(2 * n for n in row["pixels"]) for row in rows}
    image = Path(manifest["exe"]["source"]).read_bytes()
    density = {(0, instance): dims for instance, dims in base_density_records(image).items()}
    density.update(grouped_density_table(image)[1])

    packages = {game / row["path"] for row in inventory["archives"]}
    packages.update(stock_packages(game))
    packages.update(game.glob("GameData/Shared/DeltaPackages/*/*.package"))
    overrides = {Path(row["source"]) for row in manifest["packages"]}
    pages, tiles, masks, aliased, stock_size_conflicts = set(), set(), set(), set(), set()
    layout_count = 0
    for path in sorted(packages | overrides):
        with archive_source(game, path, originals).open("rb") as stream:
            for key, record in index(stream):
                if path in overrides and key in keys:
                    aliased.add(key)
                if record[2] == 0xffffffff:
                    continue
                if key[0] == UITX:
                    atlas = read_map(resource(stream, record))
                    pages.update(atlas.pages)
                    tiles.update(tile.source for tile in atlas.tiles)
                elif key[0] == LAYOUT:
                    tree = ET.fromstring(resource(stream, record))
                    layout_count += 1
                    masks.update(prop.attrib["key"].lower() for prop in tree.iter("prop")
                                 if prop.get("key") and prop.get("name") in {"HitMask", "DrawMask"})
                elif key in keys and path in packages:
                    header = resource_prefix(stream, record, 24)
                    if header[12:16] == b"IHDR" and unpack_from(">II", header, 16) == doubled_sizes[key]:
                        stock_size_conflicts.add(key)

    tutorials = set(inventory["tutorial_keys_found"])
    counts, classified = Counter(), []
    for row in rows:
        key = parse_key(row["key"])
        base = PNG, 0, key[2]
        tags = [tag for tag, entries in (("atlas_page", pages), ("atlas_tile", tiles),
                                        ("active_override", aliased)) if key in entries or base in entries]
        if key in tiles:
            tags.append("exact_atlas_tile")
        if row["key"] in masks or key_text(base) in masks:
            tags.append("mask")
        if row["key"] in tutorials:
            tags.append("tutorial")
        if (registered := density.get(key[1:])) is not None and registered != doubled_sizes[key]:
            tags.append("density_conflict")
        if key in stock_size_conflicts:
            tags.append("density_conflict")
        counts.update(tags or ["standalone"])
        classified.append(dict(row, tags=tags))
    return dict(layout_count=layout_count, counts=counts, rows=classified)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--game", type=Path, default=GAME)
    for name in ("inventory", "manifest", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    args = parser.parse_args()
    report = scan(args.game, read_json(args.inventory), read_json(args.manifest))
    write_json(args.output, report)
    print(dict(report["counts"]))


if __name__ == "__main__":
    main()
