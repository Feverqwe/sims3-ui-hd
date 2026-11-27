"""Build the verified base thumbnail packages and contextual archives from Steam files."""

import argparse
from gzip import open as gzip_open
import json
from pathlib import Path
from tempfile import TemporaryDirectory

from build_context_thumbnail_archives import build, digest
from build_shipped_thumbnail_art import build_package
from model_thumbnail_inventory import parse_key
from report_json import read_json, write_json
from scan_dlc_art import archive_source
from upscale import load_model


def verify_sources(game, checksums, originals=None):
    sources = {}
    for name, expected in checksums.items():
        path = archive_source(game, game / name, originals).resolve()
        if not path.is_relative_to(game) or digest(path) != expected:
            raise ValueError(f"The stock thumbnail archive differs from the verified Steam file: {name}")
        sources[name] = path
    return sources


def build_profile(game, cache, weights, output, profile, originals=None):
    sources = verify_sources(game, profile["bundled"] | profile["archives"], originals)
    cache.mkdir(parents=True, exist_ok=True)
    output.mkdir(parents=True)
    network = None

    def model():
        nonlocal network
        if network is None:
            network = load_model(weights, "cuda")
        return network

    def package(names, keys, target):
        return build_package([sources[name] for name in names], keys, cache, model, target,
                             alpha_weighted=True, edge_padding=True)

    bundled_name = "Overrides/TS3-UI-Shipped-Thumbnail-Model.package"
    shared_name = "Overrides/TS3-UI-Shared-Archive-Thumbnail-Model.package"
    paths = {name: output / "packages" / name for name in (bundled_name, shared_name)}
    bundled = package(profile["bundled"], set(), paths[bundled_name])
    if len(bundled) != profile["bundled_keys"]:
        raise ValueError("The bundled thumbnail selection changed")
    shared = {name: rows for name, rows in profile["records"].items() if name not in profile["context"]}
    expected = {}
    for rows in shared.values():
        for key, size in rows.items():
            if expected.setdefault(key, size) != size:
                raise ValueError(f"Conflicting stock sizes for base thumbnail {key}")
    if expected.keys() & {row["key"] for row in bundled}:
        raise ValueError("The bundled and shared packages contain overlapping thumbnail keys")
    rows = package(shared, {parse_key(key) for key in expected}, paths[shared_name])
    if {row["key"]: list(row["stock"]) for row in rows} != expected:
        raise ValueError("The shared thumbnails differ from the verified stock selection")
    packages = [dict(path=name, source=str(path), sha256=digest(path), priority=profile["packages"][name])
                for name, path in paths.items()]

    archives = []
    with TemporaryDirectory(dir=output) as work:
        textures = Path(work) / "artwork.package"
        for name in profile["context"]:
            expected = profile["records"][name]
            rows = package([name], {parse_key(key) for key in expected}, textures)
            if {row["key"]: list(row["stock"]) for row in rows} != expected:
                raise ValueError(f"The contextual thumbnail dimensions differ in {name}")
            destination = output / "archives" / name
            count = build(sources[name], textures, destination)
            archives.append(dict(path=name, original_sha256=profile["archives"][name], source=str(destination),
                                 sha256=digest(destination), thumbnails=count))
    write_json(output / "manifest.json", dict(packages=packages, archives=archives))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("game", "cache", "weights", "profile", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    parser.add_argument("--originals", type=Path, help="verified stock archive sources")
    args = parser.parse_args()
    game, cache, output = (path.resolve() for path in (args.game, args.cache, args.output))
    if any(path.is_relative_to(game) for path in (cache, output)):
        parser.error("The cache and staging directory must be outside the game")
    with gzip_open(args.profile, "rt", encoding="utf-8") as stream:
        profile = json.load(stream)
    originals = {name: Path(path) for name, path in read_json(args.originals).items()} if args.originals else {}
    build_profile(game, cache, args.weights, output, profile, originals)


if __name__ == "__main__":
    main()
