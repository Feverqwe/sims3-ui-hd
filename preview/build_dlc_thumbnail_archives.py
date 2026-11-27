"""Stage DLC image archive replacements and reuse their model cache."""

import argparse
from collections import defaultdict
from concurrent.futures import ProcessPoolExecutor, as_completed
from functools import partial
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import re
from tempfile import TemporaryDirectory

from PIL import Image

from build_context_thumbnail_archives import build, digest
from build_shipped_thumbnail_art import GAME, model_png
from dlc_ui_resource_roles import scan as scan_roles
from dbpf import index, resource, write_overrides
from edge_padding import pad_png
from model_thumbnail_inventory import parse_key
from report_json import read_json, write_json
from scan_dlc_art import archive_source, scan as scan_art
from upscale import load_model


LOT_GRID_ARCHIVE = Path("EP10/GameData/Shared/Packages/FullBuild_p19.package")
LOT_GRID_NAMES = {
    (0x2f7d0004, 0x90000000, 0xc36e269b2f240b4a): "lot_diving",
    (0x2f7d0004, 0x90000000, 0x74a05ff36d1b3a25): "lot_houseboat_small",
    (0x2f7d0004, 0x90000000, 0x5c3cef789a0c228d): "lot_houseboat_medium",
    (0x2f7d0004, 0x90000000, 0xe89a5034b7002dad): "lot_houseboat_large",
}


def upscale_lot_grid(payload):
    # Keep each authored cell and its coverage. Model inference curves the
    # thin, precisely repeated strokes and introduces bright intersections.
    with Image.open(BytesIO(payload)) as image:
        extent = image.size
        scaled = image.convert("RGBA").resize(tuple(2 * n for n in extent), Image.Resampling.NEAREST)
    output = BytesIO()
    scaled.save(output, format="PNG")
    return output.getvalue(), extent


def select_archives(inventory, ui_roles):
    if inventory["read_errors"]:
        raise ValueError("Refresh the incomplete DLC inventory before building")
    archives = defaultdict(dict)
    for row in inventory["resources"]:
        # A contextual thumbnail can need its own replacement even when a
        # different stock archive contains the same PNG under the same key.
        if row["kind"] != "thumbnail" and row["state"] == "identical":
            continue
        if row["kind"] != "thumbnail":
            tags = ui_roles.get((row["path"], row["key"], row["sha256"]))
            if tags is None:
                raise ValueError(f"Missing UI role scan for {row['path']}: {row['key']}")
            if tags & {"mask", "atlas_page", "active_override", "density_conflict"}:
                raise ValueError(f"UI PNG requires a separate build rule: {row['key']} {tags}")
        path = Path(row["path"])
        if (path.is_absolute() or ".." in path.parts or len(path.parts) < 3
                or not re.fullmatch(r"(?:EP|SP)\d+", path.parts[0])
                or path.suffix not in {".package", ".world"}):
            raise ValueError(f"Expected a stock DLC archive path: {path}")
        key = parse_key(row["key"])
        previous = archives[path].setdefault(key, row)
        if previous != row:
            raise ValueError(f"Conflicting inventory rows for {path}: {row['key']}")
    return archives


def model_entries(source, rows, cache, preserve_lot_grids=False, network=None):
    with source.open("rb") as stream:
        selected = {}
        for key, record in index(stream):
            if key in rows and record[2] != 0xffffffff:
                if key in selected:
                    raise ValueError(f"Ambiguous stock thumbnail key in {source}: {rows[key]['key']}")
                selected[key] = record
        if selected.keys() != rows.keys():
            raise ValueError(f"Stock thumbnail keys changed in {source}")
        for key, record in sorted(selected.items(), key=lambda entry: entry[1][0]):
            row = rows[key]

            def missing_model():
                raise ValueError(f"Missing weighted model output in {cache} for {source}: {row['key']}")

            payload = resource(stream, record)
            if sha256(payload).hexdigest() != row["sha256"]:
                raise ValueError(f"Stock thumbnail payload changed in {source}: {row['key']}")
            lot_grid = preserve_lot_grids and key in LOT_GRID_NAMES
            if lot_grid:
                artwork, extent = upscale_lot_grid(payload)
            else:
                artwork, extent = model_png(payload, cache, network or missing_model, alpha_weighted=True)
            if extent != tuple(row["pixels"]):
                raise ValueError(f"Stock thumbnail dimensions changed in {source}: {row['key']}")
            yield key, artwork if lot_grid else pad_png(artwork)[0]


def stage_archive(entry, *, game, output, cache, network=None, originals=None):
    relative, rows = entry
    source = archive_source(game, game / relative, originals).resolve()
    destination = (output / relative).resolve()
    if not source.is_relative_to(game) or not destination.is_relative_to(output):
        raise ValueError(f"Archive path escaped its root: {relative}")
    with TemporaryDirectory(dir=output) as scratch:
        artwork = Path(scratch) / "artwork.package"
        write_overrides(artwork, model_entries(source, rows, cache, relative == LOT_GRID_ARCHIVE, network))
        build(source, artwork, destination)
    thumbnails = sum(row["kind"] == "thumbnail" for row in rows.values())
    return dict(path=relative.as_posix(), original_sha256=digest(source), source=str(destination),
                sha256=digest(destination), thumbnails=thumbnails, ui_pngs=len(rows) - thumbnails)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--game", type=Path, default=GAME)
    for name in ("cache", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    inputs = parser.add_mutually_exclusive_group(required=True)
    inputs.add_argument("--base-manifest", type=Path, help="scan local stock DLC against the base build")
    inputs.add_argument("--inventory", type=Path, help="reuse a saved DLC inventory")
    parser.add_argument("--ui-roles", type=Path, help="role scan for the saved inventory")
    parser.add_argument("--stock-exe", type=Path, help="override the stock executable for an offline replay")
    parser.add_argument("--originals", type=Path, help="verified stock archive sources")
    parser.add_argument("--ui", choices=("true", "false"), default="true")
    parser.add_argument("--thumbnails", choices=("true", "false"), default="true")
    parser.add_argument("--weights", type=Path, help="generate cache misses with IllustrationJaNai")
    parser.add_argument("--jobs", type=int, default=1)
    args = parser.parse_args()
    game, output, cache = (path.resolve() for path in (args.game, args.output, args.cache))
    if output.is_relative_to(game) or cache.is_relative_to(game) or cache.is_relative_to(output):
        parser.error("Use separate staging and cache directories outside the game")
    if (args.inventory is None) != (args.ui_roles is None) or (args.stock_exe and args.base_manifest is None):
        parser.error("Use --inventory and --ui-roles together, or scan with --base-manifest")
    if args.weights is not None and args.jobs != 1:
        parser.error("Use one worker when generating with the GPU")
    output.mkdir(parents=True, exist_ok=True)
    manifest = output / "manifest.json"
    manifest.unlink(missing_ok=True)
    originals = {name: Path(path) for name, path in read_json(args.originals).items()} if args.originals else {}
    if args.base_manifest is not None:
        print("Scanning the installed DLC archives", flush=True)
        inventory = scan_art(game, args.stock_exe or game / "Game/Bin/TS3W.exe", originals,
                             ui=args.ui == "true", thumbnails=args.thumbnails == "true")
        roles = scan_roles(game, inventory, read_json(args.base_manifest), originals) if inventory["resources"] else {"rows": []}
        write_json(output / "ui-roles.json", roles)
    else:
        inventory, roles = read_json(args.inventory), read_json(args.ui_roles)
    ui_roles = {(row["path"], row["key"], row["sha256"]): set(row["tags"]) for row in roles["rows"]}
    if args.base_manifest is None:
        allowed = {kind for kind, selected in (("ui_png", args.ui), ("thumbnail", args.thumbnails)) if selected == "true"}
        inventory["resources"] = [row for row in inventory["resources"] if row["kind"] in allowed]
    archives = select_archives(inventory, ui_roles)
    if not archives:
        write_json(manifest, dict(archives=[]))
        return
    if args.weights is None and not cache.is_dir():
        parser.error("Pass --weights to build with an empty cache")
    cache.mkdir(parents=True, exist_ok=True)
    results = []
    stage = partial(stage_archive, game=game, output=output, cache=cache, originals=originals)
    # Start the high-volume thumbnail archives early and keep work independent by source.
    ordered = sorted(archives.items(), key=lambda entry: (-len(entry[1]), entry[0]))

    def record(row):
        results.append(row)
        print(f"{len(results)}/{len(archives)} staged {row['path']} ({row['thumbnails']} thumbnails, "
              f"{row['ui_pngs']} UI PNGs)", flush=True)

    if args.weights is not None:
        model = None

        def network():
            nonlocal model
            if model is None:
                model = load_model(args.weights, "cuda")
            return model

        for entry in ordered:
            record(stage(entry, network=network))
    else:
        with ProcessPoolExecutor(max_workers=args.jobs) as workers:
            pending = [workers.submit(stage, entry) for entry in ordered]
            for future in as_completed(pending):
                record(future.result())
    results.sort(key=lambda row: row["path"])
    write_json(manifest, dict(archives=results))


if __name__ == "__main__":
    main()
