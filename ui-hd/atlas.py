import argparse
from collections import defaultdict
from contextlib import ExitStack
from dataclasses import dataclass
from hashlib import sha256
from io import BytesIO
import json
from pathlib import Path
import re
from struct import Struct, pack_into, unpack_from
from tempfile import NamedTemporaryFile

from PIL import Image

from dbpf import index, resource, write_overrides
from resize import NAME_MAP, PNG, read_names
from upscale import ARCHIVE_SHA256, load_model, upscale_rgb

UITX = 0x2F7D0008
DENSITY_GROUP = 0x41544C32
KEY = Struct("<QII")
RECT = Struct("<4I")
TILE_SIZE = 2 * KEY.size + RECT.size


def key_at(data, offset):
    instance, kind, group = KEY.unpack_from(data, offset)
    return kind, group, instance


def key_text(key):
    return f"{key[0]:08x}:{key[1]:08x}:{key[2]:016x}"


def density_key(key):
    return key[0], DENSITY_GROUP, key[2]


def map_key(text):
    try:
        key = tuple(int(part, 16) for part in text.split(":"))
        if len(key) == 3 and key[0] == UITX and key_text(key) == text.lower():
            return key
    except ValueError:
        pass
    raise argparse.ArgumentTypeError("expected UITX key 2f7d0008:gggggggg:iiiiiiiiiiiiiiii")


@dataclass(frozen=True)
class Tile:
    source: tuple
    page: tuple
    edges: tuple
    offset: int


@dataclass(frozen=True)
class Atlas:
    data: bytes
    pages: tuple
    tiles: tuple


def read_map(data):
    if len(data) < 8:
        raise ValueError("Short UITX header")
    page_count, tile_count = unpack_from("<II", data)
    entries = 8 + KEY.size * page_count
    if len(data) != entries + TILE_SIZE * tile_count:
        raise ValueError("Invalid UITX page or tile count")
    pages = tuple(key_at(data, offset) for offset in range(8, entries, KEY.size))
    tiles = []
    for offset in range(entries, len(data), TILE_SIZE):
        edge_offset = offset + 2 * KEY.size
        tiles.append(Tile(key_at(data, offset), key_at(data, offset + KEY.size),
                          RECT.unpack_from(data, edge_offset), edge_offset))
    if any(page[0] != PNG for page in pages) or any(tile.page not in pages for tile in tiles):
        raise ValueError("UITX uses a page outside its PNG page table")
    return Atlas(data, pages, tuple(tiles))


def stock_packages(game):
    shared = game / "GameData/Shared/Packages"
    return [*sorted(shared.glob("FullBuild*.package")), *sorted(shared.glob("DeltaBuild*.package")),
            game / "Game/Bin/UI/UI.package"]


def effective_resources(stack, packages, kinds=(PNG, UITX)):
    catalog, names = {}, {}
    for path in packages:
        stream = stack.enter_context(path.open("rb"))
        records = list(index(stream))
        for key, record in records:
            if key[0] == NAME_MAP and record[2] != 0xffffffff:
                names.update(read_names(resource(stream, record)))
            if key[0] not in kinds:
                continue
            if record[2] == 0xffffffff:
                catalog.pop(key, None)
            else:
                catalog[key] = stream, record
    return catalog, names


def find_atlases(catalog):
    maps = {}
    for key, location in catalog.items():
        if key[0] == UITX:
            try:
                maps[key] = read_map(resource(*location))
            except ValueError as error:
                raise ValueError(f"Invalid atlas map {key_text(key)}: {error}") from error
    if not maps:
        raise ValueError("No UITX maps in the selected packages")
    return maps


def select_atlases(all_maps, requested):
    if not requested:
        return all_maps
    unknown = set(requested) - all_maps.keys()
    if unknown:
        raise ValueError(f"Unknown map {key_text(min(unknown))}")
    by_page = defaultdict(list)
    for key, atlas in all_maps.items():
        for page in atlas.pages:
            by_page[page].append(key)
    selected = {}
    unvisited = list(requested)
    while unvisited:
        key = unvisited.pop()
        if key not in selected:
            atlas = selected[key] = all_maps[key]
            for page in atlas.pages:
                unvisited.extend(by_page.pop(page, ()))
    return selected


def read_page(catalog, key):
    if key not in catalog:
        raise ValueError(f"Missing atlas page {key_text(key)}")
    data = resource(*catalog[key])
    if data[:16] != b"\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR":
        raise ValueError(f"Invalid PNG page {key_text(key)}")
    return data


def measure_pages(catalog, atlases):
    return {key: unpack_from(">II", read_page(catalog, key), 16)
            for key in sorted({page for atlas in atlases.values() for page in atlas.pages})}


def check_edges(atlas, dimensions):
    for tile in atlas.tiles:
        x0, y0, x1, y1 = tile.edges
        width, height = dimensions[tile.page]
        if not (0 <= x0 < x1 <= width and 0 <= y0 < y1 <= height):
            raise ValueError(f"Tile {key_text(tile.source)} has invalid edges {tile.edges} on {key_text(tile.page)}")


def scale_map(atlas):
    data = bytearray(atlas.data)
    for i, page in enumerate(atlas.pages):
        KEY.pack_into(data, 8 + i * KEY.size, page[2], page[0], DENSITY_GROUP)
    for tile in atlas.tiles:
        KEY.pack_into(data, tile.offset - KEY.size, tile.page[2], tile.page[0], DENSITY_GROUP)
        RECT.pack_into(data, tile.offset, *(edge * 2 for edge in tile.edges))
    return bytes(data)


class UpscaledTiles:
    def __init__(self, catalog, textures, cache, weights):
        self.catalog = catalog
        self.textures = textures
        self.cache = cache
        self.weights = weights
        self.model = None

    def network(self):
        if self.model is None:
            self.model = load_model(self.weights, "cuda")
        return self.model

    def render(self, key, source):
        size = source.width * 2, source.height * 2
        original = source.tobytes()
        if key in self.textures and key in self.catalog:
            with Image.open(BytesIO(read_page(self.catalog, key))) as standalone:
                matches = standalone.size == source.size and standalone.convert("RGBA").tobytes() == original
            if matches:
                with Image.open(BytesIO(resource(*self.textures[key]))) as tile:
                    if tile.mode != "RGBA" or tile.size != size:
                        raise ValueError(f"Invalid HD override for {key_text(key)}")
                    return tile.convert("RGB")

        digest = sha256(bytes.fromhex(ARCHIVE_SHA256) + RECT.pack(*source.size, 0, 0) + original).hexdigest()
        path = self.cache / f"{digest}.png"
        if path.is_file():
            with Image.open(path) as tile:
                if tile.mode != "RGB" or tile.size != size:
                    raise ValueError(f"Invalid atlas tile cache entry: {path}")
                return tile.copy()
        if self.weights is None:
            raise ValueError(f"Missing upscaled tile {key_text(key)} in {self.cache}; build the package first")

        tile = upscale_rgb(self.network(), source, size)
        self.cache.mkdir(parents=True, exist_ok=True)
        with NamedTemporaryFile(dir=self.cache, suffix=".tmp", delete=False) as file:
            temporary = Path(file.name)
            try:
                tile.save(file, format="PNG", compress_level=3)
                file.close()
                temporary.replace(path)
            finally:
                temporary.unlink(missing_ok=True)
        return tile


def tiles_by_page(atlases):
    pages = defaultdict(dict)
    for atlas in atlases.values():
        for tile in atlas.tiles:
            pages[tile.page].setdefault(tile.edges, tile.source)
    return pages


def crop_with_border(page, edges):
    x, y, right, bottom = edges
    if not (0 <= x < right <= page.width and 0 <= y < bottom <= page.height):
        raise ValueError(f"Button tile lies outside its page: {edges}, {page.size}")
    # Clamp the extra samples when the tile already abuts the page boundary.
    region = page.crop((x - 1, y - 1, right + 1, bottom + 1))
    width, height = region.size
    if x == 0:
        region.paste(region.crop((1, 0, 2, height)), (0, 0))
    if right == page.width:
        region.paste(region.crop((width - 2, 0, width - 1, height)), (width - 1, 0))
    if y == 0:
        region.paste(region.crop((0, 1, width, 2)), (0, 0))
    if bottom == page.height:
        region.paste(region.crop((0, height - 2, width, height - 1)), (0, height - 1))
    return region


def scale_page(data, tiles=None, upscaler=None):
    with Image.open(BytesIO(data)) as image:
        stock = image.convert("RGBA")
    size = stock.width * 2, stock.height * 2
    scaled = stock.resize(size, Image.Resampling.LANCZOS)
    if upscaler is not None:
        for bounds, source in tiles.items():
            rgb = upscaler.render(source, stock.crop(bounds))
            scaled.paste(rgb, tuple(edge * 2 for edge in bounds))
    scaled.putalpha(stock.getchannel("A").resize(size, Image.Resampling.LANCZOS))
    encoded = BytesIO()
    scaled.save(encoded, "PNG")
    return encoded.getvalue()


def overrides(catalog, atlases, dimensions, upscaler=None):
    pages = tiles_by_page(atlases)
    for number, key in enumerate(dimensions, 1):
        yield density_key(key), scale_page(read_page(catalog, key), pages[key], upscaler)
        if upscaler is not None and (number == 1 or number % 25 == 0 or number == len(dimensions)):
            print(f"Upscaled atlas pages: {number}/{len(dimensions)}", flush=True)
    for key, atlas in sorted(atlases.items()):
        yield key, scale_map(atlas)


def verify_package(package, catalog, atlases, dimensions, upscaler=None):
    pages = tiles_by_page(atlases)
    with package.open("rb") as stream:
        records = dict(index(stream))
        scaled_dimensions = {density_key(key): (w * 2, h * 2) for key, (w, h) in dimensions.items()}
        if records.keys() != atlases.keys() | scaled_dimensions.keys():
            raise ValueError("Atlas package changed the selected resource keys")
        for key in dimensions:
            target = density_key(key)
            size = scaled_dimensions[target]
            with Image.open(BytesIO(resource(stream, records[target]))) as image:
                if image.format != "PNG" or image.size != size or image.mode != "RGBA":
                    raise ValueError(f"Invalid ×2 atlas page {key_text(key)}")
                with Image.open(BytesIO(read_page(catalog, key))) as stock:
                    rgba = stock.convert("RGBA")
                    alpha = rgba.getchannel("A").resize(size, Image.Resampling.LANCZOS)
                    if alpha.tobytes() != image.getchannel("A").tobytes():
                        raise ValueError(f"Unexpected atlas alpha for {key_text(key)}")
                    if upscaler is not None:
                        for bounds, source in pages[key].items():
                            expected = upscaler.render(source, rgba.crop(bounds))
                            actual = image.crop(tuple(edge * 2 for edge in bounds)).convert("RGB")
                            if actual.tobytes() != expected.tobytes():
                                raise ValueError(f"Unexpected RGB for tile {key_text(source)} on {key_text(key)}")
        for key, original in atlases.items():
            actual = read_map(resource(stream, records[key]))
            check_edges(actual, scaled_dimensions)
            if actual.pages != tuple(map(density_key, original.pages)) or len(actual.tiles) != len(original.tiles):
                raise ValueError(f"Atlas map changed its page table or tile count: {key_text(key)}")
            for before, after in zip(original.tiles, actual.tiles):
                if (after.source != before.source or after.page != density_key(before.page)
                        or after.edges != tuple(edge * 2 for edge in before.edges)):
                    raise ValueError(f"Atlas map changed tile binding or normalized UV: {key_text(before.source)}")


def report(atlases, dimensions, names, include_tiles):
    maps = []
    for key, atlas in sorted(atlases.items()):
        row = dict(key=key_text(key), name=names.get(key[2]), pages=[key_text(page) for page in atlas.pages],
                   tile_count=len(atlas.tiles))
        if include_tiles:
            row["tiles"] = [dict(source=key_text(tile.source), page=key_text(tile.page), edges=tile.edges)
                            for tile in atlas.tiles]
        maps.append(row)
    return dict(maps=maps,
                pages={key_text(key): {"name": names.get(key[2]), "size": size} for key, size in dimensions.items()})


def main():
    parser = argparse.ArgumentParser(description="Inspect and build paired ×2 Sims 3 UI atlas overrides.")
    parser.add_argument("--game", type=Path, required=True)
    parser.add_argument("--overlay", type=Path, action="append", default=[], help="additional DBPF in overlay order")
    selection = parser.add_mutually_exclusive_group()
    selection.add_argument("--map", type=map_key, action="append", help="select UITX maps by key")
    selection.add_argument("--match", help="select maps by case-insensitive map or page name regex")
    actions = parser.add_subparsers(dest="action", required=True)
    inspect = actions.add_parser("inspect", help="write an atlas inventory as JSON")
    inspect.add_argument("--tiles", action="store_true", help="include every source key and pixel rectangle")
    for action in ("build", "verify"):
        command = actions.add_parser(action)
        command.add_argument("package", type=Path)
        command.add_argument("--tile-cache", type=Path, help="directory of model-upscaled atlas tiles")
        command.add_argument("--hd-textures", type=Path, help="reuse matching source sprites from an HD PNG package")
        if action == "build":
            command.add_argument("--weights", type=Path, help="IllustrationJaNai model archive for uncached tiles")
    args = parser.parse_args()
    if args.action == "build" and args.package.resolve().is_relative_to(args.game.resolve()):
        parser.error("choose a package destination outside the game installation")
    with ExitStack() as stack:
        catalog, names = effective_resources(stack, [*stock_packages(args.game), *args.overlay])
        all_maps = find_atlases(catalog)
        requested = args.map
        if args.match is not None:
            try:
                pattern = re.compile(args.match, re.IGNORECASE)
            except re.error as error:
                parser.error(str(error))
            requested = [key for key, atlas in all_maps.items()
                         if any(pattern.search(names[ref[2]]) for ref in (key, *atlas.pages) if ref[2] in names)]
            if not requested:
                parser.error("no atlas map or page name matches")
        atlases = select_atlases(all_maps, requested)
        dimensions = measure_pages(catalog, atlases)
        for atlas in atlases.values():
            check_edges(atlas, dimensions)
        if args.action != "inspect":
            tagged = {density_key(key) for key in dimensions}
            if len(tagged) != len(dimensions) or tagged & catalog.keys():
                parser.error("the atlas source has conflicting keys in the dense page group")
        if args.action == "inspect":
            print(json.dumps(report(atlases, dimensions, names, args.tiles), indent=2))
            return
        upscaler = None
        weights = getattr(args, "weights", None)
        if args.tile_cache is not None:
            if args.action == "build" and args.tile_cache.resolve().is_relative_to(args.game.resolve()):
                parser.error("choose a tile cache outside the game installation")
            textures = {}
            if args.hd_textures is not None:
                if args.action == "build" and args.package.resolve() == args.hd_textures.resolve():
                    parser.error("choose a package destination different from the HD input")
                stream = stack.enter_context(args.hd_textures.open("rb"))
                textures = {key: (stream, record) for key, record in index(stream) if key[0] == PNG}
            upscaler = UpscaledTiles(catalog, textures, args.tile_cache, weights)
        elif weights is not None or args.hd_textures is not None:
            parser.error("--weights and --hd-textures require --tile-cache")
        if args.action == "build":
            write_overrides(args.package, overrides(catalog, atlases, dimensions, upscaler),
                            validate=lambda path: verify_package(path, catalog, atlases, dimensions, upscaler))
        else:
            verify_package(args.package, catalog, atlases, dimensions, upscaler)
        print(f"Verified {len(atlases)} UITX maps, {len(dimensions)} pages, "
              f"{sum(len(atlas.tiles) for atlas in atlases.values())} ×2 rectangles: {args.package}")


if __name__ == "__main__":
    main()
