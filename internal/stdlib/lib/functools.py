# functools -- pinned pure-Python subset for Scute (P7.31/P11).
#
# Supported: reduce, partial, wraps, lru_cache, cache, cmp_to_key and
# total_ordering.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * partial returns a closure, not a functools.partial instance. It is
#   callable and merges keywords exactly like CPython, but it has no .func,
#   .args or .keywords attributes and cannot be introspected as a partial.
# * Scute function objects have no writable attributes and no __name__/
#   __doc__ metadata, so wraps is an identity decorator: it returns the
#   wrapper unchanged and has no metadata to copy. It accepts exactly one
#   argument; CPython's assigned/updated parameters are unavailable.
#   update_wrapper and WRAPPER_ASSIGNMENTS/WRAPPER_UPDATES remain absent.
# * lru_cache returns a closure, not a C _lru_cache_wrapper. It supports
#   @lru_cache, @lru_cache(), @lru_cache(maxsize=...), typed results, LRU
#   eviction when maxsize > 0 and unbounded caching for maxsize=None. Because
#   functions have no writable attributes, cache_info/cache_clear and
#   cache_parameters are not available on the wrapper. Unhashable arguments
#   raise the runtime's TypeError when the key is looked up.
# * cache is a function usable as @cache (the CPython 3.12 alias), with the
#   same introspection limitations as lru_cache.
# * cmp_to_key returns a callable key factory wrapping a standalone _CmpKey
#   instance rather than a dynamically created KeyWrapper class. Instances
#   compare with <, <=, >, >=, == and != using the comparison function and
#   are unhashable. Scute's sorted() has no key= argument, so the factory is
#   useful for direct comparisons (and future key-aware APIs).
# * total_ordering mutates the decorated class with setattr, which works for
#   Scute classes, and installs the missing ordering methods derived from the
#   same preference order as CPython (__lt__, __le__, __gt__, __ge__).
# * reduce implements CPython's two- and three-argument forms; keyword
#   arguments are rejected by the signature.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.


def reduce(function, iterable, *initial):
    if len(initial) > 1:
        raise TypeError("reduce() takes at most 3 arguments")
    have = False
    value = None
    if len(initial) == 1:
        value = initial[0]
        have = True
    for item in iterable:
        if have:
            value = function(value, item)
        else:
            value = item
            have = True
    if not have:
        raise TypeError("reduce() of empty iterable with no initial value")
    return value


def partial(func, *args, **keywords):
    def call(*moreargs, **morekeywords):
        merged = keywords.copy()
        merged.update(morekeywords)
        return func(*args, *moreargs, **merged)
    return call


def wraps(wrapped):
    def decorator(wrapper):
        return wrapper
    return decorator


def _lru_make_key(args, kwargs, typed):
    arg_types = []
    if typed:
        for arg in args:
            arg_types.append(type(arg).__name__)
    key_parts = [("args", args, tuple(arg_types))]
    if len(kwargs) > 0:
        names = []
        values = []
        value_types = []
        for name in kwargs:
            names.append(name)
            values.append(kwargs[name])
            if typed:
                value_types.append(type(kwargs[name]).__name__)
        key_parts.append(("kwargs", tuple(names), tuple(values), tuple(value_types)))
    return tuple(key_parts)


def _lru_wrapper(user_function, maxsize, typed):
    if maxsize == 0:
        def uncached(*args, **kwargs):
            return user_function(*args, **kwargs)
        return uncached

    cache = {}
    order = []

    def wrapper(*args, **kwargs):
        key = _lru_make_key(args, kwargs, typed)
        if key in cache:
            result = cache[key]
            if maxsize is not None:
                order.remove(key)
                order.append(key)
            return result
        result = user_function(*args, **kwargs)
        if maxsize is not None:
            if len(order) >= maxsize:
                oldest = order[0]
                del order[0]
                del cache[oldest]
            cache[key] = result
            order.append(key)
        else:
            cache[key] = result
        return result

    return wrapper


def lru_cache(maxsize=128, typed=False):
    if isinstance(maxsize, int):
        if maxsize < 0:
            maxsize = 0
    elif maxsize is None:
        pass
    elif type(maxsize).__name__ == "function" and isinstance(typed, bool):
        user_function = maxsize
        return _lru_wrapper(user_function, 128, typed)
    else:
        raise TypeError("Expected first argument to be an integer, a callable, or None")

    def decorating_function(user_function):
        return _lru_wrapper(user_function, maxsize, typed)

    return decorating_function


def cache(user_function):
    return lru_cache(maxsize=None)(user_function)


class _CmpKey:
    __hash__ = None

    def __init__(self, obj, cmp):
        self.obj = obj
        self._cmp = cmp

    def __lt__(self, other):
        if not isinstance(other, _CmpKey):
            return NotImplemented
        return self._cmp(self.obj, other.obj) < 0

    def __le__(self, other):
        if not isinstance(other, _CmpKey):
            return NotImplemented
        return self._cmp(self.obj, other.obj) <= 0

    def __gt__(self, other):
        if not isinstance(other, _CmpKey):
            return NotImplemented
        return self._cmp(self.obj, other.obj) > 0

    def __ge__(self, other):
        if not isinstance(other, _CmpKey):
            return NotImplemented
        return self._cmp(self.obj, other.obj) >= 0

    def __eq__(self, other):
        if not isinstance(other, _CmpKey):
            return NotImplemented
        return self._cmp(self.obj, other.obj) == 0


def cmp_to_key(mycmp):
    def key(obj):
        return _CmpKey(obj, mycmp)
    return key


def _gt_from_lt(self, other):
    result = self.__lt__(other)
    if result is NotImplemented:
        return result
    return not result and self != other


def _le_from_lt(self, other):
    result = self.__lt__(other)
    if result is NotImplemented:
        return result
    return result or self == other


def _ge_from_lt(self, other):
    result = self.__lt__(other)
    if result is NotImplemented:
        return result
    return not result


def _ge_from_le(self, other):
    result = self.__le__(other)
    if result is NotImplemented:
        return result
    return not result or self == other


def _lt_from_le(self, other):
    result = self.__le__(other)
    if result is NotImplemented:
        return result
    return result and self != other


def _gt_from_le(self, other):
    result = self.__le__(other)
    if result is NotImplemented:
        return result
    return not result


def _lt_from_gt(self, other):
    result = self.__gt__(other)
    if result is NotImplemented:
        return result
    return not result and self != other


def _ge_from_gt(self, other):
    result = self.__gt__(other)
    if result is NotImplemented:
        return result
    return result or self == other


def _le_from_gt(self, other):
    result = self.__gt__(other)
    if result is NotImplemented:
        return result
    return not result


def _le_from_ge(self, other):
    result = self.__ge__(other)
    if result is NotImplemented:
        return result
    return not result or self == other


def _gt_from_ge(self, other):
    result = self.__ge__(other)
    if result is NotImplemented:
        return result
    return result and self != other


def _lt_from_ge(self, other):
    result = self.__ge__(other)
    if result is NotImplemented:
        return result
    return not result


def _in_list(values, wanted):
    for value in values:
        if value == wanted:
            return True
    return False


def total_ordering(cls):
    roots = []
    for operation in ("__lt__", "__le__", "__gt__", "__ge__"):
        own = getattr(cls, operation, None)
        base = getattr(object, operation, None)
        if own is not None and own is not base:
            roots.append(operation)
    if len(roots) == 0:
        raise ValueError("must define at least one ordering operation: < > <= >=")
    root = roots[0]
    if root == "__lt__":
        if not _in_list(roots, "__gt__"):
            setattr(cls, "__gt__", _gt_from_lt)
        if not _in_list(roots, "__le__"):
            setattr(cls, "__le__", _le_from_lt)
        if not _in_list(roots, "__ge__"):
            setattr(cls, "__ge__", _ge_from_lt)
    elif root == "__le__":
        if not _in_list(roots, "__ge__"):
            setattr(cls, "__ge__", _ge_from_le)
        if not _in_list(roots, "__lt__"):
            setattr(cls, "__lt__", _lt_from_le)
        if not _in_list(roots, "__gt__"):
            setattr(cls, "__gt__", _gt_from_le)
    elif root == "__gt__":
        if not _in_list(roots, "__lt__"):
            setattr(cls, "__lt__", _lt_from_gt)
        if not _in_list(roots, "__ge__"):
            setattr(cls, "__ge__", _ge_from_gt)
        if not _in_list(roots, "__le__"):
            setattr(cls, "__le__", _le_from_gt)
    else:
        if not _in_list(roots, "__le__"):
            setattr(cls, "__le__", _le_from_ge)
        if not _in_list(roots, "__gt__"):
            setattr(cls, "__gt__", _gt_from_ge)
        if not _in_list(roots, "__lt__"):
            setattr(cls, "__lt__", _lt_from_ge)
    return cls
