# pygame.surface -- Surface type for the Scute pygame subset (P11.06).
#
# A Surface wraps a real SDL_Surface* produced by SDL2 through the _sdl2 FFI
# binding. Software surfaces are created as 32-bit RGBA (SDL_PIXELFORMAT_RGBA32)
# through SDL_CreateRGBSurfaceWithFormat. Pixel reads/writes, fills, blits and
# BMP/format conversion call real SDL2 functions; nothing is simulated.
#
# Supported: Surface((w, h), flags=0, depth=32), fill, blit (special_flags != 0
# is an explicit error), copy, convert/convert_alpha (require an initialized
# display), get_at/set_at, get_size/get_width/get_height/get_rect, get_flags,
# get_bitsize/get_bytesize/get_pitch/get_masks, get_colorkey/set_colorkey,
# get_alpha/set_alpha, get_blendmode/set_blendmode, get_clip/set_clip,
# tobytes and close().
#
# Divergences and boundaries:
# * Only 32-bit software surfaces are supported; other depth values raise
#   pygame.error explicitly.
# * Surface objects have no CPython reference-count finalizer. Owned surfaces
#   are freed by close() or at process exit; display surfaces are borrowed and
#   marked invalid by display.quit() without a double free. close() is
#   idempotent.
# * special_flags blit modes and subsurface/scroll/get_buffer are not
#   implemented and raise/attribute-error explicitly.
# * get_alpha returns None until set_alpha (or SRCALPHA creation) sets a
#   per-surface alpha; set_alpha(None) disables it.

import _sdl2
from ._error import error
from ._state import STATE
from .color import Color
from .rect import Rect

SRCALPHA = 65536
SRCCOLORKEY = 131072
RLEACCEL = 16384

BLENDMODE_NONE = 0
BLENDMODE_BLEND = 1
BLENDMODE_ADD = 2
BLENDMODE_MOD = 4
BLENDMODE_MUL = 8

BLEND_ADD = 1
BLEND_SUB = 2
BLEND_MULT = 3
BLEND_MIN = 4
BLEND_MAX = 5
BLEND_RGBA_ADD = 6
BLEND_RGBA_SUB = 7
BLEND_RGBA_MULT = 8
BLEND_RGBA_MIN = 9
BLEND_RGBA_MAX = 10
BLEND_PREMULTIPLIED = 17

SWSURFACE = 0

_PIXELFORMAT_RGBA32 = 0x16762004


def _pair(value, what):
    if isinstance(value, (tuple, list)) and len(value) == 2:
        a = value[0]
        b = value[1]
        if not isinstance(a, (int, float)) or not isinstance(b, (int, float)):
            raise TypeError(what + " coordinates must be numbers")
        return (int(a), int(b))
    raise TypeError(what + " must be a pair of numbers")


def _coordinate(value, what):
    if not isinstance(value, (int, float)):
        raise TypeError(what + " must be a number")
    return int(value)


class Surface:
    def __init__(self, size, flags=0, depth=32, _handle=None, _owned=True, _alpha=None):
        width, height = _pair(size, "Surface size")
        if width <= 0 or height <= 0:
            raise error("Surface size must be positive")
        if not isinstance(depth, int):
            raise TypeError("Surface depth must be an integer")
        if depth != 0 and depth != 32:
            raise error("Surface depth " + str(depth) + " is not supported: only 32-bit software surfaces are available")
        if not isinstance(flags, int):
            raise TypeError("Surface flags must be an integer")
        self._w = width
        self._h = height
        self._flags = flags
        self._depth = 32
        self._owned = _owned
        self._alive = True
        self._alpha = _alpha
        if _handle is not None:
            self._ptr = _handle
            if self._alpha is None and (flags & SRCALPHA) != 0:
                self._alpha = 255
            return
        handle = _sdl2.sdl_create_surface(width, height, 0, _PIXELFORMAT_RGBA32)
        if handle is None:
            text = _sdl2.SDL_GetError()
            if text == "":
                text = "could not create SDL surface"
            raise error(text)
        self._ptr = handle
        if self._alpha is None and (flags & SRCALPHA) != 0:
            self._alpha = 255
        if (flags & SRCALPHA) != 0:
            _sdl2.SDL_SetSurfaceBlendMode(self._ptr, BLENDMODE_BLEND)

    def _check(self):
        if not self._alive or self._ptr is None:
            raise error("Surface is closed or its display was quit")

    def _info(self):
        self._check()
        return _sdl2.sdl_surface_info(self._ptr)

    def close(self):
        if not self._alive:
            return
        if self._owned and self._ptr is not None:
            _sdl2.SDL_FreeSurface(self._ptr)
        self._alive = False
        self._ptr = None

    def _invalidate_borrowed(self):
        self._alive = False
        self._ptr = None

    def fill(self, color, rect=None):
        self._check()
        c = Color(color)
        if rect is None:
            info = self._info()
            area = Rect(0, 0, info[0], info[1])
        else:
            area = Rect(rect)
        clip = self.get_clip()
        bounds = Rect(0, 0, self._w, self._h).intersect(clip)
        dirty = area.intersect(bounds)
        if dirty.width <= 0 or dirty.height <= 0:
            return Rect(0, 0, 0, 0)
        mapped = _sdl2.sdl_surface_map_rgba(self._ptr, c.r, c.g, c.b, c.a)
        status = _sdl2.SDL_FillRect(self._ptr, (dirty.x, dirty.y, dirty.width, dirty.height), mapped)
        if status != 0:
            raise error(_sdl2.SDL_GetError())
        return dirty

    def blit(self, source, dest, area=None, special_flags=0):
        self._check()
        if not isinstance(source, Surface):
            raise TypeError("blit source must be a Surface")
        source._check()
        if special_flags != 0:
            raise error("blit special_flags are not supported in the Scute SDL2 subset")
        if isinstance(dest, Rect):
            dx = dest.x
            dy = dest.y
        else:
            pos = _pair(dest, "blit destination")
            dx = pos[0]
            dy = pos[1]
        sw = source._w
        sh = source._h
        if area is None:
            ax = 0
            ay = 0
            aw = sw
            ah = sh
        else:
            ar = Rect(area)
            left = ar.x
            if left < 0:
                left = 0
            top = ar.y
            if top < 0:
                top = 0
            right = ar.x + ar.width
            if right > sw:
                right = sw
            bottom = ar.y + ar.height
            if bottom > sh:
                bottom = sh
            ax = left
            ay = top
            aw = right - left
            ah = bottom - top
        if aw <= 0 or ah <= 0:
            return Rect(0, 0, 0, 0)
        result = _sdl2.SDL_BlitSurface(
            source._ptr,
            (ax, ay, aw, ah),
            self._ptr,
            (dx, dy, aw, ah),
        )
        status = result[0]
        updated = result[1]
        if status != 0:
            raise error(_sdl2.SDL_GetError())
        if updated[2] <= 0 or updated[3] <= 0:
            return Rect(0, 0, 0, 0)
        return Rect(updated)

    def copy(self):
        self._check()
        info = self._info()
        handle = _sdl2.SDL_ConvertSurfaceFormat(self._ptr, info[10], 0)
        if handle is None:
            text = _sdl2.SDL_GetError()
            if text == "":
                text = "could not copy surface"
            raise error(text)
        result = Surface((self._w, self._h), self._flags, 32, _handle=handle, _owned=True, _alpha=self._alpha)
        key = self.get_colorkey()
        if key is not None:
            result.set_colorkey(key)
        mode = self.get_blendmode()
        if mode != 0:
            result.set_blendmode(mode)
        if self._alpha is not None:
            _sdl2.SDL_SetSurfaceAlphaMod(result._ptr, self._alpha)
        return result

    def convert(self):
        self._check()
        target = STATE["display_format"]
        if target == 0:
            raise error("No video mode has been set")
        handle = _sdl2.SDL_ConvertSurfaceFormat(self._ptr, target, 0)
        if handle is None:
            text = _sdl2.SDL_GetError()
            if text == "":
                text = "could not convert surface"
            raise error(text)
        result = Surface((self._w, self._h), 0, 32, _handle=handle, _owned=True, _alpha=self._alpha)
        return result

    def convert_alpha(self):
        self._check()
        if STATE["display_format"] == 0:
            raise error("No video mode has been set")
        handle = _sdl2.SDL_ConvertSurfaceFormat(self._ptr, _PIXELFORMAT_RGBA32, 0)
        if handle is None:
            text = _sdl2.SDL_GetError()
            if text == "":
                text = "could not convert surface"
            raise error(text)
        alpha = self._alpha
        if alpha is None:
            alpha = 255
        result = Surface((self._w, self._h), SRCALPHA, 32, _handle=handle, _owned=True, _alpha=alpha)
        _sdl2.SDL_SetSurfaceBlendMode(result._ptr, BLENDMODE_BLEND)
        return result

    def get_at(self, pos):
        self._check()
        x, y = _pair(pos, "get_at position")
        rgba = _sdl2.sdl_surface_get_rgba(self._ptr, x, y)
        return Color(rgba)

    def set_at(self, pos, color):
        self._check()
        x, y = _pair(pos, "set_at position")
        c = Color(color)
        _sdl2.sdl_surface_set_rgba(self._ptr, x, y, c.r, c.g, c.b, c.a)

    def get_size(self):
        info = self._info()
        return (info[0], info[1])

    def get_width(self):
        return self.get_size()[0]

    def get_height(self):
        return self.get_size()[1]

    def get_rect(self, **kwargs):
        size = self.get_size()
        r = Rect(0, 0, size[0], size[1])
        for name in kwargs:
            setattr(r, name, kwargs[name])
        return r

    def get_flags(self):
        info = self._info()
        return info[5] | self._flags

    def get_bitsize(self):
        return self._info()[3]

    def get_bytesize(self):
        return self._info()[4]

    def get_pitch(self):
        return self._info()[2]

    def get_masks(self):
        info = self._info()
        return (info[6], info[7], info[8], info[9])

    def get_colorkey(self):
        self._check()
        result = _sdl2.SDL_GetColorKey(self._ptr)
        if result[0] != 0:
            return None
        return Color(_sdl2.sdl_surface_decode_pixel(self._ptr, result[1]))

    def set_colorkey(self, color, flags=0):
        self._check()
        if color is None:
            status = _sdl2.SDL_SetColorKey(self._ptr, 0, 0)
            if status != 0:
                raise error(_sdl2.SDL_GetError())
            return
        c = Color(color)
        key = _sdl2.sdl_surface_map_rgba(self._ptr, c.r, c.g, c.b, 255)
        status = _sdl2.SDL_SetColorKey(self._ptr, 1, key)
        if status != 0:
            raise error(_sdl2.SDL_GetError())

    def get_alpha(self):
        self._check()
        if self._alpha is None:
            return None
        return self._alpha

    def set_alpha(self, value):
        self._check()
        if value is None:
            status = _sdl2.SDL_SetSurfaceAlphaMod(self._ptr, 255)
            if status != 0:
                raise error(_sdl2.SDL_GetError())
            self._alpha = None
            return
        if not isinstance(value, (int, float)):
            raise TypeError("alpha must be an integer or None")
        alpha = int(value)
        if alpha < 0 or alpha > 255:
            raise ValueError("alpha must be in range 0..255")
        status = _sdl2.SDL_SetSurfaceAlphaMod(self._ptr, alpha)
        if status != 0:
            raise error(_sdl2.SDL_GetError())
        self._alpha = alpha
        mode = _sdl2.SDL_GetSurfaceBlendMode(self._ptr)[1]
        if mode == BLENDMODE_NONE:
            _sdl2.SDL_SetSurfaceBlendMode(self._ptr, BLENDMODE_BLEND)

    def get_blendmode(self):
        self._check()
        result = _sdl2.SDL_GetSurfaceBlendMode(self._ptr)
        if result[0] != 0:
            raise error(_sdl2.SDL_GetError())
        return result[1]

    def set_blendmode(self, mode):
        self._check()
        if not isinstance(mode, int):
            raise TypeError("blend mode must be an integer")
        if mode != BLENDMODE_NONE and mode != BLENDMODE_BLEND and mode != BLENDMODE_ADD and mode != BLENDMODE_MOD and mode != BLENDMODE_MUL:
            raise ValueError("unsupported blend mode")
        status = _sdl2.SDL_SetSurfaceBlendMode(self._ptr, mode)
        if status != 0:
            raise error(_sdl2.SDL_GetError())

    def get_clip(self):
        self._check()
        result = _sdl2.SDL_GetClipRect(self._ptr)
        return Rect(result[1])

    def set_clip(self, rect):
        self._check()
        if rect is None:
            _sdl2.SDL_SetClipRect(self._ptr, None)
            return
        r = Rect(rect)
        _sdl2.SDL_SetClipRect(self._ptr, (r.x, r.y, r.width, r.height))

    def tobytes(self):
        self._check()
        return _sdl2.sdl_surface_tobytes(self._ptr)

    def _load_bytes(self, data):
        self._check()
        _sdl2.sdl_surface_frombytes(self._ptr, data)

    def __repr__(self):
        if not self._alive:
            return "<Surface(closed)>"
        return "<Surface(" + str(self._w) + "x" + str(self._h) + "x32)>"

    def __str__(self):
        return self.__repr__()
