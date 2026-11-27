"""Select verified model-alpha textures that use a full standalone stock PNG."""

import argparse
from base64 import b64encode
from collections import Counter
from contextlib import ExitStack
from gzip import compress
from hashlib import sha256
from io import BytesIO
import json
from pathlib import Path
from struct import unpack_from
from zlib import compress as pack_mask

from PIL import Image

from artwork_model import artwork_support
from artwork_placements import read_placements
from atlas import PNG, effective_resources, key_text, stock_packages
from build_context_thumbnail_archives import digest
from dbpf import index, resource, resource_prefix
from report_json import read_json
from resize import cache_by_texture_key


MODES = {"TS3-UI-Alpha-Icons-2x.package": "flat", "TS3-UI-Color-Alpha-Model.package": "color"}
EDGES = "TS3-UI-Artwork-Edge-Padding.package"


def matching_rgb(payload, cached):
    for path in cached:
        previous = path.read_bytes()
        if previous == payload:
            return True
        with Image.open(BytesIO(payload)) as target, Image.open(BytesIO(previous)) as model:
            if target.size == model.size and target.convert("RGB").tobytes() == model.convert("RGB").tobytes():
                return True
    return False


def export_profile(game, receipt, placements, cache):
    mods = Path(receipt["mods"])
    active, alpha, rgb = {}, {}, {}
    for row in sorted(receipt["packages"], key=lambda row: row["priority"]):
        path = mods / row["path"]
        with path.open("rb") as stream:
            for key, record in index(stream):
                if key[0] != PNG:
                    continue
                active[key] = path, record, row
                if path.name in MODES:
                    alpha[key] = MODES[path.name]
                elif path.name != EDGES:
                    rgb[key] = path, record
    with ExitStack() as stack:
        stock = effective_resources(stack, stock_packages(game), (PNG,))[0]
        candidates, rows = {}, []
        cached = cache_by_texture_key(cache)

        def file(path):
            if path not in candidates:
                candidates[path] = stack.enter_context(path.open("rb"))
            return candidates[path]

        checked = set()
        for key, (path, record, row) in sorted(active.items()):
            mode = alpha.get(key)
            padded = path.name == EDGES
            if mode is None or key not in stock or key not in rgb or (not padded and path.name not in MODES):
                continue
            text = key_text(key)
            if not any(source == text for source, _ in placements[mode][text]):
                continue
            if path not in checked:
                if digest(path) != row["sha256"]:
                    raise ValueError(f"The verified candidate changed: {path}")
                checked.add(path)
            out = file(path)
            width, height = unpack_from(">II", resource_prefix(out, record, 24), 16)
            box = {(text, f"0,0,{width},{height}")}
            if placements[mode][text] != box or (padded and placements["edges"][text] != box):
                continue
            previous, rgb_record = rgb[key]
            if not cached[key[1:]] or not matching_rgb(resource(file(previous), rgb_record), cached[key[1:]]):
                continue
            stream, original = stock[key]
            extents = unpack_from(">II", resource_prefix(stream, original, 24), 16)
            if (width, height) != tuple(2 * edge for edge in extents):
                raise ValueError(f"The verified artwork is not ×2 at {text}")
            reference = resource(out, record)
            item = dict(key=text, source=Path(stream.name).relative_to(game).as_posix(),
                        stock=sha256(resource(stream, original)).hexdigest(),
                        expected=sha256(reference).hexdigest(), pixels=extents,
                        alpha=mode, edge_padding=padded, priority=row["priority"],
                        path=f"Overrides/Artwork/{path.name}")
            if padded:
                with Image.open(BytesIO(reference)) as image:
                    mask = artwork_support(image)
                    item["coverage"] = b64encode(pack_mask(mask.tobytes())).decode("ascii")
            rows.append(item)
    if not rows:
        raise ValueError("No full-image model artwork matches the verified input")
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("game", "receipt", "cache", "flat", "color", "edges", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    args = parser.parse_args()
    placements = {mode: read_placements(getattr(args, mode)) for mode in ("flat", "color", "edges")}
    rows = export_profile(args.game.resolve(), read_json(args.receipt), placements, args.cache)
    args.output.write_bytes(compress(json.dumps(rows, separators=(",", ":"), sort_keys=True).encode(), mtime=0))
    print(dict(Counter((row["alpha"], row["edge_padding"]) for row in rows)), flush=True)


if __name__ == "__main__":
    main()
