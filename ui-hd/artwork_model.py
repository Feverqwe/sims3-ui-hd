"""Render full-image model alpha and the audited UI edge pass."""

from io import BytesIO

from PIL import Image

from alpha_weighted_resize import downsample_weighted
from edge_padding import pad_weighted_tile
from upscale import bound_artwork_alpha, upscale_rgb


def artwork_support(image):
    return image.getchannel("A").point([0] + [255] * 255).convert("1", dither=Image.Dither.NONE)


def fit_artwork_support(alpha, coverage):
    return Image.composite(alpha.point([1] + list(range(1, 256))), Image.new("L", alpha.size), coverage)


def restore_bottom_edge(original, hd):
    if hd.size != tuple(side * 2 for side in original.size):
        raise ValueError("Expected a double-resolution active tab")
    support = original.getchannel("A").getbbox()
    if support is None or support[3] == original.height:
        raise ValueError("Expected the stock active tab to have a transparent bottom margin")
    # Include the authored rim and avoid ringing into its transparent margin.
    top = max(0, 2 * (support[3] - 2))
    lower = original.resize(hd.size, Image.Resampling.BILINEAR).crop((0, top, hd.width, hd.height))
    hd.paste(lower, (0, top))
    return hd


def render_artwork(source, network, alpha_mode, coverage):
    size = tuple(edge * 2 for edge in source.size)
    shape = tuple(edge * network.scale for edge in source.size)
    source_alpha = source.getchannel("A")
    rgb4 = upscale_rgb(network, source, shape)
    alpha4 = upscale_rgb(network, source_alpha, shape)
    alpha = alpha4.resize(size, Image.Resampling.LANCZOS).convert("L")
    if alpha_mode == "color":
        alpha = bound_artwork_alpha(source_alpha, alpha)
    elif alpha_mode != "flat":
        raise ValueError(f"Unknown artwork alpha recipe {alpha_mode!r}")
    result = rgb4.resize(size, Image.Resampling.LANCZOS)
    if coverage is not None:
        # Pad from the same visible texels even if inference rounds an edge
        # alpha between zero and one on a different machine.
        alpha = fit_artwork_support(alpha, coverage)
    result.putalpha(alpha)
    if coverage is not None:
        extrema = source.getextrema()
        colored_edge = extrema[3][0] != extrema[3][1] and any(lo != hi for lo, hi in extrema[:3])
        weighted = downsample_weighted(rgb4, bound_artwork_alpha(source_alpha, alpha4.convert("L")), size) if colored_edge else None
        result, _, _ = pad_weighted_tile(result, weighted)
    output = BytesIO()
    result.save(output, "PNG", **({"compress_level": 3} if coverage is not None else {}))
    return output.getvalue()
