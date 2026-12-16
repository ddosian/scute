# importlib -- pinned pure-Python subset for Scute (P11.05).
#
# Supported: import_module(name, package=None), invalidate_caches().
#
# Scute artifacts are statically linked: import_module dispatches over the
# modules compiled into the artifact plus built-in modules, honoring runtime
# sys.modules overrides. Names that were never compiled or built in raise
# ModuleNotFoundError at run time.
#
# Divergences from CPython 3.12:
#
# * reload() is present so it fails explicitly with NotImplementedError; native
#   artifacts have no bytecode loader and do not re-execute module bodies.
# * invalidate_caches() is a no-op: there is no finder cache to invalidate.
# * find_spec, import_module discovery hooks, meta_path/path_hook hooks and
#   package __spec__ metadata are not implemented.
# * import_module resolves relative names to absolute names and delegates to
#   __import__ with level 0; __import__ itself rejects non-zero levels.

__all__ = ["import_module", "invalidate_caches", "reload"]


def import_module(name, package=None):
    if not isinstance(name, str):
        raise TypeError("import_module() argument 'name' must be str")
    if len(name) > 0 and name[0] == ".":
        if package is None:
            raise TypeError("the 'package' argument is required to perform a relative import")
        if not isinstance(package, str):
            raise TypeError("import_module() argument 'package' must be str")
        level = 0
        while level < len(name) and name[level] == ".":
            level += 1
        parts = package.split(".")
        keep = len(parts) - (level - 1)
        if keep <= 0:
            raise ImportError("attempted relative import beyond top-level package")
        base = ".".join(parts[:keep])
        tail = name[level:]
        absolute = base
        if tail != "":
            absolute = base + "." + tail
        return __import__(absolute, None, None, ["*"], 0)
    return __import__(name, None, None, ["*"], 0)


def invalidate_caches():
    return None


def reload(module):
    raise NotImplementedError("importlib.reload is not supported by Scute native artifacts")
