# pygame -- Scute-native pygame compatibility subset over SDL2 (P11.06).
#
# This is a Scute-native compatibility package backed by the _sdl2 native FFI
# binding (SDL2). It is not upstream pygame and cannot load upstream pygame's
# CPython extension modules. Supported core: init/quit/get_init/error,
# version, Rect, Color, Surface, display (headless dummy driver by default),
# event, time, draw, BMP-only image, key/mouse constants. pygame.font and
# pygame.mixer fail explicitly on import naming the missing SDL2 satellite
# libraries (SDL2_ttf / SDL2_mixer); other upstream modules (sprite, transform,
# mask, ...) are absent and yield the compiler's explicit missing-module
# diagnostic. See docs/STDLIB.md for the documented subset and divergences.

import os

try:
    import _sdl2
except ImportError as exc:
    raise ImportError(
        "pygame requires the SDL2 shared library through the native _sdl2 binding: " + str(exc)
    )

from ._error import error
from ._state import STATE
from . import version
from .version import ver, vernum
from .color import Color
from .rect import Rect
from .surface import Surface, SRCALPHA, SRCCOLORKEY, RLEACCEL, SWSURFACE
from .surface import BLENDMODE_NONE, BLENDMODE_BLEND, BLENDMODE_ADD, BLENDMODE_MOD, BLENDMODE_MUL
from .surface import (
    BLEND_ADD, BLEND_SUB, BLEND_MULT, BLEND_MIN, BLEND_MAX,
    BLEND_RGBA_ADD, BLEND_RGBA_SUB, BLEND_RGBA_MULT, BLEND_RGBA_MIN, BLEND_RGBA_MAX,
    BLEND_PREMULTIPLIED,
)
from . import display, event, time, draw, image, key, mouse, rect, color, surface
from .event import Event
from .event import (
    QUIT,
    APP_TERMINATING,
    APP_LOWMEMORY,
    APP_WILLENTERBACKGROUND,
    APP_DIDENTERBACKGROUND,
    APP_WILLENTERFOREGROUND,
    APP_DIDENTERFOREGROUND,
    WINDOWEVENT,
    KEYDOWN,
    KEYUP,
    TEXTEDITING,
    TEXTINPUT,
    KEYMAPCHANGED,
    MOUSEMOTION,
    MOUSEBUTTONDOWN,
    MOUSEBUTTONUP,
    MOUSEWHEEL,
    USEREVENT,
    NUMEVENTS,
    WINDOWEVENT_SHOWN,
    WINDOWEVENT_HIDDEN,
    WINDOWEVENT_EXPOSED,
    WINDOWEVENT_MOVED,
    WINDOWEVENT_RESIZED,
    WINDOWEVENT_SIZE_CHANGED,
    WINDOWEVENT_MINIMIZED,
    WINDOWEVENT_MAXIMIZED,
    WINDOWEVENT_RESTORED,
    WINDOWEVENT_ENTER,
    WINDOWEVENT_LEAVE,
    WINDOWEVENT_FOCUS_GAINED,
    WINDOWEVENT_FOCUS_LOST,
    WINDOWEVENT_CLOSE,
)
from .display import (
    FULLSCREEN,
    DOUBLEBUF,
    HWSURFACE,
    OPENGL,
    RESIZABLE,
    NOFRAME,
    SCALED,
    HIDDEN,
)
from .key import (
    K_ESCAPE, K_RETURN, K_BACKSPACE, K_TAB, K_SPACE, K_DELETE,
    K_0, K_1, K_2, K_3, K_4, K_5, K_6, K_7, K_8, K_9,
    K_a, K_b, K_c, K_d, K_e, K_f, K_g, K_h, K_i, K_j, K_k, K_l, K_m,
    K_n, K_o, K_p, K_q, K_r, K_s, K_t, K_u, K_v, K_w, K_x, K_y, K_z,
    K_UP, K_DOWN, K_LEFT, K_RIGHT,
    K_F1, K_F2, K_F3, K_F4, K_F5, K_F6, K_F7, K_F8, K_F9, K_F10, K_F11, K_F12,
    K_INSERT, K_HOME, K_PAGEUP, K_END, K_PAGEDOWN, K_CAPSLOCK, K_KP_ENTER,
    K_LCTRL, K_LSHIFT, K_LALT, K_RCTRL, K_RSHIFT, K_RALT,
    KMOD_NONE, KMOD_LSHIFT, KMOD_RSHIFT, KMOD_SHIFT,
    KMOD_LCTRL, KMOD_RCTRL, KMOD_CTRL,
    KMOD_LALT, KMOD_RALT, KMOD_ALT,
    KMOD_LGUI, KMOD_RGUI, KMOD_GUI, KMOD_NUM, KMOD_CAPS, KMOD_MODE, KMOD_SCROLL,
    KSCAN_A, KSCAN_RETURN, KSCAN_ESCAPE, KSCAN_SPACE, KSCAN_F1,
    KSCAN_RIGHT, KSCAN_LEFT, KSCAN_DOWN, KSCAN_UP,
    KSCAN_LCTRL, KSCAN_LSHIFT, KSCAN_LALT, KSCAN_RCTRL, KSCAN_RSHIFT, KSCAN_RALT,
)
from .mouse import (
    BUTTON_LEFT, BUTTON_MIDDLE, BUTTON_RIGHT, BUTTON_WHEELUP, BUTTON_WHEELDOWN,
    BUTTON_X1, BUTTON_X2,
)

_SDL_INIT_VIDEO = 0x20
_SDL_INIT_TIMER = 0x1


def init():
    if STATE["initialized"]:
        return (1, 0)
    if os.getenv("SDL_VIDEODRIVER") is None:
        os.putenv("SDL_VIDEODRIVER", "dummy")
    if not STATE["sdl_initialized"]:
        status = _sdl2.SDL_Init(_SDL_INIT_VIDEO | _SDL_INIT_TIMER)
        if status != 0:
            text = _sdl2.SDL_GetError()
            if text == "":
                text = "SDL initialization failed"
            raise error(text)
        STATE["sdl_initialized"] = True
    STATE["display_initialized"] = True
    STATE["initialized"] = True
    return (1, 0)


def quit():
    display.quit()
    if STATE["sdl_initialized"]:
        _sdl2.SDL_Quit()
        STATE["sdl_initialized"] = False
    STATE["display_initialized"] = False
    STATE["initialized"] = False


def get_init():
    return STATE["initialized"]
