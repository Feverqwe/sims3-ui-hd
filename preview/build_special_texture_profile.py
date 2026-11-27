"""Rebuild verified special UI artwork from stock crops and pixel corrections."""

import argparse
from collections import defaultdict
from contextlib import ExitStack
from functools import lru_cache
from hashlib import sha256
from io import BytesIO
import json
from pathlib import Path
from zipfile import ZipFile

from PIL import Image, ImageChops

from atlas import PNG, UpscaledTiles, crop_with_border
from build_context_thumbnail_archives import digest
from build_atlas_texture_profile import render_atlas_page
from build_standalone_texture_profile import cached_path
from dbpf import index, resource, write_overrides
from model_thumbnail_inventory import parse_key
from report_json import write_json
from resize import cached_standalone


def backing_crop(page, crop, size):
    region = crop_with_border(page, tuple(2 * edge for edge in crop))
    full = Image.new("RGBA", size)
    full.paste(region, (0, 0))
    return full


def stock_reference(artwork, row):
    size = tuple(row["pixels"])
    mode = {"nearest": Image.Resampling.NEAREST, "lanczos": Image.Resampling.LANCZOS}[row["method"]]
    if crop := row["crop"]:
        x0, y0, x1, y1 = crop
        if not (0 <= x0 < x1 <= artwork.width and 0 <= y0 < y1 <= artwork.height):
            raise ValueError(f"Invalid stock crop: {row['key']}")
        if row.get("backing"):
            # Predict the tile and its one-texel HD border from the original.
            source = artwork.crop((x0 - 1, y0 - 1, x1 + 1, y1 + 1))
            source = source.resize((2 * source.width, 2 * source.height), mode)
            return backing_crop(source, (1, 1, x1 - x0 + 1, y1 - y0 + 1), size)
        artwork = artwork.crop(crop)
    return artwork.resize(size, mode)


def build_profile(game, output, profile, cache, weights):
    rows = json.loads(profile.read("manifest.json"))
    if not rows:
        raise ValueError("No special texture recipes")
    sources, layers = defaultdict(set), defaultdict(list)
    seen = set()
    for row in rows:
        target, source = map(parse_key, (row["key"], row["source_key"]))
        name = Path(row["path"])
        if (target in seen or target[0] != PNG or source[0] != PNG or name.is_absolute()
                or ".." in name.parts or name.suffix != ".package"):
            raise ValueError(f"Invalid special texture target: {row['key']}")
        seen.add(target)
        sources[row["archive"]].add(source)
        layers[row["path"], row["priority"]].append((target, source, row))

    with ExitStack() as opened:
        files = {}
        for path, selected in sources.items():
            archive = (game / path).resolve()
            if not archive.is_relative_to(game):
                raise ValueError(f"Stock texture path escapes the game folder: {path}")
            stream = opened.enter_context(archive.open("rb"))
            records = {key: location for key, location in index(stream) if key in selected and location[2] != 0xffffffff}
            if records.keys() != selected:
                raise ValueError(f"An expected stock texture is missing in {path}")
            files[path] = stream, records

        tiles = UpscaledTiles({}, {}, cache / "atlas" / "tiles", weights)
        standalone = cache / "standalone"
        standalone.mkdir(parents=True, exist_ok=True)

        @lru_cache(maxsize=6)
        def base_image(key, archive, stock_hash):
            stream, records = files[archive]
            source = resource(stream, records[key])
            if sha256(source).hexdigest() != stock_hash:
                raise ValueError(f"Original special texture changed: {key}")
            with Image.open(BytesIO(source)) as image:
                return image.convert("RGBA")

        @lru_cache(maxsize=6)
        def model_page(key, archive, stock_hash, rectangles):
            original = base_image(key, archive, stock_hash)
            png = render_atlas_page(original, dict(tiles=rectangles, alpha=[]), tiles, None, None)
            with Image.open(BytesIO(png)) as image:
                return image.convert("RGBA")

        def build_image(key, row):
            size = tuple(row["pixels"])
            args = key, row["archive"], row["stock_sha256"]
            if row["method"] == "model-atlas":
                rectangles = tuple(map(tuple, row["tiles"]))
                artwork = model_page(*args, rectangles)
                artwork = backing_crop(artwork, row["crop"], size) if row.get("backing") else artwork.copy()
            elif row["method"] == "model-standalone":
                output = cached_path(standalone, row["stock_sha256"])
                cached_standalone(base_image(*args), output, tiles.network)
                with Image.open(output) as image:
                    artwork = image.convert("RGBA")
            else:
                artwork = stock_reference(base_image(*args), row)
                if delta := row["delta"]:
                    artwork = ImageChops.add_modulo(artwork, Image.frombytes("RGBA", size, profile.read(delta)))
                if sha256(artwork.tobytes()).hexdigest() != row["sha256"]:
                    raise ValueError(f"Rebuilt special texture differs: {row['key']}")
            if artwork.size != size:
                raise ValueError(f"Wrong special texture size: {row['key']}")
            if edit := row.get("edit"):
                with Image.open(BytesIO(profile.read(edit["image"]))) as pixels:
                    mask = Image.frombytes("1", pixels.size, profile.read(edit["mask"]))
                    artwork.paste(pixels, tuple(edit["origin"]), mask)
            buffer = BytesIO()
            artwork.save(buffer, "PNG", compress_level=3)
            return buffer.getvalue()

        output.mkdir(parents=True)
        packages = []
        for (path, priority), layer in layers.items():
            destination = output / path
            def updates():
                for number, (target, source, row) in enumerate(layer, 1):
                    data = build_image(source, row)
                    if number == 1 or number % 25 == 0 or number == len(layer):
                        print(f"{destination.name}: {number}/{len(layer)} specialized textures", flush=True)
                    yield target, data

            write_overrides(destination, updates())
            packages.append(dict(path=path, priority=priority, source=str(destination), sha256=digest(destination)))
        write_json(output / "manifest.json", dict(packages=packages))
    print(f"Built {len(rows)} verified special PNGs.", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("game", "profile", "cache", "weights", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    args = parser.parse_args()
    game, output, cache = (value.resolve() for value in (args.game, args.output, args.cache))
    if output.is_relative_to(game) or cache.is_relative_to(game):
        parser.error("Write staged packages outside the game")
    with ZipFile(args.profile) as profile:
        build_profile(game, output, profile, cache, args.weights)


if __name__ == "__main__":
    main()
