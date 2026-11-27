"""Record active standalone model textures that match the verified RGB cache."""

import argparse
from contextlib import ExitStack
from gzip import compress
from hashlib import sha256
import json
from pathlib import Path

from atlas import PNG, effective_resources, key_text, stock_packages
from build_context_thumbnail_archives import digest
from dbpf import index, resource
from report_json import read_json
from resize import cache_by_texture_key


LAYERS = {"TS3-UI-HD-2x-expanded.package", "TS3-UI-Tutorials-2x.package"}


def export_profile(game, receipt, cache):
    cached = cache_by_texture_key(cache)
    mods = Path(receipt["mods"])
    selected = {}
    for row in sorted(receipt["packages"], key=lambda row: row["priority"]):
        path = mods / row["path"]
        with path.open("rb") as stream:
            for key, record in index(stream):
                if key[0] == PNG:
                    selected[key] = path, record, row
    with ExitStack() as stack:
        original = effective_resources(stack, stock_packages(game), (PNG,))[0]
        targets = {}
        result = []
        for key, (path, record, row) in sorted(selected.items()):
            if path.name not in LAYERS:
                continue
            if path not in targets:
                if digest(path) != row["sha256"]:
                    raise ValueError(f"The verified candidate changed: {path}")
                targets[path] = stack.enter_context(path.open("rb"))
            expected = resource(targets[path], record)
            if not any(expected == png.read_bytes() for png in cached[key[1:]]):
                raise ValueError(f"The verified standalone texture differs from the model cache: {key_text(key)}")
            stream, location = original[key]
            source = Path(stream.name).relative_to(game).as_posix()
            result.append(dict(key=key_text(key), source=source, stock=sha256(resource(stream, location)).hexdigest(),
                               expected=sha256(expected).hexdigest(), path=row["path"], priority=row["priority"]))
    if {Path(row["path"]).name for row in result} != LAYERS:
        raise ValueError("Missing verified standalone texture layers")
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("game", "receipt", "cache", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    args = parser.parse_args()
    rows = export_profile(args.game.resolve(), read_json(args.receipt), args.cache)
    args.output.write_bytes(compress(json.dumps(rows, separators=(",", ":"), sort_keys=True).encode(), mtime=0))
    print(f"Recorded {len(rows)} verified standalone model inputs.")


if __name__ == "__main__":
    main()
