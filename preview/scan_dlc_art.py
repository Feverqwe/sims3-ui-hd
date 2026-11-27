"""Select installed DLC artwork from the local Steam archives."""

import argparse
from collections import Counter, defaultdict
from hashlib import sha256
from pathlib import Path
import re
from struct import unpack_from

from atlas import PNG, key_text
from dbpf import index, resource, resource_prefix
from native_image_imports import sections
from report_json import write_json


PRODUCT = re.compile(r"(?:EP|SP)[1-9][0-9]*", re.IGNORECASE)
PNG_HEADER = bytes.fromhex("89504e470d0a1a0a0000000d49484452")
THUMBNAIL_TYPE_TABLE = 0x1089780


def installed_product(root):
    packages = root / "GameData/Shared/Packages"
    return (root / "Game/Bin/skuversion.txt").is_file() and packages.is_dir() and any(
        path.is_file() and path.name.lower().startswith("fullbuild") and path.suffix.lower() == ".package"
        for path in packages.iterdir()
    )


def thumbnail_types(executable):
    address = THUMBNAIL_TYPE_TABLE
    for base, payload in sections(executable.read_bytes(), names={b".data", b".rdata"}).values():
        if base <= address and address + 96 <= base + len(payload):
            families = unpack_from("<24I", payload, address - base)
            if len(set(families)) == len(families) and all(value and value % 4 == 0 for value in families):
                return {family + tier for family in families for tier in range(4)}
    raise ValueError("Expected the Steam thumbnail storage type table")


def archives_in(root):
    for directory, extensions in (("GameData/Shared", {".package", ".world"}),
                                  ("Thumbnails", {".package"})):
        for path in (root / directory).rglob("*"):
            if path.suffix.lower() in extensions and path.is_file():
                if not path.resolve().is_relative_to(root):
                    raise ValueError(f"Archive escaped its stock product directory: {path}")
                yield path


def png_resources(path, kinds, keys=None):
    with path.open("rb") as stream:
        for key, record in index(stream):
            if key[0] not in kinds or record[2] == 0xffffffff or (keys is not None and key not in keys):
                continue
            header = resource_prefix(stream, record, 24)
            if len(header) == 24 and header.startswith(PNG_HEADER):
                size = unpack_from(">II", header, 16)
                yield key, size, sha256(resource(stream, record)).hexdigest()


def archive_source(game, path, originals):
    if not originals or not path.is_relative_to(game):
        return path
    return originals.get(path.relative_to(game).as_posix(), path)


def scan(game, executable, originals=None, *, ui=True, thumbnails=True):
    game = game.resolve()
    products = [path for path in sorted(game.iterdir()) if PRODUCT.fullmatch(path.name) and installed_product(path)]
    if not products:
        return dict(archives=[], resources=[], summary={}, read_errors=[], tutorial_keys_found=[])
    kinds = thumbnail_types(executable) if thumbnails else set()
    if ui:
        kinds.add(PNG)
    archive_rows, entries = [], []
    keys = set()
    for product in products:
        if product.resolve() != product:
            raise ValueError(f"Product directory is redirected: {product}")
        for path in sorted(archives_in(product)):
            relative = path.relative_to(game).as_posix()
            counts = Counter()
            for key, size, digest in png_resources(archive_source(game, path, originals), kinds):
                keys.add(key)
                kind = "ui_png" if key[0] == PNG else "thumbnail"
                counts[kind] += 1
                entries.append((key, dict(path=relative, key=key_text(key), kind=kind, pixels=size, sha256=digest)))
            archive_rows.append(dict(path=relative, size=path.stat().st_size, counts=dict(counts)))

    hashes = defaultdict(set)
    ui_archives = [path for path in (game / "Game/Bin/UI").glob("*.package") if path.is_file()]
    for path in sorted([*archives_in(game), *ui_archives]):
        for key, _, digest in png_resources(archive_source(game, path, originals), kinds, keys):
            hashes[key].add(digest)

    summary = defaultdict(Counter)
    for key, row in entries:
        stock = hashes[key]
        state = "identical" if row["sha256"] in stock else "changed" if stock else "new"
        summary[row["kind"]][state] += 1
        row["state"] = state
    return dict(archives=archive_rows, resources=[row for _, row in entries], summary=summary,
                read_errors=[], tutorial_keys_found=[])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--game", type=Path, required=True)
    parser.add_argument("--stock-exe", type=Path, help="override the stock executable for an offline replay")
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if args.output.resolve().is_relative_to(args.game.resolve()):
        parser.error("Write the inventory outside the game installation")
    inventory = scan(args.game, args.stock_exe or args.game / "Game/Bin/TS3W.exe")
    args.output.parent.mkdir(parents=True, exist_ok=True)
    write_json(args.output, inventory)
    print(f"Scanned {len(inventory['archives'])} installed DLC archives with {len(inventory['resources'])} PNGs.")


if __name__ == "__main__":
    main()
