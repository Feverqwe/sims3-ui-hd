"""Read the active PNG density records from a Steam PE32 candidate."""

from struct import iter_unpack, unpack_from


def density_section(image, name):
    pe, = unpack_from("<I", image, 0x3c)
    if image[:2] != b"MZ" or image[pe:pe + 6] != b"PE\0\0\x4c\x01":
        raise ValueError("Expected a Windows x86 executable")
    count, = unpack_from("<H", image, pe + 6)
    optional_size, = unpack_from("<H", image, pe + 20)
    image_base, = unpack_from("<I", image, pe + 52)
    first = pe + 24 + optional_size
    for section in range(first, first + count * 40, 40):
        if image[section:section + 8].rstrip(b"\0") == name:
            length, rva, raw_size, start = unpack_from("<4I", image, section + 8)
            if length < 4 or length > raw_size or start + length > len(image):
                raise ValueError(f"Malformed PNG density section {name!r}")
            return image_base + rva, image[start:start + length]
    return None, b""


def base_density_records(image):
    _, data = density_section(image, b".hdkeys")
    if not data:
        return {}
    count, = unpack_from("<I", data)
    if len(data) != 4 + 16 * count:
        raise ValueError("Malformed standalone density table")
    entries = {instance: (width, height) for instance, width, height in iter_unpack("<QII", data[4:])}
    if len(entries) != count:
        raise ValueError("Duplicate standalone density key")
    return entries


def grouped_density_table(image):
    address, data = density_section(image, b".hdgroup")
    if not data:
        return None, {}
    count, = unpack_from("<I", data)
    length = 4 + 20 * count
    if not count or length >= len(data):
        raise ValueError("Malformed grouped PNG density table")
    rows = {(group, instance): (width, height)
            for group, instance, width, height in iter_unpack("<IQII", data[4:length])}
    if len(rows) != count or any(group in (0, 0x41544c32) or not all(size) or any(n % 2 for n in size)
                                 for (group, _), size in rows.items()):
        raise ValueError("Invalid grouped PNG density entries")
    return address + length, rows
