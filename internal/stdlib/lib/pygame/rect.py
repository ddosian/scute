# pygame.rect -- Rect type for the Scute pygame subset (P11.06).
#
# Supported constructors: Rect(), Rect(x, y, w, h), Rect((x, y), (w, h)),
# Rect((x, y, w, h)), Rect(other_rect). Attributes x/y/width/height and the
# common pygame edge, corner, center, mid-* and size properties are readable and
# writable. Indexing, len, iteration, equality, repr/str, copy, move/move_ip,
# inflate/inflate_ip, clamp/clamp_ip, union/union_ip, unionall/unionall_ip,
# intersect/intersect_ip, colliderect and collidepoint are implemented.
#
# Divergences: width/height and derived properties use truncating half
# division like pygame's C integer division; no hash is defined; a zero-size
# Rect never collides with another Rect or point.

def _int_value(value):
    if isinstance(value, bool):
        return int(value)
    if isinstance(value, (int, float)):
        return int(value)
    raise TypeError("Rect arguments must be numbers")


def _div2(value):
    if value >= 0:
        return value // 2
    return -((-value) // 2)


def _pair(value):
    if isinstance(value, (tuple, list)) and len(value) == 2:
        return (_int_value(value[0]), _int_value(value[1]))
    raise TypeError("expected a pair of numbers")


def _from_value(value):
    if isinstance(value, Rect):
        return Rect(value.x, value.y, value.width, value.height)
    if isinstance(value, (tuple, list)):
        length = len(value)
        if length == 4:
            return Rect(
                _int_value(value[0]),
                _int_value(value[1]),
                _int_value(value[2]),
                _int_value(value[3]),
            )
        if length == 2:
            first = _pair(value[0])
            second = _pair(value[1])
            return Rect(first[0], first[1], second[0], second[1])
        raise TypeError("expected a 4-item rectangle or two pairs")
    raise TypeError("expected a Rect or a sequence")


class Rect:
    def __init__(self, *args):
        if len(args) == 0:
            self.x = 0
            self.y = 0
            self.width = 0
            self.height = 0
            return
        if len(args) == 1:
            other = _from_value(args[0])
            self.x = other.x
            self.y = other.y
            self.width = other.width
            self.height = other.height
            return
        if len(args) == 2:
            first = _pair(args[0])
            second = _pair(args[1])
            self.x = first[0]
            self.y = first[1]
            self.width = second[0]
            self.height = second[1]
            return
        if len(args) == 4:
            self.x = _int_value(args[0])
            self.y = _int_value(args[1])
            self.width = _int_value(args[2])
            self.height = _int_value(args[3])
            return
        raise TypeError("invalid number of arguments for Rect")

    @property
    def w(self):
        return self.width

    @w.setter
    def w(self, value):
        self.width = _int_value(value)

    @property
    def h(self):
        return self.height

    @h.setter
    def h(self, value):
        self.height = _int_value(value)

    @property
    def left(self):
        return self.x

    @left.setter
    def left(self, value):
        self.x = _int_value(value)

    @property
    def top(self):
        return self.y

    @top.setter
    def top(self, value):
        self.y = _int_value(value)

    @property
    def right(self):
        return self.x + self.width

    @right.setter
    def right(self, value):
        self.x = _int_value(value) - self.width

    @property
    def bottom(self):
        return self.y + self.height

    @bottom.setter
    def bottom(self, value):
        self.y = _int_value(value) - self.height

    @property
    def centerx(self):
        return self.x + _div2(self.width)

    @centerx.setter
    def centerx(self, value):
        self.x = _int_value(value) - _div2(self.width)

    @property
    def centery(self):
        return self.y + _div2(self.height)

    @centery.setter
    def centery(self, value):
        self.y = _int_value(value) - _div2(self.height)

    @property
    def center(self):
        return (self.centerx, self.centery)

    @center.setter
    def center(self, value):
        pair = _pair(value)
        self.x = pair[0] - _div2(self.width)
        self.y = pair[1] - _div2(self.height)

    @property
    def topleft(self):
        return (self.x, self.y)

    @topleft.setter
    def topleft(self, value):
        pair = _pair(value)
        self.x = pair[0]
        self.y = pair[1]

    @property
    def topright(self):
        return (self.x + self.width, self.y)

    @topright.setter
    def topright(self, value):
        pair = _pair(value)
        self.x = pair[0] - self.width
        self.y = pair[1]

    @property
    def bottomleft(self):
        return (self.x, self.y + self.height)

    @bottomleft.setter
    def bottomleft(self, value):
        pair = _pair(value)
        self.x = pair[0]
        self.y = pair[1] - self.height

    @property
    def bottomright(self):
        return (self.x + self.width, self.y + self.height)

    @bottomright.setter
    def bottomright(self, value):
        pair = _pair(value)
        self.x = pair[0] - self.width
        self.y = pair[1] - self.height

    @property
    def midtop(self):
        return (self.centerx, self.y)

    @midtop.setter
    def midtop(self, value):
        pair = _pair(value)
        self.x = pair[0] - _div2(self.width)
        self.y = pair[1]

    @property
    def midbottom(self):
        return (self.centerx, self.y + self.height)

    @midbottom.setter
    def midbottom(self, value):
        pair = _pair(value)
        self.x = pair[0] - _div2(self.width)
        self.y = pair[1] - self.height

    @property
    def midleft(self):
        return (self.x, self.centery)

    @midleft.setter
    def midleft(self, value):
        pair = _pair(value)
        self.x = pair[0]
        self.y = pair[1] - _div2(self.height)

    @property
    def midright(self):
        return (self.x + self.width, self.centery)

    @midright.setter
    def midright(self, value):
        pair = _pair(value)
        self.x = pair[0] - self.width
        self.y = pair[1] - _div2(self.height)

    @property
    def size(self):
        return (self.width, self.height)

    @size.setter
    def size(self, value):
        pair = _pair(value)
        self.width = pair[0]
        self.height = pair[1]

    def copy(self):
        return Rect(self.x, self.y, self.width, self.height)

    def move(self, x, y):
        return Rect(self.x + _int_value(x), self.y + _int_value(y), self.width, self.height)

    def move_ip(self, x, y):
        self.x = self.x + _int_value(x)
        self.y = self.y + _int_value(y)

    def inflate(self, x, y):
        dx = _int_value(x)
        dy = _int_value(y)
        return Rect(
            self.x - _div2(dx),
            self.y - _div2(dy),
            self.width + dx,
            self.height + dy,
        )

    def inflate_ip(self, x, y):
        dx = _int_value(x)
        dy = _int_value(y)
        self.x = self.x - _div2(dx)
        self.y = self.y - _div2(dy)
        self.width = self.width + dx
        self.height = self.height + dy

    def clamp(self, other):
        target = Rect(other)
        result = self.copy()
        if self.width >= target.width:
            result.x = target.x + _div2(target.width - self.width)
        else:
            if result.x < target.x:
                result.x = target.x
            limit = target.x + target.width - result.width
            if result.x > limit:
                result.x = limit
        if self.height >= target.height:
            result.y = target.y + _div2(target.height - self.height)
        else:
            if result.y < target.y:
                result.y = target.y
            limit = target.y + target.height - result.height
            if result.y > limit:
                result.y = limit
        return result

    def clamp_ip(self, other):
        target = Rect(other)
        if self.width >= target.width:
            self.x = target.x + _div2(target.width - self.width)
        else:
            if self.x < target.x:
                self.x = target.x
            limit = target.x + target.width - self.width
            if self.x > limit:
                self.x = limit
        if self.height >= target.height:
            self.y = target.y + _div2(target.height - self.height)
        else:
            if self.y < target.y:
                self.y = target.y
            limit = target.y + target.height - self.height
            if self.y > limit:
                self.y = limit

    def union(self, other):
        target = Rect(other)
        left = self.x
        if target.x < left:
            left = target.x
        top = self.y
        if target.y < top:
            top = target.y
        right = self.x + self.width
        target_right = target.x + target.width
        if target_right > right:
            right = target_right
        bottom = self.y + self.height
        target_bottom = target.y + target.height
        if target_bottom > bottom:
            bottom = target_bottom
        return Rect(left, top, right - left, bottom - top)

    def union_ip(self, other):
        combined = self.union(other)
        self.x = combined.x
        self.y = combined.y
        self.width = combined.width
        self.height = combined.height

    def unionall(self, rects):
        first = True
        left = 0
        top = 0
        right = 0
        bottom = 0
        for item in rects:
            current = Rect(item)
            if first:
                left = current.x
                top = current.y
                right = current.x + current.width
                bottom = current.y + current.height
                first = False
            else:
                if current.x < left:
                    left = current.x
                if current.y < top:
                    top = current.y
                current_right = current.x + current.width
                if current_right > right:
                    right = current_right
                current_bottom = current.y + current.height
                if current_bottom > bottom:
                    bottom = current_bottom
        if first:
            return Rect(self.x, self.y, self.width, self.height)
        return Rect(left, top, right - left, bottom - top)

    def unionall_ip(self, rects):
        combined = self.unionall(rects)
        self.x = combined.x
        self.y = combined.y
        self.width = combined.width
        self.height = combined.height

    def intersect(self, other):
        target = Rect(other)
        left = self.x
        if target.x > left:
            left = target.x
        top = self.y
        if target.y > top:
            top = target.y
        right = self.x + self.width
        target_right = target.x + target.width
        if target_right < right:
            right = target_right
        bottom = self.y + self.height
        target_bottom = target.y + target.height
        if target_bottom < bottom:
            bottom = target_bottom
        if right <= left or bottom <= top:
            return Rect(0, 0, 0, 0)
        return Rect(left, top, right - left, bottom - top)

    def intersect_ip(self, other):
        combined = self.intersect(other)
        self.x = combined.x
        self.y = combined.y
        self.width = combined.width
        self.height = combined.height

    def colliderect(self, other):
        target = Rect(other)
        if self.width <= 0 or self.height <= 0:
            return False
        if target.width <= 0 or target.height <= 0:
            return False
        if self.x + self.width <= target.x:
            return False
        if target.x + target.width <= self.x:
            return False
        if self.y + self.height <= target.y:
            return False
        if target.y + target.height <= self.y:
            return False
        return True

    def collidepoint(self, *args):
        if len(args) == 1:
            point = _pair(args[0])
            px = point[0]
            py = point[1]
        elif len(args) == 2:
            px = _int_value(args[0])
            py = _int_value(args[1])
        else:
            raise TypeError("collidepoint expects a point pair or x, y")
        if self.width <= 0 or self.height <= 0:
            return False
        return self.x <= px < self.x + self.width and self.y <= py < self.y + self.height

    def contains(self, other):
        target = Rect(other)
        return (
            target.x >= self.x
            and target.y >= self.y
            and target.x + target.width <= self.x + self.width
            and target.y + target.height <= self.y + self.height
        )

    def __len__(self):
        return 4

    def __getitem__(self, index):
        if not isinstance(index, int):
            raise TypeError("Rect indices must be integers")
        position = index
        if position < 0:
            position = position + 4
        if position < 0 or position >= 4:
            raise IndexError("Rect index out of range")
        if position == 0:
            return self.x
        if position == 1:
            return self.y
        if position == 2:
            return self.width
        return self.height

    def __setitem__(self, index, value):
        if not isinstance(index, int):
            raise TypeError("Rect indices must be integers")
        position = index
        if position < 0:
            position = position + 4
        if position < 0 or position >= 4:
            raise IndexError("Rect index out of range")
        converted = _int_value(value)
        if position == 0:
            self.x = converted
        elif position == 1:
            self.y = converted
        elif position == 2:
            self.width = converted
        else:
            self.height = converted

    def __iter__(self):
        yield self.x
        yield self.y
        yield self.width
        yield self.height

    def __eq__(self, other):
        if isinstance(other, Rect):
            return (
                self.x == other.x
                and self.y == other.y
                and self.width == other.width
                and self.height == other.height
            )
        if isinstance(other, (tuple, list)):
            try:
                parsed = Rect(other)
            except Exception:
                return False
            return (
                self.x == parsed.x
                and self.y == parsed.y
                and self.width == parsed.width
                and self.height == parsed.height
            )
        return False

    def __ne__(self, other):
        return not self.__eq__(other)

    def __str__(self):
        return "<rect(" + str(self.x) + ", " + str(self.y) + ", " + str(self.width) + ", " + str(self.height) + ")>"

    def __repr__(self):
        return self.__str__()
