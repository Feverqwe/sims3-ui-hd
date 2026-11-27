"""Build the verified atlas pages from stock tiles and their audited placements."""

import argparse
from base64 import b64decode
from collections import defaultdict
from contextlib import ExitStack
from functools import lru_cache
from gzip import open as gzip_open
from hashlib import sha256
from io import BytesIO
import json
from pathlib import Path
from tempfile import NamedTemporaryFile
from zlib import decompress as unpack_mask

from PIL import Image

from alpha_weighted_resize import weighted_rgb
from artwork_model import artwork_support, fit_artwork_support
from atlas import DENSITY_GROUP, PNG, UpscaledTiles, effective_resources, stock_packages
from build_context_thumbnail_archives import digest
from build_standalone_texture_profile import cached_path
from dbpf import resource, write_overrides
from edge_padding import pad_weighted_tile
from model_thumbnail_inventory import parse_key
from report_json import write_json
from upscale import upscale_artwork_alpha, upscale_rgb


def checked_source(game, stock, key, archive, expected):
    stream, location = stock[key]
    data = resource(stream, location)
    if Path(stream.name).relative_to(game).as_posix() != archive or sha256(data).hexdigest() != expected:
        raise ValueError(f"Stock atlas source changed: {key}")
    return data


def render_atlas_page(source, row, tiles, edge_colors, coverage):
    size = tuple(n * 2 for n in source.size)
    resized = source.resize(size, Image.Resampling.LANCZOS)
    for rect in row["tiles"]:
        scaled = tuple(n * 2 for n in rect)
        resized.paste(tiles.render(None, source.crop(rect)), scaled)
    stock_alpha = source.getchannel("A")
    alpha = stock_alpha.resize(size, Image.Resampling.LANCZOS)
    for mode, rect in row["alpha"]:
        mask = stock_alpha.crop(tuple(n // 2 for n in rect))
        width, height = rect[2] - rect[0], rect[3] - rect[1]
        if mode == "color":
            enhanced = upscale_artwork_alpha(tiles.network(), mask, (width, height))
        elif mode == "flat":
            enhanced = upscale_rgb(tiles.network(), mask, (width, height)).convert("L")
        else:
            raise ValueError(f"Invalid atlas alpha mode {mode!r}")
        alpha.paste(enhanced, rect)
    if coverage is not None:
        alpha = fit_artwork_support(alpha, coverage)
    resized.putalpha(alpha)
    for rect, stock in row.get("edges", []):
        tile = resized.crop(rect)
        weighted = edge_colors(stock["key"], stock["archive"], stock["sha256"], tile.size) if stock else None
        padded, _, _ = pad_weighted_tile(tile, weighted)
        resized.paste(padded, rect)
    buffer = BytesIO()
    resized.save(buffer, "PNG", **({"compress_level": 3} if coverage is not None else {}))
    return buffer.getvalue()


def build_profile(game, cache, weights, output, rows):
    layers = defaultdict(list)
    for row in rows:
        key = parse_key(row["key"])
        name = Path(row["path"])
        if key[:2] != (PNG, DENSITY_GROUP) or name.is_absolute() or ".." in name.parts or name.suffix != ".package":
            raise ValueError(f"Invalid atlas input: {row['key']}")
        layers[row["path"], row["priority"]].append((key, row))
    if not layers:
        raise ValueError("Empty atlas page selection")
    cache.mkdir(parents=True, exist_ok=True)
    output.mkdir(parents=True)
    with ExitStack() as files:
        stock, _ = effective_resources(files, stock_packages(game), (PNG,))
        tiles = UpscaledTiles(stock, {}, cache / "tiles", weights)

        @lru_cache(maxsize=128)
        def edge_colors(key, source, expected, size):
            data = checked_source(game, stock, parse_key(key), source, expected)
            with Image.open(BytesIO(data)) as image:
                original = image.convert("RGBA")
            if size != tuple(2 * n for n in original.size):
                raise ValueError(f"Unaligned atlas edge source {key}")
            extrema = original.getextrema()
            if extrema[3][0] == extrema[3][1] or all(lo == hi for lo, hi in extrema[:3]):
                return None
            return weighted_rgb(tiles.network(), original, size)

        def payload(key, row):
            original = checked_source(game, stock, (PNG, 0, key[2]), row["source"], row["stock"])
            extent = tuple(row["pixels"])
            size = tuple(2 * n for n in extent)
            bits = unpack_mask(b64decode(row["coverage"], validate=True)) if "coverage" in row else b""
            coverage = Image.frombytes("1", size, bits) if bits else None
            recipe = "atlas-v1:" + sha256(json.dumps(row, sort_keys=True).encode()).hexdigest()
            saved = cached_path(cache, row["stock"], recipe)
            if saved.is_file():
                data = saved.read_bytes()
                with Image.open(BytesIO(data)) as image:
                    if image.format != "PNG" or image.mode != "RGBA" or image.size != size:
                        raise ValueError(f"Invalid cached atlas page {key}")
                    if coverage is not None and artwork_support(image).tobytes() != bits:
                        raise ValueError(f"Cached atlas page changes coverage at {key}")
                    image.load()
                return data
            with Image.open(BytesIO(original)) as image:
                if image.size != extent:
                    raise ValueError(f"Stock atlas extent changed at {key}")
                for l, t, r, b in row["tiles"]:
                    if not (0 <= l < r <= extent[0] and 0 <= t < b <= extent[1]):
                        raise ValueError(f"Invalid atlas tile at {key}")
                data = render_atlas_page(image.convert("RGBA"), row, tiles, edge_colors, coverage)
            with NamedTemporaryFile(dir=cache, suffix=".tmp", delete=False) as file:
                temporary = Path(file.name)
                try:
                    file.write(data)
                    file.close()
                    temporary.replace(saved)
                finally:
                    temporary.unlink(missing_ok=True)
            return data

        packages = []
        for (name, priority), layer in layers.items():
            def updates():
                for number, (key, row) in enumerate(layer, 1):
                    data = payload(key, row)
                    if number == 1 or number % 25 == 0 or number == len(layer):
                        print(f"{Path(name).name}: {number}/{len(layer)} atlas pages", flush=True)
                    yield key, data

            destination = output / name
            write_overrides(destination, updates())
            packages.append(dict(path=name, priority=priority, source=str(destination), sha256=digest(destination)))
    write_json(output / "manifest.json", dict(packages=packages))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("game", "cache", "weights", "profile", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    args = parser.parse_args()
    game, cache, output = (path.resolve() for path in (args.game, args.cache, args.output))
    if any(path.is_relative_to(game) for path in (cache, output)):
        parser.error("The cache and staging directory must be outside the game")
    with gzip_open(args.profile, "rt", encoding="utf-8") as stream:
        rows = json.load(stream)
    build_profile(game, cache, args.weights, output, rows)


if __name__ == "__main__":
    main()
