"""Build model-upscaled artwork from the stock thumbnail archives at their original keys."""

import argparse
from contextlib import ExitStack
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import sys
from tempfile import NamedTemporaryFile

from PIL import Image

from alpha_weighted_resize import weighted_rgb
from atlas import key_text
from dbpf import index, resource, write_overrides
from edge_padding import pad_png
from model_thumbnail_inventory import parse_key
from report_json import write_json
from upscale import ARCHIVE_SHA256, load_model, upscale, upscale_artwork_alpha


GAME = Path("D:/SteamLibrary/steamapps/common/The Sims 3" if sys.platform == "win32" else
            "/mnt/d/SteamLibrary/steamapps/common/The Sims 3")


def stock_entries(archives, streams, selected):
    entries = {}
    for path in archives:
        stream = streams.enter_context(path.open("rb"))
        for key, location in index(stream):
            if location[2] == 0xffffffff or selected and key not in selected:
                continue
            previous = entries.get(key)
            if previous and resource(*previous) != resource(stream, location):
                raise ValueError(f"Distinct stock artwork shares {key_text(key)} in {previous[0].name} and {path}")
            entries[key] = stream, location
    if not entries or selected - entries.keys():
        raise ValueError(f"Missing stock thumbnail keys: {sorted(selected - entries.keys())}")
    return entries


def model_png(payload, cache, model, *, alpha_weighted=False):
    recipe = b"thumbnail-alpha-weighted-v1\0" if alpha_weighted else b"thumbnail-rgb-and-alpha-v1\0"
    stamp = recipe + bytes.fromhex(ARCHIVE_SHA256)
    cached = cache / (sha256(stamp + payload).hexdigest() + ".png")
    with Image.open(BytesIO(payload)) as png:
        source = png.convert("RGBA")
    size = tuple(edge * 2 for edge in source.size)
    if cached.is_file():
        data = cached.read_bytes()
        with Image.open(BytesIO(data)) as image:
            if image.format == "PNG" and image.mode == "RGBA" and image.size == size:
                image.load()
                return data, source.size
        raise ValueError(f"Invalid thumbnail build cache: {cached}")
    if alpha_weighted:
        baseline, _ = model_png(payload, cache, model)
        with Image.open(BytesIO(baseline)) as original:
            alpha = original.getchannel("A")
        low, high = source.getchannel("A").getextrema()
        if low == high:
            return baseline, source.size
        image, _ = weighted_rgb(model(), source, size)
        image.putalpha(alpha)
    else:
        alpha = upscale_artwork_alpha(model(), source.getchannel("A"), size)
        image = upscale(model(), source, size, alpha)
    output = BytesIO()
    image.save(output, "PNG", compress_level=3)
    data = output.getvalue()
    with NamedTemporaryFile(dir=cache, suffix=".tmp", delete=False) as pending:
        temporary = Path(pending.name)
        try:
            pending.write(data)
            pending.close()
            temporary.replace(cached)
        finally:
            temporary.unlink(missing_ok=True)
    return data, source.size


def build_package(archives, keys, cache, model, output, *, alpha_weighted=False, edge_padding=False):
    with ExitStack() as streams:
        entries = stock_entries(archives, streams, keys)
        rows = []

        def output_images():
            for number, (key, location) in enumerate(sorted(entries.items()), 1):
                payload = resource(*location)
                data, size = model_png(payload, cache, model, alpha_weighted=alpha_weighted)
                padded = 0
                if edge_padding:
                    data, padded = pad_png(data)
                rows.append(dict(key=key_text(key), source=location[0].name, stock=size,
                                 pixels=[edge * 2 for edge in size], sha256=sha256(data).hexdigest(),
                                 padded_transparent_pixels=padded))
                if number == 1 or number % 250 == 0 or number == len(entries):
                    print(f"{number}/{len(entries)} stock thumbnails", flush=True)
                yield key, data

        write_overrides(output, output_images())
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--game", type=Path, default=GAME)
    parser.add_argument("--archive", type=Path, action="append",
                        help="stock thumbnail archive, defaults to both archives under Thumbnails")
    parser.add_argument("--key", type=parse_key, action="append", default=[],
                        help="build only an exact type:group:instance from the stock archives")
    parser.add_argument("--edge-padding", action="store_true",
                        help="pad fully transparent RGB after inference, keeping the model cache unchanged")
    parser.add_argument("--alpha-weighted", action="store_true",
                        help="use model alpha as weights for the linear RGB downsample")
    for option in ("weights", "cache", "output", "report"):
        parser.add_argument(f"--{option}", type=Path, required=True)
    args = parser.parse_args()
    root = args.game.resolve()
    archives = args.archive or [root / "Thumbnails" / f"{name}.package" for name in ("AllThumbnails", "CasThumbnails")]
    if (any(not path.resolve().is_relative_to(root) for path in archives)
            or len({args.output.resolve(), args.report.resolve(), args.cache.resolve(), args.weights.resolve()}) != 4
            or any(path.resolve().is_relative_to(root) for path in (args.cache, args.output, args.report))):
        parser.error("Read stock archives from the game and write the build outputs elsewhere")
    args.cache.mkdir(parents=True, exist_ok=True)

    network = None

    def model():
        nonlocal network
        if network is None:
            network = load_model(args.weights, "cuda")
        return network

    rows = build_package(archives, set(args.key), args.cache, model, args.output,
                         alpha_weighted=args.alpha_weighted, edge_padding=args.edge_padding)
    write_json(args.report, dict(package=str(args.output), model=ARCHIVE_SHA256,
                                 edge_padding=args.edge_padding, alpha_weighted=args.alpha_weighted, resources=rows))


if __name__ == "__main__":
    main()
