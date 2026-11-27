"""Create stock-relative BSDIFF patches from the verified managed assemblies."""

import argparse
from hashlib import file_digest
from pathlib import Path
from subprocess import run
from tempfile import TemporaryDirectory


ASSEMBLIES = ("UI.dll", "GameplaySystems.dll")


def digest(path):
    with path.open("rb") as stream:
        return file_digest(stream, "sha256").digest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("stock", "verified", "output"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    parser.add_argument("--bsdiff", default="bsdiff")
    args = parser.parse_args()
    if args.output.resolve() in {args.stock.resolve(), args.verified.resolve()}:
        parser.error("Write the patches to a separate folder")
    args.output.mkdir(parents=True, exist_ok=True)
    with TemporaryDirectory() as work:
        for name in ASSEMBLIES:
            stock, target = args.stock / name, args.verified / name
            patch = Path(work) / (name + ".bsdiff")
            run([args.bsdiff, stock, target, patch], check=True)
            content = b"S3RES\0\0\1" + digest(stock) + digest(target) + patch.read_bytes()
            (args.output / patch.name).write_bytes(content)
            print(f"{name}: {len(content)}-byte stock-relative patch.", flush=True)


if __name__ == "__main__":
    main()
