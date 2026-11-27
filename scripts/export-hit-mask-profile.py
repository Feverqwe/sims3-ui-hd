"""Recover the native hit-mask recipes using stock PNGs and the audited model cache."""

import argparse
from collections import Counter
from contextlib import ExitStack
from gzip import compress
from hashlib import sha256
from io import BytesIO
import json
from pathlib import Path

from PIL import Image

from artwork_model import restore_bottom_edge
from atlas import PNG, effective_resources, key_text, stock_packages
from build_context_thumbnail_archives import digest
from dbpf import index, resource
from hit_masks import double_hit_mask, preserve_hit_coverage
from report_json import read_json
from resize import cache_by_texture_key
from tab_edges import ACTIVE_TAB


NEAREST = "TS3-UI-Stock-HitMask-Keys-Textures.package"
COVERAGE = "TS3-UI-Stock-HitMask-Coverage-Textures.package"


def export_profile(game, receipt, cache):
    mods = Path(receipt["mods"])
    active = {}
    for row in sorted(receipt["packages"], key=lambda row: row["priority"]):
        path = mods / row["path"]
        with path.open("rb") as stream:
            for key, record in index(stream):
                if key[0] == PNG:
                    active[key] = path, record, row
    with ExitStack() as stack:
        original = effective_resources(stack, stock_packages(game), (PNG,))[0]
        cached = cache_by_texture_key(cache)
        packages, rows, unresolved = {}, [], Counter()
        for key, (path, updated, row) in sorted(active.items()):
            if path.name not in {NEAREST, COVERAGE}:
                continue
            if path not in packages:
                if digest(path) != row["sha256"]:
                    raise ValueError(f"The verified mask package changed: {path}")
                packages[path] = stack.enter_context(path.open("rb"))
            final = resource(packages[path], updated)
            stream, record = original[key]
            stock = resource(stream, record)
            with Image.open(BytesIO(stock)) as source, Image.open(BytesIO(final)) as target:
                shape = double_hit_mask(source)
                target_pixels = target.convert("RGBA").tobytes()
                if shape.size != target.size:
                    raise ValueError(f"The hit mask is not ×2 at {key_text(key)}")
                if path.name == NEAREST and shape.tobytes() == target_pixels:
                    mode = "nearest"
                else:
                    for texture in cached[key[1:]]:
                        with Image.open(texture) as model:
                            if model.size == shape.size:
                                art = model.convert("RGBA")
                                mode = "coverage"
                                if key == ACTIVE_TAB:
                                    art = restore_bottom_edge(source.convert("RGBA"), art)
                                    mode = "tab-coverage"
                                if preserve_hit_coverage(source, art).tobytes() == target_pixels:
                                    break
                    else:
                        unresolved[path.name] += 1
                        continue
            rows.append(dict(key=key_text(key), stock=sha256(stock).hexdigest(), expected=sha256(final).hexdigest(),
                             source=Path(stream.name).relative_to(game).as_posix(), priority=row["priority"],
                             path=row["path"], hit_mask=mode))
    return rows, unresolved


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("game", "receipt", "cache", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    args = parser.parse_args()
    rows, unresolved = export_profile(args.game.resolve(), read_json(args.receipt), args.cache)
    if not rows:
        parser.error("No verified stock hit masks found")
    args.output.write_bytes(compress(json.dumps(rows, separators=(",", ":"), sort_keys=True).encode(), mtime=0))
    print(f"Reconstructed mask recipes: {dict(Counter(row['hit_mask'] for row in rows))}. Remaining: {dict(unresolved)}.", flush=True)


if __name__ == "__main__":
    main()
