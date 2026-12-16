# itertools -- pinned pure-Python subset for Scute (P7.31/P11).
#
# Supported: count, repeat, chain, islice, zip_longest, product, permutations,
# combinations, combinations_with_replacement, accumulate, starmap, groupby,
# tee, cycle, compress, pairwise and batched.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * The runtime has no first-class iter() builtin, so every combinator that
#   ultimately walks an input either materialises it with list() on first use
#   (product, permutations, combinations, combinations_with_replacement,
#   zip_longest) or wraps it in a generator expression. Infinite inputs to the
#   materialising functions hang, exactly like zip_longest. Input validation is
#   still eager, matching CPython's call-time errors.
# * groupby yields each group as an eagerly collected list rather than
#   CPython's shared-state _grouper iterator. The groups are still produced
#   lazily and consecutive keys are grouped correctly, but advancing the outer
#   iterator does not invalidate unread groups in surprising ways and each
#   group is a list rather than an iterator.
# * tee buffers shared values in a list and advances the source only when a
#   clone needs a new value. Clones are independent and lazy, but the buffer
#   never discards consumed values, so memory grows with the source.
# * batched accepts the keyword-only strict argument (added in CPython 3.13)
#   and raises ValueError("batched(): incomplete batch") for a short final
#   batch. CPython 3.12's batched does not have strict.
# * chain.from_iterable is unavailable because function objects have no
#   attributes here; use chain(*iterables) instead.
#
# Unsupported names are absent from the module, so imports and attribute reads
# fail explicitly. There is no host-stdlib fallback.


class _Missing:
    pass


_MISSING = _Missing()


def _int_type_error(value):
    return TypeError("'" + type(value).__name__ + "' object cannot be interpreted as an integer")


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


def product(*iterables, repeat=1):
    if not isinstance(repeat, int):
        raise _int_type_error(repeat)
    if repeat < 0:
        raise ValueError("repeat argument cannot be negative")

    def generate():
        pools = []
        for iterable in iterables:
            pools.append(list(iterable))
        expanded = []
        copy_index = 0
        while copy_index < repeat:
            for pool in pools:
                expanded.append(pool)
            copy_index += 1
        if len(expanded) == 0:
            yield ()
            return
        for pool in expanded:
            if len(pool) == 0:
                return
        indices = []
        index = 0
        while index < len(expanded):
            indices.append(0)
            index += 1
        while True:
            row = []
            for position in range(len(expanded)):
                row.append(expanded[position][indices[position]])
            yield tuple(row)
            odometer = len(expanded) - 1
            while odometer >= 0:
                indices[odometer] += 1
                if indices[odometer] < len(expanded[odometer]):
                    break
                indices[odometer] = 0
                odometer -= 1
            if odometer < 0:
                return

    return generate()


def _index_tuple(pool, indices):
    row = []
    for index in indices:
        row.append(pool[index])
    return tuple(row)


def permutations(iterable, r=None):
    if r is not None:
        if not isinstance(r, int):
            raise TypeError("Expected int as r")
        if r < 0:
            raise ValueError("r must be non-negative")

    def generate():
        pool = list(iterable)
        n = len(pool)
        if r is None:
            limit = n
        else:
            limit = r
        if limit > n:
            return
        used = []
        index = 0
        while index < n:
            used.append(False)
            index += 1
        chosen = []

        def recurse(depth):
            if depth == limit:
                yield tuple(chosen)
                return
            position = 0
            while position < n:
                if not used[position]:
                    used[position] = True
                    chosen.append(pool[position])
                    for value in recurse(depth + 1):
                        yield value
                    chosen.pop()
                    used[position] = False
                position += 1

        for value in recurse(0):
            yield value

    return generate()


def combinations(iterable, r):
    if not isinstance(r, int):
        raise _int_type_error(r)
    if r < 0:
        raise ValueError("r must be non-negative")

    def generate():
        pool = list(iterable)
        n = len(pool)
        if r > n:
            return
        indices = list(range(r))
        yield _index_tuple(pool, indices)
        while True:
            position = r - 1
            while position >= 0 and indices[position] == position + n - r:
                position -= 1
            if position < 0:
                return
            indices[position] += 1
            next_index = position + 1
            while next_index < r:
                indices[next_index] = indices[next_index - 1] + 1
                next_index += 1
            yield _index_tuple(pool, indices)

    return generate()


def combinations_with_replacement(iterable, r):
    if not isinstance(r, int):
        raise _int_type_error(r)
    if r < 0:
        raise ValueError("r must be non-negative")

    def generate():
        pool = list(iterable)
        n = len(pool)
        if n == 0:
            if r == 0:
                yield ()
            return
        indices = []
        index = 0
        while index < r:
            indices.append(0)
            index += 1
        yield _index_tuple(pool, indices)
        while True:
            position = r - 1
            while position >= 0 and indices[position] == n - 1:
                position -= 1
            if position < 0:
                return
            replacement = indices[position] + 1
            next_index = position
            while next_index < r:
                indices[next_index] = replacement
                next_index += 1
            yield _index_tuple(pool, indices)

    return generate()


def accumulate(iterable, func=None, *, initial=None):
    total = None
    have = False
    if initial is not None:
        total = initial
        have = True
        yield total
    for item in iterable:
        if not have:
            total = item
            have = True
        elif func is None:
            total = total + item
        else:
            total = func(total, item)
        yield total


def starmap(function, iterable):
    for args in iterable:
        yield function(*args)


def groupby(iterable, key=None):
    have = False
    current_key = None
    current_items = []
    for item in iterable:
        if key is None:
            item_key = item
        else:
            item_key = key(item)
        if not have:
            have = True
            current_key = item_key
            current_items = [item]
        elif item_key == current_key:
            current_items.append(item)
        else:
            yield (current_key, current_items)
            current_key = item_key
            current_items = [item]
    if have:
        yield (current_key, current_items)


def tee(iterable, n=2):
    if not isinstance(n, int):
        raise _int_type_error(n)
    if n < 0:
        raise ValueError("n must be >= 0")
    source = (item for item in iterable)
    buffer = []
    finished = [False]

    def reader():
        position = 0
        while True:
            while position >= len(buffer):
                if finished[0]:
                    return
                try:
                    buffer.append(next(source))
                except StopIteration:
                    finished[0] = True
                    return
            yield buffer[position]
            position += 1

    result = []
    index = 0
    while index < n:
        result.append(reader())
        index += 1
    return tuple(result)


def cycle(iterable):
    saved = []
    for item in iterable:
        saved.append(item)
        yield item
    while len(saved) > 0:
        for item in saved:
            yield item


def compress(data, selectors):
    data_iter = (item for item in data)
    selector_iter = (item for item in selectors)
    while True:
        try:
            item = next(data_iter)
            selector = next(selector_iter)
        except StopIteration:
            return
        if selector:
            yield item


def pairwise(iterable):
    source = (item for item in iterable)
    try:
        previous = next(source)
    except StopIteration:
        return
    while True:
        try:
            current = next(source)
        except StopIteration:
            return
        yield (previous, current)
        previous = current


def batched(iterable, n, *, strict=False):
    if not isinstance(n, int):
        raise _int_type_error(n)
    if n < 1:
        raise ValueError("n must be at least one")

    def generate():
        batch = []
        for item in iterable:
            batch.append(item)
            if len(batch) == n:
                yield tuple(batch)
                batch = []
        if len(batch) > 0:
            if strict:
                raise ValueError("batched(): incomplete batch")
            yield tuple(batch)

    return generate()
