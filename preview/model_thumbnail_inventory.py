"""Match native thumbnail requests to the exact keys in existing DBPF archives."""

import argparse
import json
from pathlib import Path
from struct import unpack_from
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "ui-hd"))
from dbpf import index, resource_prefix


def parse_key(text):
    kind, group, instance = (int(part, 16) for part in text.split(":"))
    return kind, group, instance


def full_frame_model_requests(sources, resolved):
    definitions = [line.split("\t") for line in sources.read_text(encoding="utf-8-sig").splitlines()]
    keys = [line.split("\t") for line in resolved.read_text(encoding="utf-8-sig").splitlines()]
    for (name, key, geometry, material), (label, medium, large, low, high) in zip(definitions, keys, strict=True):
        if name != label or not key.startswith("01661233:") or (low, high) != ("64x64", "128x128"):
            raise ValueError(f"The recorded full-frame model thumbnail changed: {name}")
        yield dict(name=name, key=key, geometry=geometry, material=material, tier="Medium",
                   route="Thumb", native_keys=dict(Medium=medium, Large=large))


def thumbnail_archives(game, known):
    known = set(known)
    available = set(game.rglob("*.package")) | known
    profiles = {path.parent.parent if path.parent.name == "Thumbnails" else path.parent
                for path in known if not path.is_relative_to(game)}
    for root in profiles:
        for pattern in ("Thumbnails/*.package", "WorldCaches/*.package", "Saves/*/*.package", "Saves/*/*.nhd", "*Cache.package"):
            available.update(root.glob(pattern))
    return sorted(available)


def find_cached_models(archives, keys):
    found = {key: [] for key in keys}
    for archive in archives:
        with archive.open("rb") as stream:
            records = [(key, record) for key, record in index(stream)
                       if key in keys and record[2] != 0xffffffff]
            for key, record in records:
                header = resource_prefix(stream, record, 24)
                if header[:16] != b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR" or len(header) < 24:
                    raise ValueError(f"Expected a PNG at {key} in {archive.name}")
                found[key].append(dict(archive=archive.name, pixels=unpack_from(">II", header, 16)))
    return found


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("requests", type=Path, help="JSON from collect-picker-pngs.ps1")
    parser.add_argument("resolved", type=Path, help="TSV from the original native thumbnail key resolver")
    parser.add_argument("archives", nargs="+", type=Path)
    args = parser.parse_args()

    requests = json.loads(args.requests.read_text(encoding="utf-8-sig"))["ingredient_thumbnail_requests"]
    resolved = [line.split("\t") for line in args.resolved.read_text(encoding="utf-8-sig").splitlines()]
    if not requests or [row["ingredient"] for row in requests] != [name for name, *_ in resolved]:
        raise ValueError("The resolver output does not match the managed request list")

    found = find_cached_models(args.archives, {parse_key(key) for _, medium, large, _, _ in resolved for key in (medium, large)})
    items = []
    for request, (_, medium, large, medium_pixels, large_pixels) in zip(requests, resolved, strict=True):
        items.append(dict(request,
                          medium=dict(key=medium, default_pixels=medium_pixels, matches=found[parse_key(medium)]),
                          large=dict(key=large, default_pixels=large_pixels, matches=found[parse_key(large)])))
    print(json.dumps(dict(archives=[archive.name for archive in args.archives], ingredients=items), indent=2))


if __name__ == "__main__":
    main()
