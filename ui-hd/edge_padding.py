"""Extend edge RGB into fully transparent pixels without changing coverage."""

from io import BytesIO

from PIL import Image


def pad_rgb(image):
    import numpy as np
    from scipy.ndimage import distance_transform_edt

    pixels = np.asarray(image)
    transparent = pixels[..., 3] == 0
    rgb = pixels[..., :3].copy()
    if not transparent.any() or transparent.all():
        return Image.fromarray(rgb), 0, 0.0
    distances, indices = distance_transform_edt(transparent, return_indices=True)
    edge = transparent & (distances <= 4)
    colors = rgb[tuple(indices[:, edge])]
    delta = np.abs(colors.astype(np.int16) - rgb[edge])
    rgb[edge] = colors
    return Image.fromarray(rgb), int(np.any(delta, axis=1).sum()), float(delta.mean())


def padded_artwork(image):
    rgb, changed, _ = pad_rgb(image)
    if not changed:
        return image, 0
    rgb.putalpha(image.getchannel("A"))
    return rgb, changed


def verify_padding(before, after):
    import numpy as np

    original, padded = np.asarray(before), np.asarray(after)
    if (original.shape != padded.shape or not np.array_equal(original[..., 3], padded[..., 3])
            or not np.array_equal(original[original[..., 3] != 0], padded[original[..., 3] != 0])):
        raise ValueError("Edge padding changes alpha or RGB at visible pixels")


def pad_weighted_tile(tile, weighted=None):
    applied = weighted is not None and bool(weighted[1].getbbox())
    if applied:
        alpha = tile.getchannel("A")
        tile.paste(weighted[0], mask=weighted[1])
        tile.putalpha(alpha)
    padded, pixels = padded_artwork(tile)
    verify_padding(tile, padded)
    return padded, pixels, applied


def pad_png(payload):
    with Image.open(BytesIO(payload)) as png:
        before = png.convert("RGBA")
    after, changed = padded_artwork(before)
    if not changed:
        return payload, 0
    verify_padding(before, after)
    buffer = BytesIO()
    after.save(buffer, "PNG", compress_level=3)
    return buffer.getvalue(), changed
