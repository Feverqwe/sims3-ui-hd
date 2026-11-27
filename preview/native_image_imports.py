"""Join selected managed image imports to Steam x86 bridge registration entries."""

import argparse
from collections import defaultdict
import csv
import json
from pathlib import Path
import re
from struct import iter_unpack, unpack_from


IMAGE_BOUNDARIES = {
    "ScriptCore.UIManager": r"Image|Drawable|Browser|MoveDrawOrder",
    "ScriptCore.SocialFeatures": r"Image",
    "ScriptCore.CASUtils": r"Texture|Atlas|Pattern",
    "ScriptCore.World": r"Video|Texture|Image|Pattern|CapturePhoto|CaptureScene|DoNotDrawModel",
    "ScriptCore.UserToolUtils": r"Texture|Image|Pattern|MoodletIcon",
    "ScriptCore.VisualEffect": r"Texture",
    "ScriptCore.GameUtils": r"SceneDraw|TextureCompositor",
    "ScriptCore.OnlineFeatures": r"InGameBrowser",
}


def image_boundaries(bridges):
    result = []
    for name in sorted(bridges):
        owner, method = name.split("::", 1)
        pattern = IMAGE_BOUNDARIES.get(owner)
        if pattern is not None and re.search(pattern, method, re.IGNORECASE):
            result.append(name)
    return result


def sections(executable, *, names=None):
    pe, = unpack_from("<I", executable, 0x3C)
    if executable[:2] != b"MZ" or executable[pe:pe + 6] != b"PE\0\0\x4c\x01":
        raise ValueError("Expected a Windows x86 executable")
    count, = unpack_from("<H", executable, pe + 6)
    optional_size, = unpack_from("<H", executable, pe + 20)
    image_base, = unpack_from("<I", executable, pe + 52)
    first = pe + 24 + optional_size
    result = {}
    for offset in range(first, first + count * 40, 40):
        name = executable[offset:offset + 8].rstrip(b"\0")
        if names is not None and name not in names:
            continue
        virtual_size, rva, size, raw = unpack_from("<4I", executable, offset + 8)
        result[name] = (image_base + rva, executable[raw:raw + min(size, virtual_size)])
    return result


def registrations(executable):
    image = sections(executable)
    text_base, text = image[b".text"]
    strings_base, strings = image[b".rdata"]
    table_base, table = image[b".data"]
    entries = defaultdict(list)
    # The Steam x86 registration arrays store a handler followed by an ASCII name pointer.
    words = iter_unpack("<I", table[:len(table) // 4 * 4])
    previous = 0
    for index, (word,) in enumerate(words):
        name_offset = word - strings_base
        if text_base <= previous < text_base + len(text) and 0 <= name_offset < len(strings):
            end = strings.find(b"\0", name_offset, name_offset + 256)
            if end != -1:
                name = strings[name_offset:end]
                if name.startswith(b"ScriptCore.") and b"::" in name:
                    entries[name.decode("ascii")].append({
                        "registration": f"{table_base + (index - 1) * 4:#010x}",
                        "handler": f"{previous:#010x}",
                    })
        previous = word
    return entries


def inventory(managed, bridges):
    with managed.open(encoding="utf-8-sig", newline="") as source:
        rows = list(csv.DictReader(source, delimiter="\t"))
    callers = defaultdict(list)
    for row in rows:
        if row["il"]:
            callers[row["target"]].append({key: row[key] for key in ("assembly", "method", "il", "edge")})
    imports = []
    for row in rows:
        if row["edge"] != "pinvoke":
            continue
        library, entry = row["target"].split("!", 1)
        owner = row["method"].split("::", 1)[0].rsplit(" ", 1)[-1]
        name = f"{owner}::{entry}"
        records = bridges.get(name, []) if library.lower().removesuffix(".dll") == "sims3common" else []
        imports.append(dict(method=row["method"], import_name=row["target"], bridge_name=name, registrations=records,
                            callers=callers.get(row["method"], [])))
    return imports


def report(managed, bridges, *, all_registrations=False):
    candidates = image_boundaries(bridges)
    imports = inventory(managed, bridges)
    if not imports or not any(row["registrations"] for row in imports):
        raise ValueError("No selected imports matched the executable's registration arrays")
    matched = defaultdict(list)
    for row in imports:
        if row["registrations"]:
            matched[row["bridge_name"]].append(row["method"])
    report = dict(
        total_registered_names=len(bridges),
        selected_imports=len(imports),
        resolved_imports=sum(len(row["registrations"]) == 1 for row in imports),
        ambiguous_imports=sum(len(row["registrations"]) > 1 for row in imports),
        unresolved_imports=sum(not row["registrations"] for row in imports),
        image_candidates=len(candidates),
        image_candidates_without_managed_declaration=[name for name in candidates if name not in matched],
        imports=imports,
    )
    if all_registrations:
        report["registrations"] = {name: dict(native=entries, managed=matched.get(name, []))
                                   for name, entries in sorted(bridges.items())}
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--native-exe", type=Path, required=True)
    action = parser.add_mutually_exclusive_group(required=True)
    action.add_argument("--managed-calls", type=Path)
    action.add_argument("--list-image-bridges", action="store_true",
                        help="emit bridge names for the extended managed scan")
    parser.add_argument("--all-registrations", action="store_true",
                        help="include the whole registration table and its managed declaration matches")
    args = parser.parse_args()
    bridges = registrations(args.native_exe.read_bytes())
    if args.list_image_bridges:
        print("\n".join(image_boundaries(bridges)))
    else:
        print(json.dumps(report(args.managed_calls, bridges, all_registrations=args.all_registrations)))


if __name__ == "__main__":
    main()
