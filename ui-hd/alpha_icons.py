"""Build model-upscaled alpha overrides for artwork in the base-game HD UI."""

import argparse
from contextlib import ExitStack
from csv import DictReader
from functools import lru_cache
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import re
from xml.etree import ElementTree as ET

from PIL import Image, ImageChops, ImageStat

from atlas import PNG, density_key, effective_resources, find_atlases, key_text, read_page, stock_packages, tiles_by_page
from coverage import package_resources
from dbpf import resource, write_overrides
from resize import LAYOUT
from upscale import load_model, upscale_artwork_alpha, upscale_rgb


# Covers named decorative resources that are also flat-color alpha images.
DECORATION = re.compile(
    r"mask|glow|dropshadow|watermark|divider|gradient|overlay|border|"
    r"(?:^|_)(?:bg|bk|bkg|bkgd|background|backing|shade|frame|fill|meter|clouds?|lines?)(?:_|$)|"
    r"^btn_circle(?:_|$)|^glb_box_|^buy_btn_categories_"
    r"|^photography_.*_alt$|^hud_panel_|^brain_connection|^largeflare|^explode"
    r"|^dt_material_cell_|^designtool_material_cell_|^designmode_colorwheel_ring$",
    re.IGNORECASE,
)


def drawing_masks(layouts):
    keys = set()
    for entry in layouts.values():
        for prop in ET.fromstring(resource(*entry)).iter():
            if "mask" not in prop.get("name", "").lower() and prop.get("type") != "hitmask":
                continue
            for child in prop.iter():
                value = child.get("key", "")
                if value.lower().startswith("2f7d0004:"):
                    keys.add(tuple(int(part, 16) for part in value.split(":")))
    return keys


def artwork_alpha(image, include_color):
    alpha = image.getchannel("A")
    low, high = alpha.getextrema()
    if include_color:
        return alpha if low < high else None
    if low != 0 or high == 0:
        return None
    visible = alpha.point([0] + [255] * 255)
    if any(low != high for low, high in ImageStat.Stat(image.convert("RGB"), visible).extrema):
        return None
    return alpha


def open_png(catalog, key):
    with Image.open(BytesIO(read_page(catalog, key))) as image:
        return image.convert("RGBA")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--game", type=Path, required=True)
    parser.add_argument("--atlas-package", type=Path, required=True)
    parser.add_argument("--ui-package", type=Path, action="append", default=[])
    parser.add_argument("--report", type=Path, required=True)
    parser.add_argument("--weights", type=Path, help="IllustrationJaNai archive, required for a build")
    parser.add_argument("--output", type=Path, help="omit to audit selection without building a package")
    parser.add_argument("--include-color", action="store_true",
                        help="also infer alpha for color artwork, keeping stock padding and flat coverage")
    parser.add_argument("--match", help="select artwork by resource-name regex")
    parser.add_argument("--exclude-report", type=Path,
                        help="skip exact placements already processed in the supplied alpha report")
    args = parser.parse_args()
    match = re.compile(args.match, re.IGNORECASE) if args.match else None
    inputs = {args.atlas_package.resolve(), *(path.resolve() for path in args.ui_package)}
    previous = set()
    if args.exclude_report:
        inputs.add(args.exclude_report.resolve())
        with args.exclude_report.open(encoding="utf-8", newline="") as report:
            previous = {(row["PNG"], row["Source"], row["Rectangle"])
                        for row in DictReader(report, delimiter="\t")}
    for path in filter(None, (args.report, args.output)):
        if path.resolve() in inputs or path.resolve().is_relative_to(args.game.resolve()):
            parser.error("write results outside the input packages and game installation")
    if args.output is not None and (args.weights is None or args.output.resolve() == args.report.resolve()):
        parser.error("building requires --weights and different output and report paths")

    with ExitStack() as stack:
        originals = stock_packages(args.game)
        stock, names = effective_resources(stack, originals)
        hd, _ = effective_resources(stack, [args.atlas_package, *args.ui_package])
        stock_layouts = package_resources(stack, originals, {LAYOUT})
        layouts = package_resources(stack, [*originals, *args.ui_package], {LAYOUT})
        protected = drawing_masks(stock_layouts) | drawing_masks(layouts)
        atlases = find_atlases(stock)
        hd_atlases = find_atlases(hd)
        current_tiles = {(tile.source, tile.page, tile.edges)
                         for atlas in hd_atlases.values() for tile in atlas.tiles}

        def eligible(key):
            name = names.get(key[2])
            return name if (name and key not in protected and not DECORATION.search(name)
                            and (match is None or match.search(name))) else None

        if args.output is not None:
            model = load_model(args.weights, "cuda")

        @lru_cache(maxsize=None)
        def enlarge(size, pixels):
            alpha = Image.frombytes("L", size, pixels)
            target = tuple(n * 2 for n in size)
            if args.include_color:
                return upscale_artwork_alpha(model, alpha, target)
            return upscale_rgb(model, alpha, target).convert("L")

        rows = []
        expected = {}

        def change(page, base, tile_specs):
            alpha = base.getchannel("A")
            for name, source, rectangle, mask in tile_specs:
                placement = key_text(page), key_text(source), ",".join(map(str, rectangle))
                if placement in previous:
                    continue
                rows.append((*placement[:2], name, placement[2]))
                if args.output is not None:
                    alpha.paste(enlarge(mask.size, mask.tobytes()), rectangle)
            if tile_specs and args.output is not None and ImageChops.difference(alpha, base.getchannel("A")).getbbox():
                rgb_hash = sha256(base.convert("RGB").tobytes()).digest()
                expected[page] = (base.size, rgb_hash, sha256(alpha.tobytes()).digest())
                base.putalpha(alpha)
                encoded = BytesIO()
                base.save(encoded, "PNG")
                if len(expected) % 50 == 0:
                    print(f"Prepared {len(expected)} PNG overrides, {len(rows)} icon placements", flush=True)
                return encoded.getvalue()
            return None

        def replacements():
            for original, tiles in sorted(tiles_by_page(atlases).items()):
                page = density_key(original)
                if page not in hd:
                    continue
                stock_page = open_png(stock, original)
                changes = []
                for bounds, source in sorted(tiles.items()):
                    name = eligible(source)
                    rectangle = tuple(edge * 2 for edge in bounds)
                    if name and (source, page, rectangle) in current_tiles:
                        mask = artwork_alpha(stock_page.crop(bounds), args.include_color)
                        if mask is not None:
                            changes.append((name, source, rectangle, mask))
                if not changes:
                    continue
                base = open_png(hd, page)
                if base.size != tuple(n * 2 for n in stock_page.size):
                    raise ValueError(f"Expected a ×2 atlas page: {key_text(page)}")
                encoded = change(page, base, changes)
                if encoded is not None:
                    yield page, encoded
            for key in sorted(stock.keys() & hd.keys()):
                name = eligible(key)
                if key[0] != PNG or not name:
                    continue
                mask = artwork_alpha(open_png(stock, key), args.include_color)
                if mask is None:
                    continue
                base = open_png(hd, key)
                if base.size != tuple(n * 2 for n in mask.size):
                    raise ValueError(f"Expected a ×2 standalone icon: {key_text(key)}")
                encoded = change(key, base, [(name, key, (0, 0, *base.size), mask)])
                if encoded is not None:
                    yield key, encoded

        def verify(path):
            with ExitStack() as output:
                assets, _ = effective_resources(output, [path])
                if not expected or assets.keys() != expected.keys():
                    raise ValueError("The delta does not match the changed PNG resources")
                for key, (size, rgb, alpha) in expected.items():
                    image = open_png(assets, key)
                    if (image.size != size or sha256(image.convert("RGB").tobytes()).digest() != rgb
                            or sha256(image.getchannel("A").tobytes()).digest() != alpha):
                        raise ValueError(f"Atlas or standalone PNG failed verification: {key_text(key)}")

        if args.output is None:
            for _ in replacements():
                pass
        else:
            write_overrides(args.output, replacements(), verify)

    args.report.write_text("PNG\tSource\tName\tRectangle\n" + "".join("\t".join(row) + "\n" for row in rows),
                           encoding="utf-8")
    print(f"{len({row[1] for row in rows})} source icons, {len(rows)} placements, {len(expected)} PNG overrides")


if __name__ == "__main__":
    main()
