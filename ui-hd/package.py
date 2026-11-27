import argparse
from contextlib import ExitStack
from io import BytesIO
from pathlib import Path

from PIL import Image

from atlas import density_key
from dbpf import index, resource, write_overrides
from resize import select_textures, texture_path


def validated_textures(rows, textures):
    for name, key, source, record in rows:
        path = texture_path(textures, name, key)
        data = path.read_bytes()
        with Image.open(BytesIO(resource(source, record))) as original, Image.open(BytesIO(data)) as image:
            size = original.width * 2, original.height * 2
            alpha = original.convert("RGBA").getchannel("A").resize(size, Image.Resampling.LANCZOS)
            if image.format != "PNG" or image.mode != "RGBA" or image.size != size or image.getchannel("A").tobytes() != alpha.tobytes():
                raise ValueError(f"Unexpected dimensions, format or alpha: {path}")
        yield key, data


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--game", type=Path, required=True)
    parser.add_argument("--textures", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--match", help="select named PNGs by regex instead of the default UI selection")
    parser.add_argument("--extra-names", type=Path, help="include group-zero PNGs by name using a text or TSV file")
    parser.add_argument("--overlay", action="append", type=Path, default=[], help="additional source archive in load order")
    parser.add_argument("--exclude-package", type=Path, help="omit resource keys already in this package")
    parser.add_argument("--density-tag", action="store_true", help="emit tagged PNGs for the standalone density EXE patch")
    args = parser.parse_args()
    if args.output.resolve().is_relative_to(args.game.resolve()):
        parser.error("--output must be outside the game installation")
    with ExitStack() as stack:
        rows = sorted(select_textures(args.game, stack, args.match, args.extra_names, args.overlay), key=lambda row: row[1])
        if args.exclude_package is not None:
            if args.exclude_package.resolve() == args.output.resolve():
                parser.error("choose an output different from --exclude-package")
            with args.exclude_package.open("rb") as stream:
                excluded = {key for key, _ in index(stream)}
            rows = [row for row in rows if row[1] not in excluded]
        if not rows:
            parser.error("No matching textures")
        entries = validated_textures(rows, args.textures)
        if args.density_tag:
            if any(key[1] for _, key, _, _ in rows):
                parser.error("tagged standalone textures require stock group-zero keys")
            entries = ((density_key(key), data) for key, data in entries)
        write_overrides(args.output, entries)
    print(f"Built and verified {len(rows)} PNG overrides: {args.output}")


if __name__ == "__main__":
    main()
