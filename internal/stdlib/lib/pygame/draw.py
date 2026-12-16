# pygame.draw -- shape drawing for the Scute pygame subset (P11.06).
#
# Supported: rect, line, lines, circle, ellipse and polygon, with pygame's
# width semantics (0 fills; width > 0 draws an inside outline of that
# thickness). Every pixel is written through _sdl2.sdl_surface_set_rgba
# (SDL_MapRGBA + the surface's real pixel buffer), clipped to the surface bounds
# and its current SDL clip rectangle. Filled rects use SDL_FillRect through
# Surface.fill. Anti-aliased variants (aaline/aacircle) are absent and fail as
# AttributeError.
#
# Divergences: thick lines use a square brush around the Bresenham centreline
# (not bit-identical to pygame's thick-line rasteriser on every slope);
# ellipse/circle boundary pixels follow an exact pixel-centre distance test,
# which can differ by one pixel at some radii; polygon fill uses even-odd
# pixel-centre sampling. Tests should probe stable interior/edge points rather
# than every boundary pixel.

import _sdl2
from .surface import Surface
from .color import Color
from .rect import Rect


def _check_surface(surface):
    if not isinstance(surface, Surface):
        raise TypeError("draw functions require a pygame.Surface")
    surface._check()


def _int_arg(value, what):
    if not isinstance(value, (int, float)):
        raise TypeError(what + " must be a number")
    return int(value)


def _point(value, what):
    if not isinstance(value, (tuple, list)) or len(value) != 2:
        raise TypeError(what + " must be a pair of coordinates")
    if not isinstance(value[0], (int, float)) or not isinstance(value[1], (int, float)):
        raise TypeError(what + " must be a pair of coordinates")
    return (int(value[0]), int(value[1]))


def _state(surface):
    size = surface.get_size()
    clip = surface.get_clip()
    left = 0
    if clip.x > left:
        left = clip.x
    top = 0
    if clip.y > top:
        top = clip.y
    right = size[0]
    if clip.x + clip.width < right:
        right = clip.x + clip.width
    bottom = size[1]
    if clip.y + clip.height < bottom:
        bottom = clip.y + clip.height
    # [clip_left, clip_top, clip_right, clip_bottom, minx, miny, maxx, maxy, drawn]
    return [left, top, right, bottom, 0, 0, -1, -1, 0]


def _put(ptr, state, x, y, r, g, b, a):
    if x < state[0] or x >= state[2]:
        return
    if y < state[1] or y >= state[3]:
        return
    _sdl2.sdl_surface_set_rgba(ptr, x, y, r, g, b, a)
    if state[8] == 0:
        state[4] = x
        state[5] = y
        state[6] = x
        state[7] = y
        state[8] = 1
        return
    if x < state[4]:
        state[4] = x
    if y < state[5]:
        state[5] = y
    if x > state[6]:
        state[6] = x
    if y > state[7]:
        state[7] = y


def _result(state):
    if state[8] == 0:
        return Rect(0, 0, 0, 0)
    return Rect(state[4], state[5], state[6] - state[4] + 1, state[7] - state[5] + 1)



def _draw_line_points(ptr, state, x1, y1, x2, y2, width, r, g, b, a):
    dx = abs(x2 - x1)
    dy = -abs(y2 - y1)
    sx = 1
    if x1 >= x2:
        sx = -1
    sy = 1
    if y1 >= y2:
        sy = -1
    err = dx + dy
    while True:
        if width <= 1:
            _put(ptr, state, x1, y1, r, g, b, a)
        else:
            half = width // 2
            left = x1 - half
            top = y1 - half
            for by in range(top, top + width):
                for bx in range(left, left + width):
                    _put(ptr, state, bx, by, r, g, b, a)
        if x1 == x2 and y1 == y2:
            return
        e2 = 2 * err
        if e2 >= dy:
            err = err + dy
            x1 = x1 + sx
        if e2 <= dx:
            err = err + dx
            y1 = y1 + sy


def rect(surface, color, rect_arg, width=0):
    _check_surface(surface)
    c = Color(color)
    target = Rect(rect_arg)
    thickness = _int_arg(width, "rect width")
    if thickness <= 0:
        return surface.fill(c, target)
    state = _state(surface)
    ptr = surface._ptr
    left = target.x
    if left < state[0]:
        left = state[0]
    top = target.y
    if top < state[1]:
        top = state[1]
    right = target.x + target.width
    if right > state[2]:
        right = state[2]
    bottom = target.y + target.height
    if bottom > state[3]:
        bottom = state[3]
    inner_left = target.x + thickness
    inner_top = target.y + thickness
    inner_right = target.x + target.width - thickness
    inner_bottom = target.y + target.height - thickness
    for y in range(top, bottom):
        for x in range(left, right):
            if x < inner_left or x >= inner_right or y < inner_top or y >= inner_bottom:
                _put(ptr, state, x, y, c.r, c.g, c.b, c.a)
    return _result(state)


def line(surface, color, start_pos, end_pos, width=1):
    _check_surface(surface)
    c = Color(color)
    start = _point(start_pos, "line start_pos")
    end = _point(end_pos, "line end_pos")
    thickness = _int_arg(width, "line width")
    if thickness < 1:
        thickness = 1
    state = _state(surface)
    _draw_line_points(surface._ptr, state, start[0], start[1], end[0], end[1], thickness, c.r, c.g, c.b, c.a)
    return _result(state)


def lines(surface, color, closed, points, width=1):
    _check_surface(surface)
    c = Color(color)
    if not isinstance(points, (tuple, list)):
        raise TypeError("lines points must be a sequence of coordinates")
    parsed = []
    for item in points:
        parsed.append(_point(item, "lines point"))
    if len(parsed) < 2:
        return Rect(0, 0, 0, 0)
    thickness = _int_arg(width, "lines width")
    if thickness < 1:
        thickness = 1
    state = _state(surface)
    ptr = surface._ptr
    index = 0
    while index + 1 < len(parsed):
        first = parsed[index]
        second = parsed[index + 1]
        _draw_line_points(ptr, state, first[0], first[1], second[0], second[1], thickness, c.r, c.g, c.b, c.a)
        index = index + 1
    if closed:
        first = parsed[len(parsed) - 1]
        second = parsed[0]
        _draw_line_points(ptr, state, first[0], first[1], second[0], second[1], thickness, c.r, c.g, c.b, c.a)
    return _result(state)


def circle(surface, color, center, radius, width=0):
    _check_surface(surface)
    c = Color(color)
    point = _point(center, "circle center")
    r = _int_arg(radius, "circle radius")
    thickness = _int_arg(width, "circle width")
    if r < 0:
        return Rect(0, 0, 0, 0)
    state = _state(surface)
    ptr = surface._ptr
    cx = point[0]
    cy = point[1]
    left = cx - r
    if left < state[0]:
        left = state[0]
    right = cx + r + 1
    if right > state[2]:
        right = state[2]
    top = cy - r
    if top < state[1]:
        top = state[1]
    bottom = cy + r + 1
    if bottom > state[3]:
        bottom = state[3]
    outer2 = r * r
    inner = r - thickness
    inner2 = -1
    if thickness > 0 and inner > 0:
        inner2 = inner * inner
    for y in range(top, bottom):
        dy = y - cy
        for x in range(left, right):
            dx = x - cx
            dist2 = dx * dx + dy * dy
            if dist2 > outer2:
                continue
            if thickness > 0 and inner2 >= 0 and dist2 <= inner2:
                continue
            _put(ptr, state, x, y, c.r, c.g, c.b, c.a)
    return _result(state)


def ellipse(surface, color, rect_arg, width=0):
    _check_surface(surface)
    c = Color(color)
    target = Rect(rect_arg)
    thickness = _int_arg(width, "ellipse width")
    if target.width <= 0 or target.height <= 0:
        return Rect(0, 0, 0, 0)
    state = _state(surface)
    ptr = surface._ptr
    rx = target.width / 2.0
    ry = target.height / 2.0
    cx = target.x + rx
    cy = target.y + ry
    left = target.x
    if left < state[0]:
        left = state[0]
    right = target.x + target.width
    if right > state[2]:
        right = state[2]
    top = target.y
    if top < state[1]:
        top = state[1]
    bottom = target.y + target.height
    if bottom > state[3]:
        bottom = state[3]
    irx = rx - thickness
    iry = ry - thickness
    has_inner = False
    if thickness > 0 and irx > 0.0 and iry > 0.0:
        has_inner = True
    for y in range(top, bottom):
        py = y + 0.5
        dy = (py - cy) / ry
        for x in range(left, right):
            px = x + 0.5
            dx = (px - cx) / rx
            value = dx * dx + dy * dy
            if value > 1.0:
                continue
            if has_inner:
                idx = (px - cx) / irx
                idy = (py - cy) / iry
                if idx * idx + idy * idy < 1.0:
                    continue
            _put(ptr, state, x, y, c.r, c.g, c.b, c.a)
    return _result(state)


def _inside_polygon(px, py, pts):
    inside = False
    count = len(pts)
    j = count - 1
    for i in range(count):
        xi = pts[i][0]
        yi = pts[i][1]
        xj = pts[j][0]
        yj = pts[j][1]
        crosses = False
        if (yi > py) != (yj > py):
            crosses = True
        if crosses:
            xinters = (xj - xi) * (py - yi) / (yj - yi) + xi
            if px < xinters:
                if inside:
                    inside = False
                else:
                    inside = True
        j = i
    return inside


def polygon(surface, color, points, width=0):
    _check_surface(surface)
    c = Color(color)
    if not isinstance(points, (tuple, list)):
        raise TypeError("polygon points must be a sequence of coordinates")
    parsed = []
    for item in points:
        parsed.append(_point(item, "polygon point"))
    if len(parsed) < 3:
        raise ValueError("polygon requires at least 3 points")
    thickness = _int_arg(width, "polygon width")
    state = _state(surface)
    ptr = surface._ptr
    if thickness > 0:
        index = 0
        while index < len(parsed):
            first = parsed[index]
            second = parsed[(index + 1) % len(parsed)]
            _draw_line_points(ptr, state, first[0], first[1], second[0], second[1], thickness, c.r, c.g, c.b, c.a)
            index = index + 1
        return _result(state)
    minx = parsed[0][0]
    maxx = parsed[0][0]
    miny = parsed[0][1]
    maxy = parsed[0][1]
    for item in parsed:
        if item[0] < minx:
            minx = item[0]
        if item[0] > maxx:
            maxx = item[0]
        if item[1] < miny:
            miny = item[1]
        if item[1] > maxy:
            maxy = item[1]
    if minx < state[0]:
        minx = state[0]
    if maxx >= state[2]:
        maxx = state[2] - 1
    if miny < state[1]:
        miny = state[1]
    if maxy >= state[3]:
        maxy = state[3] - 1
    for y in range(miny, maxy + 1):
        py = y + 0.5
        for x in range(minx, maxx + 1):
            px = x + 0.5
            if _inside_polygon(px, py, parsed):
                _put(ptr, state, x, y, c.r, c.g, c.b, c.a)
    return _result(state)
