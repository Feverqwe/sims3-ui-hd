from hashlib import sha256
from pathlib import Path
from struct import Struct, pack, pack_into, unpack, unpack_from
from tempfile import NamedTemporaryFile

from refpack import refpack


def index(stream):
    header = stream.read(96)
    if len(header) != 96 or header[:8] != b"DBPF\x02\0\0\0":
        raise ValueError("Expected Sims 3 DBPF version 2")
    count = unpack_from("<I", header, 36)[0]
    if count == 0:
        return
    stream.seek(unpack_from("<I", header, 64)[0])
    flags, = unpack("<I", stream.read(4))
    if flags & ~7:
        raise ValueError(f"Unsupported index flags {flags:#x}")
    fixed = [unpack("<I", stream.read(4))[0] if flags & (1 << i) else None for i in range(3)]
    start = stream.tell()
    entry = Struct("<" + "I" * fixed.count(None) + "IIIIHH")
    block_entries = 4096
    for offset in range(0, count, block_entries):
        # A caller can read a resource on this stream between two yielded entries.
        stream.seek(start + offset * entry.size)
        size = min(block_entries, count - offset) * entry.size
        block = stream.read(size)
        if len(block) != size:
            raise ValueError("Truncated DBPF index")
        for fields in entry.iter_unpack(block):
            values = iter(fields)
            kind, group, high = (next(values) if value is None else value for value in fixed)
            low, pos, stored, logical, compression, _ = values
            yield (kind, group, (high << 32) | low), (pos, stored & 0x7fffffff, logical, compression)


def resource(stream, record):
    pos, stored, size, compression = record
    stream.seek(pos)
    data = stream.read(stored)
    if compression == 0xffff:
        data = refpack(data, size)
    elif compression:
        raise ValueError(f"Unsupported compression {compression:#x}")
    if len(data) != size:
        raise ValueError("Resource size mismatch")
    return data


def resource_prefix(stream, record, length):
    """Read an uncompressed header without expanding the entire resource."""
    if length < 0:
        raise ValueError("Resource prefix length must be nonnegative")
    pos, stored, size, compression = record
    length = min(length, size)
    if not length:
        return b""
    stream.seek(pos)
    if compression == 0xffff:
        # RefPack uses at most four command bytes before emitting output.
        data = refpack(stream.read(min(stored, 10 + 5 * length)), size, prefix=length)
    elif not compression:
        data = stream.read(min(stored, length))
    else:
        raise ValueError(f"Unsupported compression {compression:#x}")
    if len(data) != length:
        raise ValueError("Resource prefix size mismatch")
    return data


def write_overrides(destination, entries, validate=None):
    """Write a DBPF transactionally and reopen it to verify all override bytes."""
    destination.parent.mkdir(parents=True, exist_ok=True)
    with NamedTemporaryFile(dir=destination.parent, delete=False) as staged:
        temporary = Path(staged.name)
    try:
        with temporary.open("wb") as output:
            header = bytearray(96)
            header[:4] = b"DBPF"
            output.write(header)
            records, hashes = [], {}
            for key, data in entries:
                if key in hashes:
                    raise ValueError(f"Duplicate override {key}")
                if len(data) > 0x7fffffff or output.tell() + len(data) > 0xffffffff:
                    raise ValueError("DBPF resource or file offset limit exceeded")
                kind, group, instance = key
                records.append((kind, group, instance >> 32, instance & 0xffffffff,
                                output.tell(), len(data) | 0x80000000, len(data), 0, 1))
                hashes[key] = sha256(data).digest()
                output.write(data)
            index_size = 4 + 32 * len(records)
            if output.tell() + index_size > 0xffffffff:
                raise ValueError("DBPF index offset limit exceeded")
            for offset, value in ((4, 2), (36, len(records)), (44, index_size),
                                  (60, 3), (64, output.tell())):
                pack_into("<I", header, offset, value)
            output.write(pack("<I", 0))
            for row in records:
                output.write(pack("<7I2H", *row))
            output.seek(0)
            output.write(header)
        with temporary.open("rb") as output:
            saved = dict(index(output))
            if saved.keys() != hashes.keys():
                raise ValueError("Output DBPF index does not match the selected resource keys")
            for key, record in saved.items():
                if sha256(resource(output, record)).digest() != hashes[key]:
                    raise ValueError(f"Output resource bytes differ: {key}")
        if validate is not None:
            validate(temporary)
        temporary.replace(destination)
    finally:
        temporary.unlink(missing_ok=True)
