"""Build dedicated interaction masks from stock artwork."""

import argparse
from collections import defaultdict
from contextlib import ExitStack
from hashlib import blake2b
from io import BytesIO
import json
from math import isclose
from pathlib import Path
from xml.etree import ElementTree as ET

from PIL import Image

from atlas import PNG, effective_resources, key_text, stock_packages
from dbpf import index, resource, write_overrides
from resize import LAYOUT


COMBO_HIT_MASK = (PNG, 0, 0x6711AB92F32EDC98)
LOGICAL_MASK_MODE = 0x102
SCROLLBAR_MASKS = {key_text((PNG, 0, instance)): (PNG, 0, instance) for instance in (
    0x0644E7E1129A1C80, 0x07670B7C0C62A8F7, 0x09C114FFEFDED340, 0x27873013B2788C9D,
    0x34B8B5085EE42DD2, 0x4BEDF512D97B11BA, 0x549B9A5E15EB089B, 0x5D34B6F318FFD075,
    0x612D298F8A6FCAE3, 0x612FFDD8CECA6E68, 0x6140F8D8CED8D8DC, 0x8AF6409D7469288C,
    0x95D048439918F0E5, 0x99CAD187F7D88729, 0xB5C1492F8A567210, 0xD30C23A45C2C4EEE,
)}


def double_hit_mask(mask):
    # The native encoder treats alpha values of at least 128 as solid.
    return mask.convert("RGBA").resize((mask.width * 2, mask.height * 2), Image.Resampling.NEAREST)


def preserve_hit_coverage(stock, artwork):
    """Keep HD artwork's alpha on the stock side of the native hit threshold."""
    reference = double_hit_mask(stock).getchannel("A")
    alpha = artwork.getchannel("A")
    if artwork.mode != "RGBA" or alpha.size != reference.size:
        raise ValueError("Expected doubled RGBA artwork for the stock mask")
    adjusted = bytes(
        current if (current >= 128) == (old >= 128) else 128 if old >= 128 else 127
        for current, old in zip(alpha.tobytes(), reference.tobytes(), strict=True)
    )
    result = artwork.copy()
    result.putalpha(Image.frombytes("L", alpha.size, adjusted))
    return result


def doubled_png(location):
    with Image.open(BytesIO(resource(*location))) as mask:
        doubled = double_hit_mask(mask)
    encoded = BytesIO()
    doubled.save(encoded, "PNG")
    return encoded.getvalue()


def standard_targets(report):
    grouped = defaultdict(list)
    for row in report["cases"]:
        layout, ordinal = row["control"]
        grouped[layout, ordinal].append(row)
    for (layout, ordinal), rows in grouped.items():
        if not any(any(row["staged"].values()) or any(row.get("staged_hd", {}).values()) for row in rows):
            continue
        stock_geometry = all(all(row["stock"][field] == row["staged_profile"][field]
                                 for field in ("size", "mode", "borders")) for row in rows)
        doubled_geometry = all(
            not any(row["nearest"].values())
            and all(isclose(2 * a, b, abs_tol=0.001)
                    for a, b in zip(row["stock"]["size"], row["staged_profile"]["size"], strict=True))
            and tuple(2 * edge for edge in row["masks"][0]) == tuple(row["masks"][1])
            for row in rows)
        if not (stock_geometry or doubled_geometry):
            continue
        sources = {(row["stock"]["mask"], row["staged_profile"]["mask"]) for row in rows}
        if len(sources) != 1:
            raise ValueError(f"Conflicting mask sources for {layout} ordinal {ordinal}")
        source, previous = sources.pop()
        yield tuple(int(word, 16) for word in layout.split(":")), ordinal, source, previous, doubled_geometry


def standard_overrides(stack, stock, packages, resources, report):
    targets = defaultdict(dict)
    for key, ordinal, source, previous, doubled in standard_targets(report):
        targets[key][ordinal] = source, previous, doubled
    layouts = {}
    for package in packages:
        stream = stack.enter_context(package.open("rb"))
        for key, entry in index(stream):
            if key not in targets:
                continue
            if entry[2] == 0xffffffff:
                layouts.pop(key, None)
            else:
                layouts[key] = stream, entry
    if not targets or layouts.keys() != targets.keys():
        raise ValueError("No complete set of verified standard hit-mask targets")
    added = {}
    for key, ordinals in sorted(targets.items()):
        parser = ET.XMLParser(target=ET.TreeBuilder(insert_comments=True, insert_pis=True))
        root = ET.fromstring(resource(*layouts[key]), parser=parser)
        drawables = root.findall(".//object[@cls='StdDrawable']")
        for ordinal, (source, previous, doubled) in sorted(ordinals.items()):
            mask = drawables[ordinal].find("prop[@name='HitMask']")
            if mask is None or mask.get("key") != previous:
                raise ValueError(f"Effective mask changed for {key_text(key)} ordinal {ordinal}")
            identity = source, doubled
            if identity not in added:
                mode = "standard-hit-mask" if doubled else "stock-size-hit-mask"
                tag = blake2b(f"sims3-ui-hd/{mode}/{source}".encode(), digest_size=8).digest()
                separate = PNG, 0, int.from_bytes(tag, "big")
                if separate in added.values():
                    raise ValueError(f"Standard mask key already in use: {key_text(separate)}")
                added[identity] = separate
                original = stock[tuple(int(word, 16) for word in source.split(":"))]
                payload = doubled_png(original) if doubled else resource(*original)
                if separate not in resources:
                    yield separate, payload
                else:
                    installed = resource(*resources[separate])
                    if installed != payload:
                        with (Image.open(BytesIO(payload)) as expected, Image.open(BytesIO(installed)) as current):
                            if (expected.size != current.size or expected.convert("RGBA").getchannel("A").tobytes()
                                    != current.convert("RGBA").getchannel("A").tobytes()):
                                raise ValueError(f"Standard mask key already in use: {key_text(separate)}")
            mask.set("key", key_text(added[identity]))
        yield key, ET.tostring(root, encoding="utf-8")


def scrollbar_overrides(stack, stock, packages, resources, *, sources=SCROLLBAR_MASKS):
    layouts = {}
    for package in packages:
        stream = stack.enter_context(package.open("rb"))
        for key, entry in index(stream):
            if key[0] != LAYOUT:
                continue
            if entry[2] == 0xffffffff:
                layouts.pop(key, None)
            else:
                layouts[key] = stream, entry

    added = {}
    for key, location in sorted(layouts.items()):
        parser = ET.XMLParser(target=ET.TreeBuilder(insert_comments=True, insert_pis=True))
        root = ET.fromstring(resource(*location), parser=parser)
        changed = False
        for child in root.findall(".//object[@cls='ScrollbarMultiDrawable']"
                                  "/prop[@name='Drawables']/object[@cls='StdDrawable']"):
            mask = child.find("prop[@name='HitMask']")
            factor = child.find("prop[@name='ScaleFactor']")
            if mask is None or factor is None:
                continue
            source = mask.get("key", "").lower()
            if source not in sources:
                continue
            values = (factor.get("value").split(",") if factor.get("value") else
                      [prop.get("value") for prop in factor.findall("struct/prop")])
            if tuple(map(float, values)) != (2.0, 2.0):
                continue
            if source not in added:
                tag = blake2b(f"sims3-ui-hd/scrollbar-hit-mask/{source}".encode(), digest_size=8).digest()
                separate_key = PNG, 0, int.from_bytes(tag, "big")
                if separate_key in added.values():
                    raise ValueError(f"Scrollbar mask key already in use: {key_text(separate_key)}")
                added[source] = separate_key
                payload = doubled_png(stock[sources[source]])
                if separate_key not in resources:
                    yield separate_key, payload
                elif resource(*resources[separate_key]) != payload:
                    with (Image.open(BytesIO(payload)) as expected,
                          Image.open(BytesIO(resource(*resources[separate_key]))) as existing):
                        if (expected.size != existing.size or expected.getchannel("A").tobytes()
                                != existing.convert("RGBA").getchannel("A").tobytes()):
                            raise ValueError(f"Scrollbar mask key already in use: {key_text(separate_key)}")
            mask.set("key", key_text(added[source]))
            changed = True
        if changed:
            yield key, ET.tostring(root, encoding="utf-8")
    if not added:
        raise ValueError("No supported ×2 scrollbar hit masks found in the effective layouts")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--game", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--scrollbars", action="store_true", help="build masks for ×2 scrollbars")
    mode.add_argument("--standard-report", type=Path, help="build dedicated masks from a native authored-hit report")
    parser.add_argument("--override", action="append", type=Path, default=[], help="effective packages in load order")
    args = parser.parse_args()
    if args.output.resolve().is_relative_to(args.game.resolve()):
        parser.error("--output must be outside the game installation")
    if bool(args.scrollbars or args.standard_report) != bool(args.override):
        parser.error("Effective ×2 --override packages are required for scrollbar or standard masks")
    if any(args.output.resolve() == package.resolve() for package in args.override):
        parser.error("--output must be separate from the input packages")
    with ExitStack() as stack:
        packages = stock_packages(args.game)
        stock, _ = effective_resources(stack, packages)
        if args.scrollbars or args.standard_report:
            packages += args.override
            resources, _ = effective_resources(stack, packages)
            if args.scrollbars:
                entries = scrollbar_overrides(stack, stock, packages, resources)
            else:
                report = json.loads(args.standard_report.read_text())
                entries = standard_overrides(stack, stock, packages, resources, report)
        else:
            entries = [(COMBO_HIT_MASK, doubled_png(stock[COMBO_HIT_MASK]))]
        write_overrides(args.output, entries)
    print(f"Built and verified the ×2 interaction mask package: {args.output}")


if __name__ == "__main__":
    main()
