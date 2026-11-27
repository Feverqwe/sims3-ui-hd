"""Build source-preserving world and library archives from their model thumbnail deltas."""

import argparse
from hashlib import file_digest
from io import BytesIO
from pathlib import Path
from struct import pack_into, unpack_from
from tempfile import NamedTemporaryFile

from PIL import Image

from atlas import key_text
from build_shipped_thumbnail_art import GAME
from dbpf import index, resource
from report_json import read_json, write_json


HEADER_SIZE = 96
INDEX_OFFSET_FIELD = 64


def digest(path):
    with path.open("rb") as stream:
        return file_digest(stream, "sha256").hexdigest()


def copy_prefix(source, output, end):
    remaining = end - HEADER_SIZE
    while remaining:
        chunk = source.read(min(remaining, 1024 * 1024))
        if not chunk:
            raise ValueError("Truncated source archive before its index")
        output.write(chunk)
        remaining -= len(chunk)


def check_art(key, before, after, scale=2):
    with Image.open(BytesIO(before)) as stock, Image.open(BytesIO(after)) as model:
        if (stock.format != "PNG" or model.format != "PNG" or model.mode != "RGBA"
                or model.size != tuple(edge * scale for edge in stock.size)):
            raise ValueError(f"Expected RGBA artwork at exactly ×{scale} for {key_text(key)}")


def build(source, artwork, destination, *, art_scale=2):
    if destination.resolve() in {source.resolve(), artwork.resolve()}:
        raise ValueError("The output must be separate from both inputs")
    destination.parent.mkdir(parents=True, exist_ok=True)
    with source.open("rb") as stock, artwork.open("rb") as hd:
        stock_records = list(index(stock))
        models = dict(index(hd))
        original = dict(stock_records)
        if len(original) != len(stock_records) or not models or not models.keys() <= original.keys():
            raise ValueError("The model archive must select exact, unambiguous stock keys")
        stock.seek(0)
        header = bytearray(stock.read(HEADER_SIZE))
        index_at, = unpack_from("<I", header, INDEX_OFFSET_FIELD)
        index_size, = unpack_from("<I", header, 44)
        if index_at + index_size != source.stat().st_size or index_at < HEADER_SIZE:
            raise ValueError(f"Expected the stock index at the end of {source}")
        stock.seek(index_at)
        records = bytearray(stock.read(index_size))
        flags, = unpack_from("<I", records)
        shared_fields = flags.bit_count()
        first_record = 4 + shared_fields * 4
        record_size = 32 - shared_fields * 4
        if index_size != first_record + len(stock_records) * record_size:
            raise ValueError(f"Unexpected DBPF index size in {source}")

        with NamedTemporaryFile(dir=destination.parent, suffix=".tmp", delete=False) as pending:
            temporary = Path(pending.name)
            try:
                pending.write(header)
                stock.seek(HEADER_SIZE)
                copy_prefix(stock, pending, index_at)
                for number, (key, old_record) in enumerate(stock_records):
                    if key not in models:
                        continue
                    payload = resource(hd, models[key])
                    check_art(key, resource(stock, old_record), payload, scale=art_scale)
                    offset = pending.tell()
                    if len(payload) > 0x7fffffff or offset + len(payload) + index_size > 0xffffffff:
                        raise ValueError(f"DBPF offset or resource size limit exceeded in {source}")
                    data_fields = first_record + (number + 1) * record_size - 16
                    pack_into("<IIIH", records, data_fields, offset, len(payload) | 0x80000000, len(payload), 0)
                    pending.write(payload)
                pack_into("<I", header, INDEX_OFFSET_FIELD, pending.tell())
                pending.write(records)
                pending.seek(0)
                pending.write(header)
                pending.close()
                with temporary.open("rb") as staged:
                    result = dict(index(staged))
                    if original.keys() != result.keys():
                        raise ValueError("The rebuilt archive changed the stock resource keys")
                    for key, old_record in stock_records:
                        if key in models:
                            if resource(staged, result[key]) != resource(hd, models[key]):
                                raise ValueError(f"Model payload differs after rebuilding {key_text(key)}")
                        elif result[key] != old_record:
                            raise ValueError(f"Stock resource index changed for {key_text(key)}")
                temporary.replace(destination)
            finally:
                temporary.unlink(missing_ok=True)
    return len(models)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--game", type=Path, default=GAME)
    parser.add_argument("--models", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    game = args.game.resolve()
    contextual = game / "GameData/Shared/NonPackaged"
    output = args.output.resolve()
    if output.is_relative_to(game):
        parser.error("Build the contextual archive files outside the installed game")
    results = []
    for entry in read_json(args.models)["entries"]:
        if len(entry["sources"]) != 1:
            continue
        source = (game / entry["sources"][0]).resolve()
        if not source.is_relative_to(contextual):
            continue
        relative = source.relative_to(game)
        destination = output / relative
        artwork = Path(entry["package"])
        count = build(source, artwork, destination)
        results.append(dict(path=relative.as_posix(), original_sha256=digest(source),
                            source=str(destination), sha256=digest(destination), thumbnails=count))
    if not results:
        raise ValueError("The model inventory contains no contextual world or library artwork")
    write_json(output / "manifest.json", dict(archives=results))
    print(f"Built {len(results)} contextual archives with {sum(row['thumbnails'] for row in results)} model thumbnails")


if __name__ == "__main__":
    main()
