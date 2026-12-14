# itertools -- pinned pure-Python subset for Scute (P7.31).
#
# Supported: count, repeat, chain, islice, zip_longest.
#
# All of them are lazy generators except zip_longest, which materialises each
# input iterable with list() because the runtime has no first-class iter()
# builtin. zip_longest therefore cannot consume one of its inputs lazily and
# will hang on an infinite iterable; finite iterables behave like CPython.
# chain.from_iterable is unavailable because function objects have no
# attributes here; use chain(*iterables) instead.
#
# Unsupported names (product, permutations, combinations, accumulate, starmap,
# groupby, tee, cycle, ...) are absent, so imports and attribute reads fail
# explicitly.


class _Missing:
    pass


_MISSING = _Missing()


def count(start=0, step=1):
    value = start
    while True:
        yield value
        value += step


def repeat(object, times=_MISSING):
    if times is _MISSING:
        infinite = True
        limit = 0
    else:
        if not isinstance(times, int):
            raise TypeError("repeat() times must be an integer")
        infinite = False
        limit = times

    def generate():
        if infinite:
            while True:
                yield object
        else:
            index = 0
            while index < limit:
                yield object
                index += 1

    return generate()


def chain(*iterables):
    for iterable in iterables:
        for item in iterable:
            yield item


def islice(iterable, *args):
    if len(args) == 1:
        start = 0
        stop = args[0]
        step = 1
    elif len(args) == 2:
        start = args[0]
        stop = args[1]
        step = 1
    elif len(args) == 3:
        start = args[0]
        stop = args[1]
        step = args[2]
    else:
        raise TypeError("islice expected 2 to 4 arguments")
    if start is None:
        start = 0
    if step is None:
        step = 1
    if not isinstance(start, int):
        raise ValueError("start argument for islice() must be None or an integer")
    if stop is not None and not isinstance(stop, int):
        raise ValueError("stop argument for islice() must be None or an integer")
    if not isinstance(step, int):
        raise ValueError("step argument for islice() must be None or an integer")
    if start < 0 or (stop is not None and stop < 0) or step <= 0:
        raise ValueError("islice() arguments must be non-negative and step must be positive")

    def generate():
        index = 0
        for item in iterable:
            if stop is not None and index >= stop:
                break
            if index >= start and (index - start) % step == 0:
                yield item
            index += 1

    return generate()


def zip_longest(*iterables, fillvalue=None):
    materialised = []
    longest = 0
    for iterable in iterables:
        values = list(iterable)
        materialised.append(values)
        if len(values) > longest:
            longest = len(values)
    index = 0
    while index < longest:
        row = []
        for values in materialised:
            if index < len(values):
                row.append(values[index])
            else:
                row.append(fillvalue)
        yield tuple(row)
        index += 1
