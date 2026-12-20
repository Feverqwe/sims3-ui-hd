#!/usr/bin/env python3
"""Export the verified Steam performance patch from the two reviewed PE images."""

import argparse
import base64
import gzip
import hashlib
import json
import struct
import subprocess
import tempfile
from pathlib import Path


REFERENCE = "38f88d5399b4b0fc2026c5460a39630591c987f810ee8e006df1e33a6f551ab9"
TESTED = "4b99183b127f578cb0a73f670077a1afb53a20c4b2970eb251c7e7227be1286b"
GUARDED = "81588182e44e0d6dea59b7aac069bbc13d1e840c797ed001f50d7a8eae1b2f67"
COLLISION_REPLAY = "a1897ba7447ce487fe91160ef7ac8b452c81e78a484c86319bc6790bf3c8b379"
ARCHIVE_REPLAY = "274fd52b20f0b923a6bda67971cb945a96197f7bbc66ec717242d793c63cd453"
REFPACK_REPLAY = "fb58666ef79e22acea2df7a5b06614866c7406a71b28eeb39d4881600e2873c7"
ARCHIVE_LOOKUP_REPLAY = "cc315cc64c8e0fea9c99f67f8b14155ab66708103912f3b7e05db090a73be6c3"
SCENE_ANGLE_REPLAY = "9cb9352be49d94711266ddc23125c2e97602e522841c83c40ec6080b8359edc1"
IMAGE_BASE = 0x400000


def verified_bytes(path, expected):
    data = path.read_bytes()
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError(f"{path} does not match the reviewed image")
    return data


def section_rows(data):
    pe, = struct.unpack_from("<I", data, 0x3c)
    count, = struct.unpack_from("<H", data, pe + 6)
    optional_size, = struct.unpack_from("<H", data, pe + 20)
    section_table = pe + 24 + optional_size
    return range(section_table, section_table + count * 40, 40)


def sections_of(data):
    sections = {}
    for row in section_rows(data):
        name = data[row:row+8].rstrip(b"\0").decode("ascii")
        virtual_size, rva, raw_size, offset = struct.unpack_from("<4I", data, row + 8)
        flags, = struct.unpack_from("<I", data, row + 36)
        sections[name] = (rva, flags, data[offset:offset+raw_size], virtual_size)
    return sections


def add_priority_guard(data):
    row, = [at for at in section_rows(data) if data[at:at+8] == b".routeq\0"]
    length, rva, raw_size, raw = struct.unpack_from("<4I", data, row + 8)
    assert IMAGE_BASE + rva == 0x12bc000 and length == 0x488
    offset = (length + 15) & ~15
    source = Path(__file__).resolve().parents[1] / "patches/routing-priority-guard.S"
    with tempfile.TemporaryDirectory() as temp:
        obj, binary = Path(temp) / "guard.o", Path(temp) / "guard.bin"
        subprocess.run(["llvm-mc", "-triple=i386-pc-linux-gnu", "-filetype=obj",
                        f"-defsym=HELPER={IMAGE_BASE+rva+offset:#x}", str(source), "-o", str(obj)], check=True)
        subprocess.run(["llvm-objcopy", "-O", "binary", "-j", ".text", str(obj), str(binary)], check=True)
        guard = binary.read_bytes()
    end = offset + len(guard)
    assert end <= raw_size and not any(data[raw+length:raw+end])
    image = bytearray(data)
    for site in (0x95, 0xb7):
        opcode, displacement = struct.unpack_from("<Bi", data, raw + site)
        assert opcode == 0xe8 and site + 5 + displacement == 0x3c0
        struct.pack_into("<i", image, raw + site + 1, offset - (site + 5))
    image[raw+offset:raw+end] = guard
    struct.pack_into("<I", image, row + 8, end)
    assert hashlib.sha256(image).hexdigest() == GUARDED
    return image


def apply_code_blocks(data, source_name, blocks, expected):
    source = Path(__file__).resolve().parents[1] / "patches" / source_name
    image = bytearray(data)
    with tempfile.TemporaryDirectory() as temp:
        obj = Path(temp) / "patch.o"
        binary = Path(temp) / "patch.bin"
        subprocess.run(["llvm-mc", "-triple=i386-pc-linux-gnu", "-filetype=obj",
                        str(source), "-o", str(obj)], check=True)
        for section, start, end in blocks:
            subprocess.run(["llvm-objcopy", "-O", "binary", "-j", section,
                            str(obj), str(binary)], check=True)
            code = binary.read_bytes()
            if len(code) != end - start:
                raise ValueError(f"{source_name} section {section} does not fit its Steam code range")
            image[start - IMAGE_BASE:end - IMAGE_BASE] = code
    if hashlib.sha256(image).hexdigest() != expected:
        raise ValueError(f"{source_name} does not reproduce the x86 replay image")
    return image


def optimize_collision_ray(data):
    return apply_code_blocks(data, "collision-ray.S", (
        (".origin", 0x67e33c, 0x67e365),
        (".convert", 0x67e3da, 0x67e3de),
        (".bary", 0x67e3e4, 0x67e4a9),
    ), COLLISION_REPLAY)


def optimize_archive_counter(data):
    return apply_code_blocks(data, "archive-use-counter.S", (
        (".acquire", 0x73472b, 0x73473b),
        (".release", 0x7347da, 0x7347ea),
    ), ARCHIVE_REPLAY)


def optimize_refpack_decode(data):
    row, = [at for at in section_rows(data) if data[at:at+8] == b".refpk\0\0"]
    length, rva, raw_size, raw = struct.unpack_from("<4I", data, row + 8)
    if IMAGE_BASE + rva != 0x12be000 or length != 0x1b2:
        raise ValueError("unexpected RefPack helper section layout")
    image = bytearray(data)
    source = Path(__file__).resolve().parents[1] / "patches/refpack-decode.S"
    blocks = (
        (".matches", 0x48, 0x100, 0),
        (".literals", 0x134, 0x180, 0xcc),
        (".repeat", length, raw_size, 0),
    )
    with tempfile.TemporaryDirectory() as temp:
        obj, binary = Path(temp) / "refpack.o", Path(temp) / "refpack.bin"
        subprocess.run(["llvm-mc", "-triple=i386-pc-linux-gnu", "-filetype=obj",
                        str(source), "-o", str(obj)], check=True)
        end = length
        for section, start, limit, padding in blocks:
            subprocess.run(["llvm-objcopy", "-O", "binary", "-j", section,
                            str(obj), str(binary)], check=True)
            code = binary.read_bytes()
            stop = start + len(code)
            if not code or stop > limit or any(b != padding for b in data[raw+start:raw+stop]):
                raise ValueError(f"{section} does not fit the reviewed RefPack padding")
            image[raw+start:raw+stop] = code
            end = max(end, stop)
    for address, before, target in (
        (0x4eb5f5, "e9062bdd00", 0x12be048),
        (0x4eb6b5, "e9c62add00", 0x12be0a0),
        (0x4eb6f2, "8a0183ea01", 0x12be134),
    ):
        at = address - IMAGE_BASE
        if data[at:at+5] != bytes.fromhex(before):
            raise ValueError(f"unexpected RefPack hook input at {address:#x}")
        struct.pack_into("<Bi", image, at, 0xe9, target - address - 5)
    struct.pack_into("<I", image, row + 8, end)
    if hashlib.sha256(image).hexdigest() != REFPACK_REPLAY:
        raise ValueError("the RefPack patch does not reproduce the x86 replay image")
    return image


def optimize_archive_key_lookup(data):
    row, = [at for at in section_rows(data) if data[at:at+8] == b".refpk\0\0"]
    length, rva, raw_size, raw = struct.unpack_from("<4I", data, row + 8)
    if IMAGE_BASE + rva != 0x12be000 or length != 0x1d1:
        raise ValueError("unexpected archive helper section layout")
    offset = (length + 15) & ~15
    source = Path(__file__).resolve().parents[1] / "patches/archive-key-lookup.S"
    with tempfile.TemporaryDirectory() as temp:
        obj = Path(temp) / "archive-key-lookup.o"
        binary = Path(temp) / "archive-key-lookup.bin"
        subprocess.run(["llvm-mc", "-triple=i386-pc-linux-gnu", "-filetype=obj",
                        str(source), "-o", str(obj)], check=True)
        subprocess.run(["llvm-objcopy", "-O", "binary", "-j", ".text",
                        str(obj), str(binary)], check=True)
        code = binary.read_bytes()
    end = offset + len(code)
    if not code or end > raw_size or any(data[raw+length:raw+end]):
        raise ValueError("archive key lookup does not fit the helper padding")
    call = 0x72daf9
    at = call - IMAGE_BASE
    if struct.unpack_from("<Bi", data, at) != (0xe8, 0x5492e0 - call - 5):
        raise ValueError("unexpected Steam archive key lookup call")
    image = bytearray(data)
    # Keep the shared scalar entry and redirect only the archive index call.
    struct.pack_into("<i", image, at + 1, IMAGE_BASE + rva + offset - call - 5)
    image[raw+offset:raw+end] = code
    struct.pack_into("<I", image, row + 8, end)
    if hashlib.sha256(image).hexdigest() != ARCHIVE_LOOKUP_REPLAY:
        raise ValueError("the archive key lookup patch does not reproduce the x86 replay image")
    return image


def optimize_scene_angle(data):
    start, tail, stop = (address - IMAGE_BASE for address in (0x689230, 0x6892c0, 0x689301))
    source = Path(__file__).resolve().parents[1] / "patches/scene-angle.S"
    with tempfile.TemporaryDirectory() as temp:
        obj = Path(temp) / "scene-angle.o"
        binary = Path(temp) / "scene-angle.bin"
        subprocess.run(["llvm-mc", "-triple=i386-pc-linux-gnu", "-filetype=obj",
                        str(source), "-o", str(obj)], check=True)
        subprocess.run(["llvm-objcopy", "-O", "binary", "-j", ".text",
                        str(obj), str(binary)], check=True)
        prefix = binary.read_bytes()
    if not prefix or len(prefix) >= tail - start:
        raise ValueError("the scene angle prefix does not fit its Steam code range")
    # The retained tail has only internal relative branches and keeps its original constants.
    code = prefix + data[tail:stop]
    image = bytearray(data)
    image[start:stop] = code.ljust(stop - start, b"\xcc")
    if hashlib.sha256(image).hexdigest() != SCENE_ANGLE_REPLAY:
        raise ValueError("the scene angle patch does not reproduce the x86 replay image")
    return image


def encode(blob):
    return base64.b64encode(blob).decode("ascii")


def add_segment_cells(payload, reference, tested):
    address, hook = 0x12c3000, 0x6277ff
    before = bytes.fromhex("f30f1088b4000000")
    for image in (reference, tested):
        rva, _, text, _ = image[".text"]
        offset = hook - IMAGE_BASE - rva
        if text[offset:offset+len(before)] != before:
            raise ValueError("unexpected Steam segment cell instructions")
    rva, _, constants, _ = reference[".rdata"]
    for va, bits in ((0xfcc24c, 0x43800000), (0x107a538, 0x3f800000), (0x108af84, 0x3b800000)):
        if struct.unpack_from("<I", constants, va - IMAGE_BASE - rva)[0] != bits:
            raise ValueError(f"unexpected Steam segment cell constant at {va:#x}")
    source = Path(__file__).resolve().parents[1] / "patches/route-segment-cells.S"
    with tempfile.TemporaryDirectory() as temp:
        obj, binary = Path(temp) / "segment.o", Path(temp) / "segment.bin"
        subprocess.run(["llvm-mc", "-triple=i386-pc-linux-gnu", "-filetype=obj",
                        f"-defsym=HELPER={address:#x}", str(source), "-o", str(obj)], check=True)
        subprocess.run(["llvm-objcopy", "-O", "binary", "-j", ".text", str(obj), str(binary)], check=True)
        code = binary.read_bytes()
    if not 0 < len(code) <= 0x1000:
        raise ValueError("segment cell code does not fit its section")
    jump = struct.pack("<Bi", 0xe9, address - hook - 5)
    if any(edit["address"] < hook + len(before) and
           hook < edit["address"] + len(base64.b64decode(edit["before"])) for edit in payload["edits"]):
        raise ValueError("the performance patch already edits the segment cell hook")
    payload["edits"].append({"address": hook, "before": encode(before), "after": encode(jump + before[5:])})
    payload["edits"].sort(key=lambda edit: edit["address"])
    payload["sections"].append({"name": ".segcell", "address": address, "flags": 0x60000020, "data": encode(code)})


def add_refpack_encoder(payload):
    # Keep the encoder's original table and match decisions. Mix the same
    # three bytes at both hash sites, then compare match prefixes in SSE2.
    for address, before, after in (
        (0x4ebc4c, "0fb64f018b54245033c08a27c1e1048a470233c1",
         "0fb7070fb64f026bc96d66c1c00531c88b542450"),
        (0x4ebef0, "0fb657018b5c24508b6c245433c98a2fc1e20483c7018a4f0133ca",
         "0fb70f0fb657026bd26d66c1c10531d18b5c24508b6c2454476690"),
    ):
        stock, replacement = bytes.fromhex(before), bytes.fromhex(after)
        if len(stock) != len(replacement) or any(
            edit["address"] < address + len(stock)
            and address < edit["address"] + len(base64.b64decode(edit["before"]))
            for edit in payload["edits"]
        ):
            raise ValueError(f"unexpected RefPack encoder hash edit at {address:#x}")
        payload["edits"].append({"address": address, "before": encode(stock), "after": encode(replacement)})

    section, = (entry for entry in payload["sections"] if entry["name"] == ".refpk")
    base = section["address"]
    original = base64.b64decode(section["data"])
    offset = (len(original) + 15) & ~15
    code = bytearray.fromhex(
        "89f929e931c08b5c242883eb0478488b17335500755483c00483eb0c782439d87720"
        "f30f6f0407f30f6f4c0500660f74c1660fd7d081f2ffff0000753783c010ebdc"
        "83c30c39d8770e8b140733540500751883c004ebee83c30439d8731b8a14073a"
        "540500751240ebf00fbcd2c1ea0301d0eb050fbcd201d0e900000000"
    )
    if base != 0x12be000 or len(original) != 0x20e or offset + len(code) > 0x1000:
        raise ValueError("unexpected RefPack encoder helper layout")
    target = base + offset
    struct.pack_into("<i", code, len(code) - 4, 0x4ebcd6 - (target + len(code)))
    section["data"] = encode(original.ljust(offset, b"\0") + code)

    hook = 0x4ebcb8
    edit, = (entry for entry in payload["edits"]
             if entry["address"] <= hook < entry["address"] + len(base64.b64decode(entry["before"])))
    branch = hook - edit["address"]
    patched = bytearray(base64.b64decode(edit["after"]))
    if patched[branch:branch + 5] != struct.pack("<Bi", 0xe9, base - hook - 5):
        raise ValueError("unexpected RefPack encoder entry jump")
    struct.pack_into("<i", patched, branch + 1, target - hook - 5)
    edit["after"] = encode(patched)
    payload["edits"].sort(key=lambda entry: entry["address"])


def code_edits(reference, tested):
    base, flags, before, length = reference
    assert (base, flags, len(before), length) == (tested[0], tested[1], len(tested[2]), tested[3])
    after = tested[2]
    blocks = []
    for index, (old, new) in enumerate(zip(before, after)):
        if old == new:
            continue
        # Include neighboring stock bytes to guard edits as small as one opcode byte.
        start, end = max(0, index - 4), min(length, index + 5)
        if blocks and start <= blocks[-1][1]:
            blocks[-1] = (blocks[-1][0], end)
        else:
            blocks.append((start, end))
    return [
        {"address": IMAGE_BASE + base + start,
         "before": encode(before[start:end]), "after": encode(after[start:end])}
        for start, end in blocks
    ]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("reference", type=Path)
    parser.add_argument("tested", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    reference = sections_of(verified_bytes(args.reference, REFERENCE))
    guarded = add_priority_guard(verified_bytes(args.tested, TESTED))
    archive = optimize_archive_counter(optimize_collision_ray(guarded))
    archive = optimize_archive_key_lookup(optimize_refpack_decode(archive))
    tested = sections_of(optimize_scene_angle(archive))
    assert all(tested[name] == section for name, section in reference.items() if name != ".text")
    sections = []
    for name in tested.keys() - reference.keys():
        rva, flags, data, length = tested[name]
        assert 0 < length <= len(data) and not any(data[length:])
        sections.append({"name": name, "address": IMAGE_BASE + rva, "flags": flags, "data": encode(data[:length])})
    payload = {"edits": code_edits(reference[".text"], tested[".text"]),
               "sections": sorted(sections, key=lambda section: section["address"])}
    add_segment_cells(payload, reference, tested)
    add_refpack_encoder(payload)
    with args.output.open("wb") as stream, gzip.GzipFile(filename="", mode="wb", fileobj=stream, mtime=0) as zipped:
        zipped.write((json.dumps(payload, separators=(",", ":")) + "\n").encode("ascii"))


if __name__ == "__main__":
    main()
