"""Export the audited base thumbnail selection without image or game archive data."""

import argparse
from gzip import compress
from pathlib import Path
import json

from build_context_thumbnail_archives import digest
from report_json import read_json


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("game", "inventory", "manifest", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    args = parser.parse_args()
    if args.output.resolve().is_relative_to(args.game.resolve()):
        parser.error("Write the profile outside the game")
    inventory, manifest = read_json(args.inventory), read_json(args.manifest)
    original = {row["path"]: row["original_sha256"] for row in manifest["contextual_archives"]}
    rows = {}
    for row in inventory["other"]:
        rows.setdefault(row["path"], {})[row["key"]] = row["pixels"]
    if original.keys() != {name for name in rows if "/NonPackaged/" in name}:
        raise ValueError("The verified manifest and source selection disagree on the context archives")
    global_packages = [row for row in manifest["packages"] if row["path"].endswith("Thumbnail-Model.package")]
    if len(global_packages) != 2:
        raise ValueError("The verified manifest must contain the two global thumbnail packages")
    bundled = {f"Thumbnails/{name}.package": digest(args.game / f"Thumbnails/{name}.package")
               for name in ("AllThumbnails", "CasThumbnails")}
    archive_hashes = {name: original[name] if name in original else digest(args.game / name) for name in rows}
    data = dict(bundled=bundled, bundled_keys=inventory["bundled_keys"], records=rows,
                archives=archive_hashes, context=sorted(original),
                packages={row["path"]: row["priority"] for row in global_packages})
    args.output.write_bytes(compress(json.dumps(data, separators=(",", ":"), sort_keys=True).encode(), mtime=0))


if __name__ == "__main__":
    main()
