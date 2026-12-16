# pygame.display -- headless-capable display module over SDL2 (P11.06).
#
# Supported: init, quit, get_init, set_mode(size, flags=0, depth=0),
# set_caption/get_caption, get_surface, flip, update, get_driver.
#
# Headless behavior: when SDL_VIDEODRIVER is not set, this module sets it to
# "dummy" through os.putenv before SDL initializes, so headless tests work
# without a display server. When the variable is set, it is respected and SDL
# errors are reported through pygame.error. The display surface returned by
# set_mode is a real SDL window surface owned by the SDL_Window; the Surface
# wrapper marks it borrowed so display.quit() destroys the window without a
# double free. Only flags=0 and RESIZABLE are supported; fullscreen/OpenGL/
# double-buffered flags fail explicitly.

import os
import _sdl2
from ._error import error
from ._state import STATE
from .surface import Surface
from .rect import Rect

FULLSCREEN = 0x80000000
DOUBLEBUF = 0x40000000
HWSURFACE = 0x00000001
OPENGL = 0x00000002
RESIZABLE = 0x00000010
NOFRAME = 0x00000020
SCALED = 0x00000040
HIDDEN = 0x00000100

_SDL_INIT_VIDEO = 0x20


def _ensure_video_env():
    if os.getenv("SDL_VIDEODRIVER") is None:
        os.putenv("SDL_VIDEODRIVER", "dummy")


def init():
    if STATE["display_initialized"]:
        return
    _ensure_video_env()
    status = _sdl2.SDL_InitSubSystem(_SDL_INIT_VIDEO)
    if status != 0:
        text = _sdl2.SDL_GetError()
        if text == "":
            text = "SDL video initialization failed"
        raise error(text)
    STATE["display_initialized"] = True


def quit():
    surface = STATE["display_surface"]
    if surface is not None:
        surface._invalidate_borrowed()
        STATE["display_surface"] = None
    window = STATE["window"]
    if window is not None:
        _sdl2.SDL_DestroyWindow(window)
        STATE["window"] = None
    if STATE["display_initialized"]:
        _sdl2.SDL_QuitSubSystem(_SDL_INIT_VIDEO)
        STATE["display_initialized"] = False
    STATE["display_format"] = 0
    STATE["caption"] = ""
    STATE["icontitle"] = ""


def get_init():
    if not STATE["display_initialized"]:
        return False
    return _sdl2.SDL_WasInit(_SDL_INIT_VIDEO) != 0


def set_mode(size, flags=0, depth=0):
    if not isinstance(size, (tuple, list)) or len(size) != 2:
        raise TypeError("set_mode size must be a pair of integers")
    width = size[0]
    height = size[1]
    if not isinstance(width, (int, float)) or not isinstance(height, (int, float)):
        raise TypeError("set_mode size must be a pair of integers")
    width = int(width)
    height = int(height)
    if width <= 0 or height <= 0:
        raise error("display mode must have positive dimensions")
    if not isinstance(depth, int):
        raise TypeError("display depth must be an integer")
    if depth != 0 and depth != 32:
        raise error("display depth " + str(depth) + " is not supported: only 32-bit software display surfaces are available")
    if not isinstance(flags, int):
        raise TypeError("display flags must be an integer")
    if (flags & ~RESIZABLE) != 0:
        raise error("display flags " + str(flags) + " are not supported in the Scute SDL2 subset")

    if not STATE["display_initialized"]:
        init()
    previous = STATE["display_surface"]
    if previous is not None:
        previous._invalidate_borrowed()
        STATE["display_surface"] = None
    old_window = STATE["window"]
    if old_window is not None:
        _sdl2.SDL_DestroyWindow(old_window)
        STATE["window"] = None
        STATE["display_format"] = 0

    title = STATE["caption"]
    if title == "":
        title = "pygame window"
    sdl_flags = 0
    if (flags & RESIZABLE) != 0:
        sdl_flags = 0x20
    window = _sdl2.SDL_CreateWindow(title, 0x1FFF0000, 0x1FFF0000, width, height, sdl_flags)
    if window is None:
        text = _sdl2.SDL_GetError()
        if text == "":
            text = "could not create SDL window"
        raise error(text)
    handle = _sdl2.SDL_GetWindowSurface(window)
    if handle is None:
        text = _sdl2.SDL_GetError()
        _sdl2.SDL_DestroyWindow(window)
        if text == "":
            text = "could not get SDL window surface"
        raise error(text)
    info = _sdl2.sdl_surface_info(handle)
    surface = Surface((info[0], info[1]), 0, 32, _handle=handle, _owned=False, _alpha=None)
    STATE["window"] = window
    STATE["display_surface"] = surface
    STATE["display_format"] = info[10]
    return surface


def set_caption(title, icontitle=None):
    if not isinstance(title, str):
        raise TypeError("caption title must be str")
    if icontitle is None:
        icon = title
    else:
        if not isinstance(icontitle, str):
            raise TypeError("caption icontitle must be str")
        icon = icontitle
    STATE["caption"] = title
    STATE["icontitle"] = icon
    window = STATE["window"]
    if window is not None:
        _sdl2.SDL_SetWindowTitle(window, title)


def get_caption():
    return (STATE["caption"], STATE["icontitle"])


def get_surface():
    return STATE["display_surface"]


def flip():
    window = STATE["window"]
    if window is None:
        raise error("No video mode has been set")
    status = _sdl2.SDL_UpdateWindowSurface(window)
    if status != 0:
        raise error(_sdl2.SDL_GetError())


def update(rect=None):
    window = STATE["window"]
    if window is None:
        raise error("No video mode has been set")
    status = _sdl2.SDL_UpdateWindowSurface(window)
    if status != 0:
        raise error(_sdl2.SDL_GetError())


def get_driver():
    if not STATE["display_initialized"]:
        init()
    name = _sdl2.SDL_GetCurrentVideoDriver()
    if name is None:
        return ""
    return name
