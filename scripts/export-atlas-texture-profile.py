"""Record verified atlas page inputs and the audited RGB and alpha placements."""

import argparse
from base64 import b64encode
from collections import Counter, defaultdict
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
from atlas import DENSITY_GROUP, PNG, effective_resources, find_atlases, key_text, stock_packages, tiles_by_page
from build_context_thumbnail_archives import digest
from dbpf import index, resource, resource_prefix
from model_thumbnail_inventory import parse_key
from report_json import read_json


BASE = "TS3-UI-Atlas-2x.package"
FLAT = "TS3-UI-Alpha-Icons-2x.package"
COLOR = "TS3-UI-Color-Alpha-Model.package"
EDGES = "TS3-UI-Artwork-Edge-Padding.package"
LAYERS = {BASE, FLAT, COLOR, EDGES}


def box(text):
    return tuple(map(int, text.split(",")))


def export_profile(game, receipt, placements):
    mods = Path(receipt["mods"])
    chains = defaultdict(list)
    for row in sorted(receipt["packages"], key=lambda row: row["priority"]):
        path = mods / row["path"]
        with path.open("rb") as stream:
            for key, record in index(stream):
                if key[:2] == (PNG, DENSITY_GROUP):
                    chains[key].append((path, record, row))
    rejected, rows = Counter(), []
    with ExitStack() as stack:
        stock, _ = effective_resources(stack, stock_packages(game))
        pages = tiles_by_page(find_atlases(stock))
        verified_sources, targets = {}, {}

        def source(key):
            if key not in verified_sources:
                stream, record = stock[key]
                path = Path(stream.name).relative_to(game).as_posix()
                size = unpack_from(">II", resource_prefix(stream, record, 24), 16)
                verified_sources[key] = path, size, sha256(resource(stream, record)).hexdigest()
            return verified_sources[key]

        for key, chain in sorted(chains.items()):
            names = {path.name for path, _, _ in chain}
            if not names <= LAYERS or BASE not in names:
                continue
            original = (PNG, 0, key[2])
            if original not in pages:
                rejected["missing page"] += 1
                continue
            text = key_text(key)
            tiles = pages[original]
            actual = {(key_text(key), tuple(2 * edge for edge in rect)) for rect, key in tiles.items()}
            alpha = []
            for name, mode in ((FLAT, "flat"), (COLOR, "color")):
                if name in names:
                    positions = {(source, box(rect)) for source, rect in placements[mode][text]}
                    if not positions or not positions <= actual:
                        rejected["unaligned alpha"] += 1
                        break
                    alpha += [[mode, rect] for _, rect in sorted(positions)]
            else:
                path, record, row = chain[-1]
                if path not in targets:
                    if digest(path) != row["sha256"]:
                        raise ValueError(f"The verified candidate changed: {path}")
                    targets[path] = stack.enter_context(path.open("rb"))
                data = resource(targets[path], record)
                archive, (width, height), stock_sha = source(original)
                item = dict(key=text, source=archive, stock=stock_sha, pixels=[width, height],
                            priority=row["priority"], path=f"Overrides/Atlases/{path.name}",
                            expected=sha256(data).hexdigest(), tiles=list(tiles), alpha=alpha)
                with Image.open(BytesIO(data)) as image:
                    if image.size != (2 * width, 2 * height) or image.mode != "RGBA":
                        raise ValueError(f"The atlas dimensions do not match ×2 at {text}")
                    if EDGES in names:
                        colors = defaultdict(set)
                        for token, rectangle in placements["edges"][text]:
                            colors[box(rectangle)].add(parse_key(token))
                        if not colors:
                            raise ValueError(f"No edge placements for {text}")
                        edges = []
                        for rect, keys in sorted(colors.items()):
                            l, t, r, b = rect
                            if not (0 <= l < r <= image.width and 0 <= t < b <= image.height):
                                raise ValueError(f"Invalid edge rectangle at {text}")
                            weight = None
                            if len(keys) == 1 and (key := next(iter(keys))) in stock:
                                archive, pixels, digest_value = source(key)
                                if (r - l, b - t) == tuple(2 * edge for edge in pixels):
                                    weight = dict(key=key_text(key), archive=archive, sha256=digest_value)
                            edges.append([rect, weight])
                        item.update(edges=edges, coverage=b64encode(pack_mask(artwork_support(image).tobytes())).decode("ascii"))
                rows.append(item)
    if not rows:
        raise ValueError("No verified atlas pages selected")
    return rows, rejected


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("game", "receipt", "flat", "color", "edges", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    args = parser.parse_args()
    placements = {mode: read_placements(getattr(args, mode)) for mode in ("flat", "color", "edges")}
    rows, rejected = export_profile(args.game.resolve(), read_json(args.receipt), placements)
    args.output.write_bytes(compress(json.dumps(rows, separators=(",", ":"), sort_keys=True).encode(), mtime=0))
    print(f"Recorded {len(rows)} pages, {sum(len(row['tiles']) for row in rows)} RGB tiles. Excluded {dict(rejected)}.", flush=True)


if __name__ == "__main__":
    main()
