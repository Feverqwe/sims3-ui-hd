"""Generate the audited standalone texture layers using the original model recipe."""

import argparse
from base64 import b64decode
from collections import defaultdict
from contextlib import ExitStack
from gzip import open as gzip_open
from hashlib import sha256
from io import BytesIO
import json
from pathlib import Path
from tempfile import NamedTemporaryFile
from zlib import decompress as unpack_mask

from PIL import Image

from atlas import PNG
from artwork_model import artwork_support, render_artwork, restore_bottom_edge
from build_context_thumbnail_archives import digest
from dbpf import index, resource, write_overrides
from hit_masks import double_hit_mask, preserve_hit_coverage
from model_thumbnail_inventory import parse_key
from report_json import write_json
from resize import cached_standalone
from upscale import ARCHIVE_SHA256, load_model


def cached_path(cache, stock, recipe="standalone-v1"):
    stamp = recipe.encode("ascii") + b"\0"
    key = sha256(stamp + bytes.fromhex(ARCHIVE_SHA256) + bytes.fromhex(stock)).hexdigest()
    return cache / (key + ".png")


def texture_payload(source, row, cache, network):
    with Image.open(BytesIO(source)) as image:
        original = image.convert("RGBA")
    if mask := row.get("hit_mask"):
        if mask == "nearest":
            bitmap = double_hit_mask(original)
        elif mask in ("coverage", "tab-coverage"):
            output = cached_path(cache, row["stock"])
            cached_standalone(original, output, network)
            with Image.open(output) as generated:
                if mask == "tab-coverage":
                    generated.load()
                    restore_bottom_edge(original, generated)
                bitmap = preserve_hit_coverage(original, generated)
        else:
            raise ValueError(f"Invalid hit-mask recipe: {row['key']}")
        buffer = BytesIO()
        bitmap.save(buffer, "PNG")
        return buffer.getvalue()
    if "alpha" not in row:
        output = cached_path(cache, row["stock"])
        cached_standalone(original, output, network)
        return output.read_bytes()
    alpha = row["alpha"]
    padded = row["edge_padding"]
    if original.size != tuple(row["pixels"]) or alpha not in ("flat", "color") or type(padded) is not bool:
        raise ValueError(f"Invalid whole-image artwork recipe: {row['key']}")
    if padded != ("coverage" in row):
        raise ValueError(f"Missing or unexpected edge coverage: {row['key']}")
    size = tuple(2 * n for n in original.size)
    bits = unpack_mask(b64decode(row["coverage"], validate=True)) if padded else b""
    coverage = Image.frombytes("1", size, bits) if padded else None
    output = cached_path(cache, row["stock"], f"artwork-v2:{alpha}:{sha256(bits).hexdigest()}")
    if output.is_file():
        data = output.read_bytes()
        with Image.open(BytesIO(data)) as cached:
            if cached.format != "PNG" or cached.mode != "RGBA" or cached.size != size:
                raise ValueError(f"Invalid cached artwork: {output}")
            if padded and artwork_support(cached).tobytes() != bits:
                raise ValueError(f"Cached artwork changes the edge coverage: {output}")
            cached.load()
        return data
    data = render_artwork(original, network(), alpha, coverage)
    with NamedTemporaryFile(dir=cache, suffix=".tmp", delete=False) as file:
        temporary = Path(file.name)
        try:
            file.write(data)
            file.close()
            temporary.replace(output)
        finally:
            temporary.unlink(missing_ok=True)
    return data


def build_profile(game, cache, weights, stage, rows):
    layers, keys = defaultdict(list), defaultdict(set)
    for row in rows:
        key = parse_key(row["key"])
        name = Path(row["path"])
        if (key[0] != PNG or name.is_absolute() or ".." in name.parts or name.suffix != ".package"
                or not (game / row["source"]).resolve().is_relative_to(game)):
            raise ValueError(f"Invalid standalone texture input: {row}")
        layers[row["path"], row["priority"]].append((key, row))
        keys[row["source"]].add(key)
    if not layers:
        raise ValueError("Empty standalone texture selection")
    cache.mkdir(parents=True, exist_ok=True)
    stage.mkdir(parents=True)
    model = None

    def network():
        nonlocal model
        if model is None:
            model = load_model(weights, "cuda")
        return model

    with ExitStack() as files:
        stock = {}
        for path, selected in keys.items():
            stream = files.enter_context((game / path).open("rb"))
            stock[path] = stream, {key: record for key, record in index(stream)
                                   if key in selected and record[2] != 0xffffffff}
        packages = []
        for (path, priority), layer in layers.items():
            def updates():
                for number, (key, row) in enumerate(layer, 1):
                    stream, records = stock[row["source"]]
                    source = resource(stream, records[key])
                    if sha256(source).hexdigest() != row["stock"]:
                        raise ValueError(f"Original standalone texture changed: {row['key']}")
                    artwork = texture_payload(source, row, cache, network)
                    if number == 1 or number % 100 == 0 or number == len(layer):
                        print(f"{Path(path).name}: {number}/{len(layer)} standalone textures", flush=True)
                    yield key, artwork

            destination = stage / path
            write_overrides(destination, updates())
            packages.append(dict(path=path, source=str(destination), sha256=digest(destination), priority=priority))
    write_json(stage / "manifest.json", dict(packages=packages))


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
