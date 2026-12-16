# posixpath -- pinned pure-Python subset for Scute (P11.04).
#
# Supported: sep, altsep, extsep, pathsep, curdir, pardir, defpath, devnull,
# supports_unicode_filenames, commonprefix, join, split, splitext, dirname,
# basename, isabs, normcase, normpath, abspath, realpath, relpath, exists,
# lexists, isfile, isdir, islink, getsize, getmtime, getatime, getctime,
# expanduser, expandvars and samefile.
#
# The pure string functions mirror CPython 3.12's POSIX implementations,
# including exactly-two leading slashes in normpath and leading-dot rules in
# splitext. Filesystem predicates and metadata values call the native os.stat
# primitive; directory/file classification uses the POSIX st_mode type bits
# (0o170000 mask, 0o040000 directory, 0o100000 regular file).
#
# Divergences / limitations from CPython 3.12, forced by the native subset:
#
# * Paths must be str. There is no os.fspath / PathLike support here, and
#   bytes paths are not accepted by the native os primitives.
# * realpath() does not resolve symbolic links; it returns normpath(abspath()).
# * islink() and lexists() cannot inspect symlinks because there is no lstat
#   primitive: islink() always returns False and lexists() behaves like exists().
# * expanduser() handles only "~" via the HOME environment variable; "~user"
#   is returned unchanged because there is no pwd database lookup.
# * getmtime()/getatime()/getctime() return the integer timestamps provided by
#   the native os.stat record.
# * samefile() compares normalized absolute path strings rather than device and
#   inode numbers, so hard links are not detected.
#
# Unsupported names are absent from the module. There is no host-stdlib
# fallback.

import os

sep = "/"
altsep = None
extsep = "."
pathsep = ":"
curdir = "."
pardir = ".."
defpath = "/bin:/usr/bin"
devnull = "/dev/null"
supports_unicode_filenames = True

_VAR_CHARS = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_"


def _as_path(path):
    if isinstance(path, str):
        return path
    raise TypeError("path should be string, not " + type(path).__name__)


def _rfind_char(text, character):
    index = len(text) - 1
    while index >= 0:
        if text[index] == character:
            return index
        index -= 1
    return -1


def _all_char(text, character):
    for item in text:
        if item != character:
            return False
    return True


def commonprefix(paths):
    values = []
    for path in paths:
        values.append(_as_path(path))
    if len(values) == 0:
        return ""
    smallest = values[0]
    largest = values[0]
    for path in values:
        if path < smallest:
            smallest = path
        if path > largest:
            largest = path
    limit = len(smallest)
    if len(largest) < limit:
        limit = len(largest)
    index = 0
    while index < limit:
        if smallest[index] != largest[index]:
            return smallest[:index]
        index += 1
    return smallest[:limit]


def join(a, *p):
    path = _as_path(a)
    for part in p:
        part = _as_path(part)
        if part.startswith(sep):
            path = part
        elif path == "" or path.endswith(sep):
            path = path + part
        else:
            path = path + sep + part
    return path


def split(p):
    p = _as_path(p)
    index = _rfind_char(p, "/") + 1
    head = p[:index]
    tail = p[index:]
    if head != "" and not _all_char(head, "/"):
        end = len(head)
        while end > 0 and head[end - 1] == "/":
            end -= 1
        head = head[:end]
    return head, tail


def splitext(p):
    p = _as_path(p)
    sep_index = _rfind_char(p, "/")
    dot_index = _rfind_char(p, ".")
    if dot_index > sep_index:
        filename_index = sep_index + 1
        while filename_index < dot_index:
            if p[filename_index] != ".":
                return p[:dot_index], p[dot_index:]
            filename_index += 1
    return p, ""


def dirname(p):
    return split(p)[0]


def basename(p):
    return split(p)[1]


def isabs(s):
    return _as_path(s).startswith("/")


def normcase(s):
    return s


def normpath(path):
    path = _as_path(path)
    if path == "":
        return curdir
    initial_slashes = False
    if path.startswith("/"):
        initial_slashes = True
        if path.startswith("//") and not path.startswith("///"):
            initial_slashes = 2
    components = path.split("/")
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
            path = "//" + joined
        else:
            path = "/" + joined
    else:
        path = joined
    if path == "":
        return curdir
    return path


def abspath(path):
    path = _as_path(path)
    if not isabs(path):
        path = join(os.getcwd(), path)
    return normpath(path)


def realpath(filename, *, strict=False):
    result = abspath(filename)
    if strict and not exists(result):
        raise FileNotFoundError("No such file or directory: " + result)
    return result


def relpath(path, start=None):
    path = _as_path(path)
    if path == "":
        raise ValueError("no path specified")
    if start is None:
        start = curdir
    else:
        start = _as_path(start)
    start_abs = abspath(start)
    path_abs = abspath(path)
    start_parts = []
    for part in start_abs.split(sep):
        if part != "":
            start_parts.append(part)
    path_parts = []
    for part in path_abs.split(sep):
        if part != "":
            path_parts.append(part)
    shared = 0
    while (shared < len(start_parts) and shared < len(path_parts) and
           start_parts[shared] == path_parts[shared]):
        shared += 1
    relative = []
    remaining = len(start_parts) - shared
    count = 0
    while count < remaining:
        relative.append(pardir)
        count += 1
    index = shared
    while index < len(path_parts):
        relative.append(path_parts[index])
        index += 1
    if len(relative) == 0:
        return curdir
    return sep.join(relative)


def _stat_or_none(path):
    path = _as_path(path)
    try:
        return os.stat(path)
    except OSError:
        return None


def exists(path):
    return _stat_or_none(path) is not None


def lexists(path):
    return _stat_or_none(path) is not None


def _type_bits(path):
    info = _stat_or_none(path)
    if info is None:
        return 0
    return info.st_mode & 0o170000


def isfile(path):
    return _type_bits(path) == 0o100000


def isdir(path):
    return _type_bits(path) == 0o040000


def islink(path):
    _as_path(path)
    return False


def getsize(path):
    path = _as_path(path)
    return os.stat(path).st_size


def getmtime(path):
    path = _as_path(path)
    return os.stat(path).st_mtime


def getatime(path):
    path = _as_path(path)
    return os.stat(path).st_atime


def getctime(path):
    path = _as_path(path)
    return os.stat(path).st_ctime


def expanduser(path):
    path = _as_path(path)
    if not path.startswith("~"):
        return path
    if path == "~":
        user = ""
        rest = ""
    else:
        slash = path.find("/")
        if slash < 0:
            user = path[1:]
            rest = ""
        else:
            user = path[1:slash]
            rest = path[slash:]
    if user != "":
        return path
    home = os.getenv("HOME")
    if home is None:
        return path
    if rest == "":
        return home
    if home.endswith("/"):
        return home + rest[1:]
    return home + rest


def expandvars(path):
    path = _as_path(path)
    result = []
    index = 0
    length = len(path)
    while index < length:
        character = path[index]
        if character != "$":
            result.append(character)
            index += 1
            continue
        if index + 1 < length and path[index + 1] == "{":
            close = -1
            cursor = index + 2
            while cursor < length:
                if path[cursor] == "}":
                    close = cursor
                    break
                cursor += 1
            if close < 0:
                result.append("$")
                index += 1
                continue
            name = path[index + 2:close]
            value = os.getenv(name)
            if value is None:
                result.append(path[index:close + 1])
            else:
                result.append(value)
            index = close + 1
            continue
        cursor = index + 1
        while cursor < length and path[cursor] in _VAR_CHARS:
            cursor += 1
        if cursor == index + 1:
            result.append("$")
            index += 1
            continue
        name = path[index + 1:cursor]
        value = os.getenv(name)
        if value is None:
            result.append(path[index:cursor])
        else:
            result.append(value)
        index = cursor
    return "".join(result)


def samefile(f1, f2):
    return abspath(f1) == abspath(f2)
