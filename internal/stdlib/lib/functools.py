# functools -- pinned pure-Python subset for Scute (P7.31).
#
# Supported: reduce, partial, wraps.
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
