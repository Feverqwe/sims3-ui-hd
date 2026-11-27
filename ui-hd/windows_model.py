"""Run model inference in a persistent Windows Python process from WSL."""

import atexit
from pathlib import Path
from struct import Struct
from subprocess import PIPE, Popen, TimeoutExpired, check_output
import sys

from PIL import Image


SCALE = Struct("<I")
DIMENSIONS = Struct("<4I")


def windows_path(path):
    return check_output(["wslpath", "-w", str(path.resolve())], text=True).strip()


def receive(stream, size):
    data = stream.read(size)
    if len(data) != size:
        raise RuntimeError("Windows model worker closed its output early. See its stderr for details.")
    return data


def stop(process):
    try:
        process.stdin.close()
    finally:
        process.stdout.close()
        try:
            process.wait(timeout=5)
        except TimeoutExpired:
            process.kill()
            process.wait()


class WindowsModel:
    def __init__(self, python, weights):
        argv = [python, "-B", windows_path(Path(__file__)), windows_path(weights)]
        self.process = Popen(argv, stdin=PIPE, stdout=PIPE)
        try:
            self.scale, = SCALE.unpack(receive(self.process.stdout, SCALE.size))
        except BaseException:
            stop(self.process)
            raise
        atexit.register(stop, self.process)

    def upscale(self, source, size):
        self.process.stdin.write(DIMENSIONS.pack(*source.size, *size))
        self.process.stdin.write(source.tobytes())
        self.process.stdin.flush()
        data = receive(self.process.stdout, size[0] * size[1] * 3)
        return Image.frombytes("RGB", size, data)


def serve(weights, input_stream, output_stream):
    from upscale import load_model, upscale_rgb

    model = load_model(weights, "cuda")
    output_stream.write(SCALE.pack(model.scale))
    output_stream.flush()
    while header := input_stream.read(DIMENSIONS.size):
        width, height, target_width, target_height = DIMENSIONS.unpack(header)
        pixels = receive(input_stream, width * height * 3)
        source = Image.frombytes("RGB", (width, height), pixels)
        result = upscale_rgb(model, source, (target_width, target_height))
        output_stream.write(result.tobytes())
        output_stream.flush()


if __name__ == "__main__":
    serve(Path(sys.argv[1]), sys.stdin.buffer, sys.stdout.buffer)
