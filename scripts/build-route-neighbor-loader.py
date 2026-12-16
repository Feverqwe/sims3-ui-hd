"""Assemble the x86 neighbor loader embedded in the native profile builder."""

import struct
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]


def text_section(elf):
    if elf[:7] != b"\x7fELF\x01\x01\x01" or struct.unpack_from("<H", elf, 18)[0] != 3:
        raise ValueError("Expected a little-endian i386 ELF object")
    offset, = struct.unpack_from("<I", elf, 32)
    width, count, names_index = struct.unpack_from("<HHH", elf, 46)
    if width != 40:
        raise ValueError("Unexpected ELF section entry size")
    sections = [struct.unpack_from("<10I", elf, offset + i * width) for i in range(count)]
    names_offset, names_size = sections[names_index][4:6]
    names = elf[names_offset:names_offset + names_size]
    index, = [i for i, section in enumerate(sections)
              if names[section[0]:].split(b"\0", 1)[0] == b".text"]
    if any(section[1] in (4, 9) and section[7] == index for section in sections):
        raise ValueError("Unexpected relocation in native loader text")
    start, size = sections[index][4:6]
    return elf[start:start + size]


def main():
    patches = ROOT / "patches"
    source = ".set route_neighbors,1\n" + (patches / "route-water-loader.S").read_text()
    with TemporaryDirectory(prefix="sims3-neighbor-loader-") as directory:
        obj = Path(directory) / "loader.o"
        subprocess.run(["clang", "-target", "i386-unknown-linux-gnu", "-I", str(patches),
                        "-c", "-x", "assembler", "-", "-o", str(obj)],
                       input=source, text=True, check=True)
        loader = text_section(obj.read_bytes())
    # The following section contains shared loader state at the next page.
    if not loader or len(loader) > 0x1000:
        raise ValueError("Native neighbor loader exceeds its code page")
    (ROOT / "installer/native-route-neighbor-loader.bin").write_bytes(loader)


if __name__ == "__main__":
    main()
