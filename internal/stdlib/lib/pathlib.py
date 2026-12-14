# pathlib -- pinned pure-Python subset for Scute (P7.32).
#
# Supported: PurePosixPath (also exported as Path, PurePath and PosixPath) with
# constructor joining, joinpath, `/`, name, suffix, suffixes, stem, parent,
# parents, parts, anchor, drive, root, is_absolute, with_name, with_suffix,
# with_stem, as_posix, equality and hashing.
#
# This is the POSIX flavour only. Path is PurePosixPath on every host; there is
# no PureWindowsPath and no host-specific drive handling. The normaliser
# collapses repeated separators and `.` components but deliberately keeps `..`
# (like PurePath, not like resolve()), and it collapses a leading `//` to `/`.
#
# Filesystem methods are absent: cwd, home, exists, is_dir, is_file, is_symlink,
# read_text, read_bytes, write_text, write_bytes, open, iterdir, glob, rglob,
# resolve, absolute, stat, mkdir, touch, unlink, rename, replace and the
# os.PathLike protocol. Scute has no file objects or os.path support, so
# exposing them would be a lie. Attribute access on those names is an explicit
# AttributeError.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * parents is a tuple of Paths, not pathlib's lazy _PathParents sequence.
#   Indexing, iteration and len work; slicing returns a tuple.
# * __hash__ is a small deterministic polynomial over the path text, not
#   CPython's string hash. Equal paths hash equally; collisions are possible.
# * Path is an alias of PurePosixPath, so repr(path) prints PurePosixPath(...)
#   and parent/parents return PurePosixPath, not PosixPath.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

_ASCII = "\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f !\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~"


def _as_text(value):
    if isinstance(value, PurePosixPath):
        return value._text
    if isinstance(value, str):
        return value
    raise TypeError("path arguments must be str or PurePosixPath")


def _normalise(text):
    while text.find("//") >= 0:
        text = text.replace("//", "/")
    absolute = False
    if text.startswith("/"):
        absolute = True
        text = text[1:]
    parts = []
    for part in text.split("/"):
        if part == "" or part == ".":
            continue
        parts.append(part)
    if len(parts) == 0:
        if absolute:
            return "/"
        return "."
    result = "/".join(parts)
    if absolute:
        return "/" + result
    return result


def _join_parts(parts):
    if len(parts) == 0:
        return "."
    if parts[0] == "/":
        if len(parts) == 1:
            return "/"
        return "/" + "/".join(parts[1:])
    return "/".join(parts)


class PurePosixPath:
    def __init__(self, *args):
        if len(args) == 0:
            self._text = "."
            return
        text = ""
        for argument in args:
            part = _as_text(argument)
            if part.startswith("/"):
                text = part
            elif text == "" or text == ".":
                text = part
            else:
                text = text + "/" + part
        self._text = _normalise(text)

    def _parts_list(self):
        if self._text == ".":
            return []
        if self._text == "/":
            return ["/"]
        parts = self._text.split("/")
        if parts[0] == "":
            parts[0] = "/"
        return parts

    def as_posix(self):
        return self._text

    def __str__(self):
        return self._text

    def __repr__(self):
        return "PurePosixPath(" + repr(self._text) + ")"

    def __eq__(self, other):
        if not isinstance(other, PurePosixPath):
            return NotImplemented
        return self._text == other._text

    def __hash__(self):
        total = 0
        for character in self._text:
            index = _ASCII.find(character)
            if index < 0:
                index = 128
            else:
                index += 1
            total = (total * 31 + index) % 2147483647
        return total

    def joinpath(self, *others):
        if len(others) == 0:
            return PurePosixPath(self._text)
        result = self
        for other in others:
            result = PurePosixPath(result._text, other)
        return result

    def __truediv__(self, other):
        return PurePosixPath(self._text, other)

    def __rtruediv__(self, other):
        return PurePosixPath(other, self._text)

    def is_absolute(self):
        return self._text.startswith("/")

    def _anchor(self):
        if self._text.startswith("/"):
            return "/"
        return ""

    @property
    def anchor(self):
        return self._anchor()

    @property
    def drive(self):
        return ""

    @property
    def root(self):
        return self._anchor()

    @property
    def name(self):
        parts = self._parts_list()
        if len(parts) == 0:
            return ""
        last = parts[len(parts) - 1]
        if last == "/":
            return ""
        return last

    @property
    def suffix(self):
        name = self.name
        dot = name.find(".")
        if dot <= 0:
            return ""
        if dot == len(name) - 1:
            return ""
        return name[dot:]

    @property
    def suffixes(self):
        name = self.name
        result = []
        dot = name.find(".")
        if dot <= 0:
            return result
        rest = name[dot:]
        for part in rest.split("."):
            if part == "":
                continue
            result.append("." + part)
        return result

    @property
    def stem(self):
        name = self.name
        suffix = self.suffix
        if suffix == "":
            return name
        return name[:len(name) - len(suffix)]

    @property
    def parent(self):
        parts = self._parts_list()
        if len(parts) == 0:
            return PurePosixPath(".")
        if len(parts) == 1:
            if parts[0] == "/":
                return PurePosixPath("/")
            return PurePosixPath(".")
        return PurePosixPath(_join_parts(parts[:-1]))

    @property
    def parents(self):
        result = []
        if self._text == "." or self._text == "/":
            return tuple(result)
        current = self
        while True:
            parent = current.parent
            result.append(parent)
            if parent._text == current._text:
                break
            current = parent
            if current._text == ".":
                break
        return tuple(result)

    @property
    def parts(self):
        return tuple(self._parts_list())

    def with_name(self, name):
        if name == "":
            raise ValueError("empty name")
        if "/" in name:
            raise ValueError("name must not contain a slash")
        parts = self._parts_list()
        if len(parts) == 0 or parts[len(parts) - 1] == "/":
            raise ValueError("path has an empty name")
        parent = self.parent
        if parent._text == ".":
            return PurePosixPath(name)
        return PurePosixPath(parent._text, name)

    def with_suffix(self, suffix):
        if suffix == "":
            new_name = self.stem
        else:
            if not suffix.startswith("."):
                raise ValueError("suffix must start with a dot")
            if "/" in suffix:
                raise ValueError("suffix must not contain a slash")
            new_name = self.stem + suffix
        return self.with_name(new_name)

    def with_stem(self, stem):
        return self.with_name(stem + self.suffix)


Path = PurePosixPath
PurePath = PurePosixPath
PosixPath = PurePosixPath
