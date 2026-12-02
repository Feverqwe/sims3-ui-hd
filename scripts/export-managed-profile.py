"""Create stock-relative BSDIFF patches from the verified managed assemblies."""

import argparse
from bz2 import compress
from hashlib import file_digest
from pathlib import Path
from struct import pack
from subprocess import run
from tempfile import TemporaryDirectory


ASSEMBLIES = ("UI.dll", "GameplaySystems.dll")


def digest(path):
    with path.open("rb") as stream:
        return file_digest(stream, "sha256").digest()


def fixed_size_patch(stock, target):
    before, after = stock.read_bytes(), target.read_bytes()
    if len(before) != len(after):
        raise ValueError(f"Expected fixed-size edits in {target.name}")
    control = compress(pack("<3q", len(before), 0, 0))
    changes = compress(bytes((b - a) & 255 for a, b in zip(before, after)))
    return b"BSDIFF40" + pack("<3q", len(control), len(changes), len(before)) + control + changes + compress(b"")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("stock", "verified", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    parser.add_argument("--bsdiff", default="bsdiff")
    parser.add_argument("--fixed-size", action="store_true")
    args = parser.parse_args()
    if args.output.resolve() in {args.stock.resolve(), args.verified.resolve()}:
        parser.error("Write the patches to a separate folder")
    args.output.mkdir(parents=True, exist_ok=True)
    with TemporaryDirectory() as work:
        for name in ASSEMBLIES:
            stock, target = args.stock / name, args.verified / name
            patch = Path(work) / (name + ".bsdiff")
            if args.fixed_size:
                payload = fixed_size_patch(stock, target)
            else:
                run([args.bsdiff, stock, target, patch], check=True)
                payload = patch.read_bytes()
            content = b"S3RES\0\0\1" + digest(stock) + digest(target) + payload
            (args.output / patch.name).write_bytes(content)
            print(f"{name}: {len(content)}-byte stock-relative patch.", flush=True)


if __name__ == "__main__":
    main()
