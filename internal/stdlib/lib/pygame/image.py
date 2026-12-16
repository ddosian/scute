# pygame.image -- BMP image loading/saving over SDL2 (P11.06).
#
# Supported: load(path), save(surface, path), tobytes(surface, format),
# frombytes(data, size, format), frombuffer(data, size, format). BMP paths use
# SDL_RWFromFile + SDL_LoadBMP_RW/SDL_SaveBMP_RW through the _sdl2 FFI binding
# and are converted to 32-bit RGBA. Formats other than BMP require
# SDL2_image, which is not installed/bound in this Scute build; those calls
# raise pygame.error explicitly naming SDL2_image rather than faking PNG/JPEG
# support. Corrupt or missing BMP files raise pygame.error with SDL's message.
#
# Divergences: only path strings are accepted (no Python file objects);
# frombuffer copies bytes into a new SDL surface (no zero-copy buffer view);
# tobytes supports "RGBA" and "RGB" only; flipped=True is an explicit error;
# get_extended is absent.

import _sdl2
from ._error import error
from .surface import Surface

_PIXELFORMAT_RGBA32 = 0x16762004


def _extension(path):
    parts = path.split("/")
    base = parts[len(parts) - 1]
    dot = -1
    for index in range(len(base)):
        if base[index] == ".":
            dot = index
    if dot < 0:
        return ""
    return base[dot:].lower()


def _pair_size(size):
    if not isinstance(size, (tuple, list)) or len(size) != 2:
        raise TypeError("image size must be a pair of integers")
    width = size[0]
    height = size[1]
    if not isinstance(width, (int, float)) or not isinstance(height, (int, float)):
        raise TypeError("image size must be a pair of integers")
    return (int(width), int(height))


def load(file, namehint=""):
    if not isinstance(file, str):
        raise TypeError("pygame.image.load requires a path string in the Scute subset")
    extension = _extension(file)
    if extension != ".bmp":
        if extension == "":
            extension = "(no extension)"
        raise error(
            "pygame.image.load: " + extension + " format requires SDL2_image, which is not "
            "installed or bound in this Scute build; only BMP is supported"
        )
    handle = _sdl2.sdl_load_bmp(file)
    if handle is None:
        text = _sdl2.SDL_GetError()
        if text == "":
            text = "could not load BMP image: " + file
        raise error(text)
    info = _sdl2.sdl_surface_info(handle)
    width = info[0]
    height = info[1]
    converted = _sdl2.SDL_ConvertSurfaceFormat(handle, _PIXELFORMAT_RGBA32, 0)
    if converted is None:
        text = _sdl2.SDL_GetError()
        _sdl2.SDL_FreeSurface(handle)
        if text == "":
            text = "could not convert loaded BMP surface"
        raise error(text)
    _sdl2.SDL_FreeSurface(handle)
    return Surface((width, height), 0, 32, _handle=converted, _owned=True, _alpha=None)


def save(surface, file, namehint=""):
    if not isinstance(surface, Surface):
        raise TypeError("pygame.image.save requires a Surface")
    if not isinstance(file, str):
        raise TypeError("pygame.image.save requires a path string in the Scute subset")
    surface._check()
    extension = _extension(file)
    if extension != ".bmp":
        if extension == "":
            extension = "(no extension)"
        raise error(
            "pygame.image.save: " + extension + " format requires SDL2_image, which is not "
            "installed or bound in this Scute build; only BMP is supported"
        )
    status = _sdl2.sdl_save_bmp(surface._ptr, file)
    if status != 0:
        text = _sdl2.SDL_GetError()
        if text == "":
            text = "could not save BMP image: " + file
        raise error(text)


def tobytes(surface, format, flipped=False):
    if not isinstance(surface, Surface):
        raise TypeError("pygame.image.tobytes requires a Surface")
    if format != "RGBA" and format != "RGB":
        raise error("pygame.image.tobytes supports only 'RGBA' and 'RGB' in the Scute subset")
    if flipped:
        raise error("pygame.image.tobytes flipped=True is not supported in the Scute subset")
    surface._check()
    raw = surface.tobytes()
    if format == "RGBA":
        return raw
    out = bytearray()
    index = 0
    limit = len(raw)
    while index + 3 < limit:
        out.append(raw[index])
        out.append(raw[index + 1])
        out.append(raw[index + 2])
        index = index + 4
    return bytes(out)


def frombytes(data, size, format, flipped=False):
    if not isinstance(data, (bytes, bytearray)):
        raise TypeError("pygame.image.frombytes data must be bytes or bytearray")
    width, height = _pair_size(size)
    if format != "RGBA":
        raise error(
            "pygame.image.frombytes supports only format 'RGBA' in the Scute subset "
            "(and frombuffer copies instead of sharing memory)"
        )
    if flipped:
        raise error("pygame.image.frombytes flipped=True is not supported in the Scute subset")
    needed = width * height * 4
    if len(data) < needed:
        raise ValueError("image data is smaller than width*height*4 bytes")
    surface = Surface((width, height), 65536)
    surface._load_bytes(data)
    return surface


def frombuffer(data, size, format, flipped=False):
    return frombytes(data, size, format, flipped)
