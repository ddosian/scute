# pygame.color -- Color type for the Scute pygame subset (P11.06).
#
# Supported constructors: Color(), Color(r, g, b[, a]), Color((r, g, b[, a])),
# Color(other_color), Color("#rgb"/"#rgba"/"#rrggbb"/"#rrggbbaa" with or without
# '#'), Color(0xRRGGBBAA), and basic named colors (case-insensitive). Component
# attributes r, g, b, a, len()/indexing/iteration, equality, str() and repr()
# are implemented. Packed-int colors use big-endian RGBA bytes, matching
# pygame: 0xRRGGBBAA. Named colors are a curated basic set, not the complete
# CSS list.
#
# Divergences: component attributes are ordinary writable Python attributes
# (assignment does not revalidate); comparison against a tuple/list parses the
# sequence like a constructor argument; there is no normalize() or __hash__
# beyond Python's default identity hash.

_HEX = "0123456789abcdef"

_NAMES = {
    "black": (0, 0, 0, 255),
    "white": (255, 255, 255, 255),
    "red": (255, 0, 0, 255),
    "green": (0, 128, 0, 255),
    "lime": (0, 255, 0, 255),
    "blue": (0, 0, 255, 255),
    "yellow": (255, 255, 0, 255),
    "cyan": (0, 255, 255, 255),
    "aqua": (0, 255, 255, 255),
    "magenta": (255, 0, 255, 255),
    "fuchsia": (255, 0, 255, 255),
    "gray": (128, 128, 128, 255),
    "grey": (128, 128, 128, 255),
    "silver": (192, 192, 192, 255),
    "maroon": (128, 0, 0, 255),
    "olive": (128, 128, 0, 255),
    "purple": (128, 0, 128, 255),
    "teal": (0, 128, 128, 255),
    "navy": (0, 0, 128, 255),
    "orange": (255, 165, 0, 255),
    "pink": (255, 192, 203, 255),
    "brown": (165, 42, 42, 255),
    "gold": (255, 215, 0, 255),
    "violet": (238, 130, 238, 255),
    "indigo": (75, 0, 130, 255),
    "coral": (255, 127, 80, 255),
    "salmon": (250, 128, 114, 255),
    "khaki": (240, 230, 140, 255),
    "beige": (245, 245, 220, 255),
    "ivory": (255, 255, 240, 255),
    "turquoise": (64, 224, 208, 255),
    "crimson": (220, 20, 60, 255),
    "chocolate": (210, 105, 30, 255),
    "darkgreen": (0, 100, 0, 255),
    "darkblue": (0, 0, 139, 255),
    "darkred": (139, 0, 0, 255),
    "lightgray": (211, 211, 211, 255),
    "lightgrey": (211, 211, 211, 255),
    "lightblue": (173, 216, 230, 255),
    "lightgreen": (144, 238, 144, 255),
    "transparent": (0, 0, 0, 0),
}


def _component(value):
    if isinstance(value, bool):
        return int(value)
    if not isinstance(value, (int, float)):
        raise TypeError("invalid color argument: expected a number")
    number = int(value)
    if number < 0 or number > 255:
        raise ValueError("invalid color argument: component out of range 0..255")
    return number


def _hex_digit(character):
    index = _HEX.find(character)
    if index < 0:
        raise ValueError("invalid color argument: expected a hex digit")
    return index


def _hex_byte(text, index):
    return _hex_digit(text[index]) * 16 + _hex_digit(text[index + 1])


def _parse_hex(text):
    value = text
    if value.startswith("#"):
        value = value[1:]
    value = value.lower()
    parts = []
    for character in value:
        parts.append(character)
    if len(parts) == 3 or len(parts) == 4:
        r = _hex_digit(parts[0]) * 17
        g = _hex_digit(parts[1]) * 17
        b = _hex_digit(parts[2]) * 17
        a = 255
        if len(parts) == 4:
            a = _hex_digit(parts[3]) * 17
        return (r, g, b, a)
    if len(parts) == 6 or len(parts) == 8:
        r = _hex_digit(parts[0]) * 16 + _hex_digit(parts[1])
        g = _hex_digit(parts[2]) * 16 + _hex_digit(parts[3])
        b = _hex_digit(parts[4]) * 16 + _hex_digit(parts[5])
        a = 255
        if len(parts) == 8:
            a = _hex_digit(parts[6]) * 16 + _hex_digit(parts[7])
        return (r, g, b, a)
    raise ValueError("invalid color argument: expected 3, 4, 6 or 8 hex digits")


def _parse_sequence(value):
    length = len(value)
    if length != 3 and length != 4:
        raise ValueError("invalid color argument: expected 3 or 4 components")
    r = _component(value[0])
    g = _component(value[1])
    b = _component(value[2])
    a = 255
    if length == 4:
        a = _component(value[3])
    return (r, g, b, a)


def _parse_int(value):
    if value < 0 or value > 4294967295:
        raise ValueError("invalid color argument: integer out of range")
    r = (value >> 24) & 255
    g = (value >> 16) & 255
    b = (value >> 8) & 255
    a = value & 255
    return (r, g, b, a)


class Color:
    def __init__(self, *args):
        if len(args) == 0:
            self.r = 0
            self.g = 0
            self.b = 0
            self.a = 255
            return
        if len(args) == 1:
            value = args[0]
            if isinstance(value, Color):
                self.r = value.r
                self.g = value.g
                self.b = value.b
                self.a = value.a
                return
            if isinstance(value, str):
                lowered = value.lower()
                if lowered in _NAMES:
                    parts = _NAMES[lowered]
                    self.r = parts[0]
                    self.g = parts[1]
                    self.b = parts[2]
                    self.a = parts[3]
                    return
                parts = _parse_hex(value)
                self.r = parts[0]
                self.g = parts[1]
                self.b = parts[2]
                self.a = parts[3]
                return
            if isinstance(value, bool) or isinstance(value, int):
                parts = _parse_int(int(value))
                self.r = parts[0]
                self.g = parts[1]
                self.b = parts[2]
                self.a = parts[3]
                return
            if isinstance(value, (tuple, list)):
                parts = _parse_sequence(value)
                self.r = parts[0]
                self.g = parts[1]
                self.b = parts[2]
                self.a = parts[3]
                return
            raise TypeError("invalid color argument")
        if len(args) == 3 or len(args) == 4:
            self.r = _component(args[0])
            self.g = _component(args[1])
            self.b = _component(args[2])
            self.a = 255
            if len(args) == 4:
                self.a = _component(args[3])
            return
        raise TypeError("invalid number of arguments for Color")

    def __len__(self):
        return 4

    def __getitem__(self, index):
        if not isinstance(index, int):
            raise TypeError("Color indices must be integers")
        length = 4
        position = index
        if position < 0:
            position = position + length
        if position < 0 or position >= length:
            raise IndexError("Color index out of range")
        if position == 0:
            return self.r
        if position == 1:
            return self.g
        if position == 2:
            return self.b
        return self.a

    def __iter__(self):
        yield self.r
        yield self.g
        yield self.b
        yield self.a

    def __eq__(self, other):
        if isinstance(other, Color):
            return (
                self.r == other.r
                and self.g == other.g
                and self.b == other.b
                and self.a == other.a
            )
        if isinstance(other, (tuple, list)):
            try:
                parsed = Color(other)
            except Exception:
                return False
            return (
                self.r == parsed.r
                and self.g == parsed.g
                and self.b == parsed.b
                and self.a == parsed.a
            )
        return False

    def __ne__(self, other):
        return not self.__eq__(other)

    def __str__(self):
        return "(" + str(self.r) + ", " + str(self.g) + ", " + str(self.b) + ", " + str(self.a) + ")"

    def __repr__(self):
        return "<Color(" + str(self.r) + ", " + str(self.g) + ", " + str(self.b) + ", " + str(self.a) + ")>"


THECOLORS = {}
for _name in _NAMES:
    THECOLORS[_name] = Color(_NAMES[_name])
