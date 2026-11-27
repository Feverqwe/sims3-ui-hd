"""Export stock-relative patches for the verified layouts, styles and atlas maps."""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
from hashlib import sha256
import json
from pathlib import Path
from subprocess import run
from tempfile import TemporaryDirectory
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

from atlas import key_text, stock_packages
from build_context_thumbnail_archives import digest
from dbpf import index, resource
from report_json import read_json


KINDS = {0x025c95b6, 0x025c90a6, 0x00b2d882, 0x2f7d0008}


def winners(receipt, stack):
    mods = Path(receipt["mods"])
    result = {}
    for row in sorted(receipt["packages"], key=lambda row: row["priority"]):
        path = mods / row["path"]
        with path.open("rb") as stream:
            entries = [(key, location) for key, location in index(stream) if key[0] in KINDS]
        if entries:
            result.update({key: (path, location, row) for key, location in entries})
    packages = {}
    for path, _, row in result.values():
        if path not in packages:
            if digest(path) != row["sha256"]:
                raise ValueError(f"The verified candidate changed: {path}")
            packages[path] = stack.enter_context(path.open("rb"))
    return result, packages


def stock_entries(game, keys, stack):
    packages = stock_packages(game)
    extras = sorted((game / "GameData/Shared/DeltaPackages").rglob("*.package"))
    extras += sorted((game / "GameData/Shared/Packages").glob("*.package"))
    rows = {}
    for path in dict.fromkeys(reversed(packages + extras)):
        with path.open("rb") as stream:
            locations = {key: record for key, record in index(stream) if key in keys and record[2] != 0xffffffff}
        if locations:
            stream = stack.enter_context(path.open("rb"))
            rows.update({key: (path, stream, record) for key, record in locations.items()})
    if rows.keys() != keys:
        raise ValueError(f"Missing original layouts for {sorted(keys - rows.keys())[:8]}")
    return rows


def encode(bsdiff, key, row, before, after):
    stock_hash, output_hash = sha256(before).digest(), sha256(after).digest()
    row.update(stock_sha256=stock_hash.hex(), sha256=output_hash.hex())
    if before == after:
        return row, None
    with TemporaryDirectory() as directory:
        files = [Path(directory) / name for name in ("stock", "target", "patch")]
        files[0].write_bytes(before)
        files[1].write_bytes(after)
        run([bsdiff, *files], check=True)
        row["patch"] = "patches/" + key.replace(":", "-") + ".bsdiff"
        return row, b"S3RES\0\0\1" + stock_hash + output_hash + files[2].read_bytes()


def write_profile(game, receipt, destination, bsdiff):
    with ExitStack() as stack, ThreadPoolExecutor(max_workers=3) as pool:
        selected, candidates = winners(receipt, stack)
        stock = stock_entries(game, set(selected), stack)
        archive = stack.enter_context(ZipFile(destination, "x", compression=ZIP_DEFLATED))

        def save(name, data):
            entry = ZipInfo(name)
            entry.compress_type = ZIP_DEFLATED
            archive.writestr(entry, data)

        pending = []
        rows = []
        keys = sorted(selected)
        for key in keys:
            path, location, candidate = selected[key]
            if location[2] == 0xffffffff:
                raise ValueError(f"The verified profile deletes {key_text(key)}")
            source, stream, original = stock[key]
            row = dict(key=key_text(key), source=source.relative_to(game).as_posix(), priority=candidate["priority"])
            pending.append(pool.submit(encode, bsdiff, row["key"], row, resource(stream, original),
                                       resource(candidates[path], location)))
            if len(pending) >= 12 or key == keys[-1]:
                for task in pending:
                    row, data = task.result()
                    rows.append(row)
                    if data is not None:
                        save(row["patch"], data)
                pending.clear()
        save("manifest.json", json.dumps(rows, separators=(",", ":"), sort_keys=True).encode())
    return Counter(row["key"].split(":", 1)[0] for row in rows)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("game", "receipt", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    parser.add_argument("--bsdiff", default="bsdiff")
    args = parser.parse_args()
    if args.output.resolve().is_relative_to(args.game.resolve()):
        parser.error("Write the release profile outside the game")
    print(dict(write_profile(args.game.resolve(), read_json(args.receipt), args.output, args.bsdiff)), flush=True)


if __name__ == "__main__":
    main()
