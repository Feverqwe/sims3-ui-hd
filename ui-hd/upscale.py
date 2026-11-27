from hashlib import file_digest
from os import environ
import sys
from zipfile import ZipFile

from PIL import Image, ImageChops, ImageFilter
from windows_model import WindowsModel

ARCHIVE_SHA256 = "27749962bc934779f867730cdb10617e3d7475313f920a7a966c56b75dbdbeda"
MODEL_FILE = "4x_IllustrationJaNai_V3detail_HAT_L_28k_bf16.safetensors"


def model_image(model, tensor, size, *, block=256, pad=32):
    import torch

    _, _, height, width = tensor.shape
    scale = model.scale
    output = torch.empty((3, height * scale, width * scale), dtype=torch.uint8, device="cpu")
    with torch.inference_mode():
        for y in range(0, height, block):
            for x in range(0, width, block):
                right, bottom = min(x + block, width), min(y + block, height)
                left0, top0 = max(0, x - pad), max(0, y - pad)
                patch = tensor[:, :, top0:min(bottom+pad, height), left0:min(right+pad, width)]
                result = model(patch.contiguous().to(model.device))[0]
                dx, dy = (x-left0)*scale, (y-top0)*scale
                result = result[:, dy:dy+(bottom-y)*scale, dx:dx+(right-x)*scale]
                output[:, y*scale:bottom*scale, x*scale:right*scale] = result.clamp(0, 1).mul(255).round().byte().cpu()
    raw = output.permute(1, 2, 0).contiguous().numpy().tobytes()
    image = Image.frombytes("RGB", (width*scale, height*scale), raw)
    return image if image.size == size else image.resize(size, Image.Resampling.LANCZOS)


def load_model(archive_path, device):
    if device == "cuda" and sys.platform == "linux" and (python := environ.get("TS3_MODEL_WINDOWS_PYTHON")):
        return WindowsModel(python, archive_path)

    from safetensors.torch import load
    from spandrel import ModelLoader
    import torch

    if device == "cuda":
        if not torch.cuda.is_available():
            raise RuntimeError("PyTorch CUDA is unavailable")
        torch.set_num_threads(min(torch.get_num_threads(), 4))
    with archive_path.open("rb") as archive_file:
        if file_digest(archive_file, "sha256").hexdigest() != ARCHIVE_SHA256:
            raise ValueError(f"Unexpected model archive checksum: {archive_path}")
    with ZipFile(archive_path) as archive:
        weights = load(archive.read(MODEL_FILE))
    model = ModelLoader(device="cpu").load_from_state_dict(weights).eval()
    return model.to(device=device, dtype=torch.float32)


def upscale_rgb(model, source, size):
    rgb = source.convert("RGB")
    if isinstance(model, WindowsModel):
        return model.upscale(rgb, size)

    import torch

    tensor = torch.frombuffer(bytearray(rgb.tobytes()), dtype=torch.uint8)
    tensor = tensor.reshape(source.height, source.width, 3).permute(2, 0, 1).unsqueeze(0).float() / 255
    return model_image(model, tensor, size, block=96, pad=16)


def upscale_artwork_alpha(model, alpha, size):
    """Infer the edge coverage within the original artwork's visible bounds."""
    if alpha.mode != "L":
        raise ValueError("Expected a single alpha channel")
    low, high = alpha.getextrema()
    if low == high:
        return Image.new("L", size, low)
    generated = upscale_rgb(model, alpha, size).convert("L")
    return bound_artwork_alpha(alpha, generated)


def bound_artwork_alpha(alpha, generated):
    size = generated.size
    nearest = Image.Resampling.NEAREST
    lower = alpha.filter(ImageFilter.MinFilter(3)).resize(size, nearest)
    upper = alpha.filter(ImageFilter.MaxFilter(3)).resize(size, nearest)
    coverage = ImageChops.darker(ImageChops.lighter(generated, lower), upper)
    bounds = alpha.resize(size, nearest).getbbox()
    result = Image.new("L", size)
    result.paste(coverage.crop(bounds), bounds)
    return result


def upscale(model, source, size, alpha):
    result = upscale_rgb(model, source, size)
    result.putalpha(alpha)
    return result
