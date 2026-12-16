# pathlib -- pinned pure-Python subset for Scute (P7.32, extended P11.04).
#
# Supported: PurePosixPath (also exported as Path, PurePath and PosixPath) with
# constructor joining, joinpath, `/`, name, suffix, suffixes, stem, parent,
# parents, parts, anchor, drive, root, is_absolute, with_name, with_suffix,
# with_stem, as_posix, equality and hashing; plus the filesystem surface cwd,
# home, exists, is_dir, is_file, is_symlink, open, read_text, read_bytes,
# write_text, write_bytes, stat, mkdir, touch, unlink, rmdir, rename, replace,
# iterdir, glob, rglob, resolve, absolute, match and as_uri.
#
# This is the POSIX flavour only. Path is PurePosixPath on every host; there is
# no PureWindowsPath and no host-specific drive handling. The normaliser
# collapses repeated separators and `.` components but deliberately keeps `..`
# (like PurePath, not like resolve()), and it collapses a leading `//` to `/`.
#
# Filesystem methods use only the native os primitives (os.stat, os.mkdir,
# os.rmdir, os.unlink, os.rename, os.replace, os.listdir, os.getcwd, os.getenv)
# and the native open builtin. There is still no os.PathLike/__fspath__
# protocol. Filesystem predicates inspect the POSIX st_mode type bits from the
# native stat record (0o170000 mask, 0o040000 directory, 0o100000 regular
# file).
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * parents is a tuple of Paths, not pathlib's lazy _PathParents sequence.
#   Indexing, iteration and len work; slicing returns a tuple.
# * __hash__ is a small deterministic polynomial over the path text, not
#   CPython's string hash. Equal paths hash equally; collisions are possible.
# * Path is an alias of PurePosixPath, so repr(path) prints PurePosixPath(...)
#   and parent/parents/filesystem results are PurePosixPath, not PosixPath.
# * resolve() and absolute() do not resolve symbolic links: resolve() returns
#   normpath(abspath(path)) and absolute() prefixes the cwd without normalising
#   `..` components.
# * is_symlink() always returns False because the native runtime has no lstat
#   primitive; rename/replace/unlink/rmdir follow ordinary path behaviour.
# * Path.open() accepts newline only as None: a non-None newline raises
#   ValueError because the native file open has no newline translation.
#   buffering other than -1 is rejected for the same reason.
# * touch() ignores the mode argument (the native open builtin has no create
#   permission mode parameter) and uses mode "a" (exist_ok=True) or "x"
#   (exist_ok=False) to create/open the file.
# * stat() accepts follow_symlinks only as True; False raises
#   NotImplementedError because lstat is unavailable.
# * iterdir() yields paths in the native os.listdir order. glob() and rglob()
#   support *, ?, [seq] and ** components with a simple fnmatch matcher.
# * as_uri() percent-encodes only %, space, # and ?; other characters are left
#   as-is.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

import builtins
import os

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


def _norm_fs(text):
    if text == "":
        return "."
    initial_slashes = False
    if text.startswith("/"):
        initial_slashes = True
        if text.startswith("//") and not text.startswith("///"):
            initial_slashes = 2
    components = text.split("/")
    result = []
    for component in components:
        if component == "" or component == ".":
            continue
        if (component != ".." or
                (not initial_slashes and len(result) == 0) or
                (len(result) > 0 and result[len(result) - 1] == "..")):
            result.append(component)
        elif len(result) > 0:
            result.pop()
    joined = "/".join(result)
    if initial_slashes:
        if initial_slashes == 2:
            return "//" + joined
        return "/" + joined
    if joined == "":
        return "."
    return joined


def _file_type_text(path_text):
    try:
        info = os.stat(path_text)
    except OSError:
        return 0
    return info.st_mode & 0o170000


def _list_dir_text(path_text):
    try:
        return os.listdir(path_text)
    except OSError:
        return []


def _class_matches(character, spec):
    index = 0
    negate = False
    if len(spec) > 0 and (spec[0] == "!" or spec[0] == "^"):
        negate = True
        index = 1
    found = False
    while index < len(spec):
        if index + 2 < len(spec) and spec[index + 1] == "-":
            low = spec[index]
            high = spec[index + 2]
            if low <= character and character <= high:
                found = True
            index += 3
        else:
            if spec[index] == character:
                found = True
            index += 1
    if negate:
        return not found
    return found


def _token_length(character, pattern, index):
    plen = len(pattern)
    ch = pattern[index]
    if ch == "?":
        return 1
    if ch == "[":
        end = index + 1
        if end < plen and (pattern[end] == "!" or pattern[end] == "^"):
            end += 1
        if end < plen and pattern[end] == "]":
            end += 1
        while end < plen and pattern[end] != "]":
            end += 1
        if end >= plen:
            if character == "[":
                return 1
            return -1
        spec = pattern[index + 1:end]
        if _class_matches(character, spec):
            return end - index + 1
        return -1
    if ch == "\\" and index + 1 < plen:
        if character == pattern[index + 1]:
            return 2
        return -1
    if character == ch:
        return 1
    return -1


def _match_component(name, pattern):
    ni = 0
    pi = 0
    nlen = len(name)
    plen = len(pattern)
    star_pi = -1
    star_ni = 0
    while ni < nlen:
        if pi < plen and pattern[pi] == "*":
            star_pi = pi
            star_ni = ni
            pi += 1
            continue
        if pi < plen:
            consumed = _token_length(name[ni], pattern, pi)
            if consumed > 0:
                pi += consumed
                ni += 1
                continue
        if star_pi >= 0:
            star_ni += 1
            ni = star_ni
            pi = star_pi + 1
            continue
        return False
    while pi < plen and pattern[pi] == "*":
        pi += 1
    return pi == plen


def _has_magic(pattern):
    return (pattern.find("*") >= 0 or pattern.find("?") >= 0 or
            pattern.find("[") >= 0)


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

    @classmethod
    def cwd(cls):
        return cls(os.getcwd())

    @classmethod
    def home(cls):
        home_text = os.getenv("HOME")
        if home_text is None or home_text == "":
            raise RuntimeError("Could not determine home directory.")
        return cls(home_text)

    def exists(self):
        return _file_type_text(self._text) != 0

    def is_dir(self):
        return _file_type_text(self._text) == 0o040000

    def is_file(self):
        return _file_type_text(self._text) == 0o100000

    def is_symlink(self):
        return False

    def open(self, mode="r", buffering=-1, encoding=None, errors=None, newline=None):
        if buffering != -1:
            raise ValueError("Path.open() supports only buffering=-1 in Scute")
        if newline is not None:
            raise ValueError("Path.open() newline argument is not supported in Scute")
        return builtins.open(self._text, mode=mode, encoding=encoding,
                             errors=errors)

    def read_text(self, encoding=None, errors=None):
        with self.open("r", encoding=encoding, errors=errors) as stream:
            return stream.read()

    def read_bytes(self):
        with self.open("rb") as stream:
            return stream.read()

    def write_text(self, data, encoding=None, errors=None, newline=None):
        if not isinstance(data, str):
            raise TypeError("data must be str, not " + type(data).__name__)
        with self.open("w", encoding=encoding, errors=errors,
                       newline=newline) as stream:
            return stream.write(data)

    def write_bytes(self, data):
        with self.open("wb") as stream:
            return stream.write(data)

    def stat(self, *, follow_symlinks=True):
        if not follow_symlinks:
            raise NotImplementedError("Path.stat(follow_symlinks=False) is not supported in Scute")
        return os.stat(self._text)

    def mkdir(self, mode=0o777, parents=False, exist_ok=False):
        if not parents:
            try:
                os.mkdir(self._text, mode)
            except FileExistsError:
                if not exist_ok or not self.is_dir():
                    raise
            return None
        parent = self.parent
        if (parent._text != self._text and parent._text != "." and
                parent._text != "/"):
            parent.mkdir(mode, True, True)
        try:
            os.mkdir(self._text, mode)
        except FileExistsError:
            if not exist_ok or not self.is_dir():
                raise
        return None

    def touch(self, mode=0o666, exist_ok=True):
        if exist_ok:
            with builtins.open(self._text, "a") as stream:
                pass
        else:
            with builtins.open(self._text, "x") as stream:
                pass
        return None

    def unlink(self, missing_ok=False):
        try:
            os.unlink(self._text)
        except FileNotFoundError:
            if not missing_ok:
                raise
        return None

    def rmdir(self):
        os.rmdir(self._text)
        return None

    def rename(self, target):
        target_text = _as_text(target)
        os.rename(self._text, target_text)
        return PurePosixPath(target_text)

    def replace(self, target):
        target_text = _as_text(target)
        os.replace(self._text, target_text)
        return PurePosixPath(target_text)

    def iterdir(self):
        for name in os.listdir(self._text):
            yield PurePosixPath(self._text, name)

    def _glob_components(self, components, index):
        if index >= len(components):
            yield self
            return
        component = components[index]
        last = index == len(components) - 1
        if component == "**":
            for found in self._glob_components(components, index + 1):
                yield found
            for name in _list_dir_text(self._text):
                child = PurePosixPath(self._text, name)
                if child.is_dir():
                    for found in child._glob_components(components, index):
                        yield found
            return
        if not _has_magic(component):
            child = PurePosixPath(self._text, component)
            if last:
                if child.exists():
                    yield child
            elif child.is_dir():
                for found in child._glob_components(components, index + 1):
                    yield found
            return
        for name in _list_dir_text(self._text):
            if _match_component(name, component):
                child = PurePosixPath(self._text, name)
                if last:
                    yield child
                elif child.is_dir():
                    for found in child._glob_components(components, index + 1):
                        yield found

    def glob(self, pattern):
        text = _as_text(pattern)
        if text.startswith("/"):
            raise NotImplementedError("Non-relative patterns are unsupported")
        components = []
        for component in text.split("/"):
            if component == "" or component == ".":
                continue
            components.append(component)
        if len(components) == 0:
            return
        for found in self._glob_components(components, 0):
            yield found

    def rglob(self, pattern):
        text = _as_text(pattern)
        if text.startswith("/"):
            raise NotImplementedError("Non-relative patterns are unsupported")
        components = ["**"]
        for component in text.split("/"):
            if component == "" or component == ".":
                continue
            components.append(component)
        for found in self._glob_components(components, 0):
            yield found

    def absolute(self):
        if self.is_absolute():
            return PurePosixPath(self._text)
        return PurePosixPath(os.getcwd(), self._text)

    def resolve(self, strict=False):
        if self.is_absolute():
            combined = self._text
        else:
            combined = os.getcwd() + "/" + self._text
        result = PurePosixPath(_norm_fs(combined))
        if strict and not result.exists():
            raise FileNotFoundError("No such file or directory: " + result._text)
        return result

    def match(self, pattern):
        text = _as_text(pattern)
        absolute_pattern = text.startswith("/")
        pattern_parts = []
        for component in text.split("/"):
            if component == "" or component == ".":
                continue
            pattern_parts.append(component)
        path_parts = self._parts_list()
        path_absolute = len(path_parts) > 0 and path_parts[0] == "/"
        if path_absolute:
            path_parts = path_parts[1:]
        if absolute_pattern:
            if not path_absolute:
                return False
            if len(pattern_parts) != len(path_parts):
                return False
            index = 0
            while index < len(pattern_parts):
                if not _match_component(path_parts[index], pattern_parts[index]):
                    return False
                index += 1
            return True
        if len(pattern_parts) == 0:
            return False
        if len(pattern_parts) > len(path_parts):
            return False
        offset = len(path_parts) - len(pattern_parts)
        index = 0
        while index < len(pattern_parts):
            if not _match_component(path_parts[offset + index], pattern_parts[index]):
                return False
            index += 1
        return True

    def as_uri(self):
        if not self.is_absolute():
            raise ValueError("relative path can't be expressed as a file URI")
        encoded = self._text
        encoded = encoded.replace("%", "%25")
        encoded = encoded.replace(" ", "%20")
        encoded = encoded.replace("#", "%23")
        encoded = encoded.replace("?", "%3F")
        return "file://" + encoded


Path = PurePosixPath
PurePath = PurePosixPath
PosixPath = PurePosixPath
