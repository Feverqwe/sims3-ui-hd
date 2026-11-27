"""Downsample model RGB in linear light with the model alpha as coverage."""

from PIL import Image

from upscale import upscale_artwork_alpha, upscale_rgb


def weighted_rgb(model, source, size):
    shape = tuple(edge * model.scale for edge in source.size)
    return downsample_weighted(upscale_rgb(model, source, shape),
                               upscale_artwork_alpha(model, source.getchannel("A"), shape), size)


def downsample_weighted(rgb, alpha, size):
    import numpy as np

    rgb = np.asarray(rgb, dtype=np.float32) / 255
    alpha = np.asarray(alpha, dtype=np.float32) / 255
    linear = np.where(rgb <= 0.04045, rgb / 12.92, ((rgb + 0.055) / 1.055) ** 2.4)

    def resize(values):
        return np.asarray(Image.fromarray(values).resize(size, Image.Resampling.LANCZOS))

    coverage = resize(alpha)[..., None]
    ordinary = np.stack([resize(channel) for channel in np.moveaxis(linear, -1, 0)], axis=-1)
    numerator = np.stack([resize(channel * alpha) for channel in np.moveaxis(linear, -1, 0)], axis=-1)
    weighted = ordinary.copy()
    np.divide(numerator, coverage, out=weighted, where=coverage >= 1 / 255)

    def encode(values):
        values = np.clip(values, 0, 1)
        srgb = np.where(values <= 0.0031308, 12.92 * values, 1.055 * values ** (1 / 2.4) - 0.055)
        return np.rint(srgb * 255).astype(np.uint8)

    ordinary, weighted = encode(ordinary), encode(weighted)
    return Image.fromarray(weighted), Image.fromarray(np.any(ordinary != weighted, axis=-1))
