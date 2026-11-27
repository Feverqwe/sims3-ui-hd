import argparse
from collections import defaultdict
from contextlib import ExitStack
from io import BytesIO
from pathlib import Path
import re
from struct import unpack_from
from tempfile import NamedTemporaryFile
from xml.etree import ElementTree as ET

from PIL import Image

from dbpf import index, resource

PNG = 0x2F7D0004
NAME_MAP = 0x0166038C
LAYOUT = 0x025C95B6
DEFAULT_MATCH = r"^(hud|options|cas|glb|bb|build|buy|loadscreen|int|moodlet|sign|trait|w)_"


def read_names(data):
    version, count = unpack_from("<II", data)
    if version != 1:
        raise ValueError(f"Unsupported name map version {version}")
    pos = 8
    for _ in range(count):
        instance, length = unpack_from("<QI", data, pos)
        pos += 12
        yield instance, data[pos:pos + length].decode("utf-8")
        pos += length
    if pos != len(data):
        raise ValueError("Unexpected name map length")


def collect(streams, include_unnamed=False):
    names, images = {}, {}
    for stream in streams:
        records = list(index(stream))
        for key, record in records:
            if key[0] == NAME_MAP:
                names.update(read_names(resource(stream, record)))
            elif key[0] == PNG:
                if record[2] == 0xffffffff:
                    images.pop(key, None)
                else:
                    images[key] = stream, record
    return [(names.get(key[2], "ui"), key, stream, record)
            for key, (stream, record) in images.items()
            if include_unnamed or key[2] in names]


def select_textures(game, stack, match, extra_names=None, overlays=()):
    directory = game / "GameData/Shared/Packages"
    archives = (directory / "FullBuild0.package", directory / "DeltaBuild0.package", *overlays)
    streams = [stack.enter_context(archive.open("rb")) for archive in archives]
    rows = collect(streams, include_unnamed=match is None)
    dynamic = set()
    if extra_names is not None:
        dynamic = {line.split("\t", 1)[0].strip().casefold()
                   for line in extra_names.read_text(encoding="utf-8-sig").splitlines() if line.strip()}
    if match is not None:
        pattern = re.compile(match, re.IGNORECASE)
        return [row for row in rows if pattern.search(row[0]) or (row[1][1] == 0 and row[0].casefold() in dynamic)]

    referenced = set()
    with (game / "Game/Bin/UI/UI.package").open("rb") as package:
        entries = list(index(package))
        for key, record in entries:
            if key[0] != LAYOUT or record[2] == 0xffffffff:
                continue
            root = ET.fromstring(resource(package, record))
            for element in root.iter():
                key = element.get("key", "")
                if element.get("type") in {"image", "hitmask"} and key.lower().startswith("2f7d0004:"):
                    referenced.add(tuple(int(part, 16) for part in key.split(":")))
    # Keep the original name selection for resources chosen by game code.
    legacy = re.compile(DEFAULT_MATCH, re.IGNORECASE)
    return [row for row in rows if row[1] in referenced or legacy.search(row[0])
            or (row[1][1] == 0 and row[0].casefold() in dynamic)]


def texture_path(directory, name, key):
    filename = re.sub(r"[^A-Za-z0-9_-]", "_", name)[:100]
    group = f"-{key[1]:08x}" if key[1] else ""
    return directory / f"{filename}-{key[2]:016x}{group}.png"


def cache_by_texture_key(directory):
    result = defaultdict(list)
    pattern = re.compile(r"-([0-9a-f]{16})(?:-([0-9a-f]{8}))?\.png$")
    for path in directory.glob("*.png"):
        match = pattern.search(path.name)
        if match:
            result[int(match[2] or "0", 16), int(match[1], 16)].append(path)
    return result


def cached_standalone(source, output, model):
    from upscale import upscale

    size = source.width * 2, source.height * 2
    alpha = source.getchannel("A").resize(size, Image.Resampling.LANCZOS)
    if output.is_file():
        with Image.open(output) as cached:
            if cached.mode != "RGBA" or cached.size != size or cached.getchannel("A").tobytes() != alpha.tobytes():
                raise ValueError(f"Invalid cached result: {output}")
        return
    result = upscale(model(), source, size, alpha)
    with NamedTemporaryFile(dir=output.parent, suffix=".tmp", delete=False) as file:
        temporary = Path(file.name)
        try:
            result.save(file, format="PNG", compress_level=3)
            file.close()
            temporary.replace(output)
        finally:
            temporary.unlink(missing_ok=True)


def main():
    from upscale import load_model

    parser = argparse.ArgumentParser()
    parser.add_argument("--game", type=Path, required=True)
    parser.add_argument("--weights", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--match", help="select named PNGs by regex instead of the default UI selection")
    parser.add_argument("--extra-names", type=Path, help="include group-zero PNGs by name using a text or TSV file")
    parser.add_argument("--overlay", action="append", type=Path, default=[], help="additional source archive in load order")
    parser.add_argument("--limit", type=int)
    args = parser.parse_args()
    if args.limit is not None and args.limit < 1:
        parser.error("--limit must be positive")
    if args.output.resolve().is_relative_to(args.game.resolve()):
        parser.error("--output must be outside the game installation")
    model = None

    def network():
        nonlocal model
        if model is None:
            print("Loading IllustrationJaNai V3detail HAT-L", flush=True)
            model = load_model(args.weights, "cuda")
        return model

    with ExitStack() as stack:
        rows = sorted(select_textures(args.game, stack, args.match, args.extra_names, args.overlay))
        rows = rows[:args.limit]
        if not rows:
            raise ValueError("No matching UI textures")
        args.output.mkdir(parents=True, exist_ok=True)
        print(f"Selected {len(rows)} PNG resources", flush=True)
        for number, (name, key, stream, record) in enumerate(rows, 1):
            raw = resource(stream, record)
            with Image.open(BytesIO(raw)) as image:
                source = image.convert("RGBA")
            size = source.width * 2, source.height * 2
            output = texture_path(args.output, name, key)
            cached_standalone(source, output, network)
            if number == 1 or number % 25 == 0 or number == len(rows):
                print(f"{number}/{len(rows)} {name} {source.width}x{source.height} -> {size[0]}x{size[1]}", flush=True)


if __name__ == "__main__":
    main()
