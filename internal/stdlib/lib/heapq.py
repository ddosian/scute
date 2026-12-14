# heapq -- pinned pure-Python subset for Scute (P11.03).
#
# Supported: heappush, heappop, heapreplace, heappushpop, heapify, nlargest,
# nsmallest and merge.  The heap algorithms mirror CPython 3.12's pure-Python
# heapq module, including the comparison direction and stabilised nlargest and
# nsmallest ordering.  merge is a generator; unlike CPython it materialises
# each input on first iteration because the runtime has no first-class iter()
# builtin, so it must not be given an infinite iterable.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError.  There is no host-stdlib fallback.


def _require_list(name, heap, numbered):
    if not isinstance(heap, list):
        if numbered:
            raise TypeError(name + "() argument 1 must be list, not " + type(heap).__name__)
        raise TypeError(name + "() argument must be list, not " + type(heap).__name__)


def heappush(heap, item):
    _require_list("heappush", heap, True)
    heap.append(item)
    _siftdown(heap, 0, len(heap) - 1)


def heappop(heap):
    _require_list("heappop", heap, False)
    if len(heap) == 0:
        raise IndexError("index out of range")
    lastelt = heap.pop()
    if len(heap) > 0:
        returnitem = heap[0]
        heap[0] = lastelt
        _siftup(heap, 0)
        return returnitem
    return lastelt


def heapreplace(heap, item):
    _require_list("heapreplace", heap, True)
    if len(heap) == 0:
        raise IndexError("index out of range")
    returnitem = heap[0]
    heap[0] = item
    _siftup(heap, 0)
    return returnitem


def heappushpop(heap, item):
    _require_list("heappushpop", heap, True)
    if len(heap) > 0 and heap[0] < item:
        item, heap[0] = heap[0], item
        _siftup(heap, 0)
    return item


def heapify(x):
    _require_list("heapify", x, False)
    n = len(x)
    index = n // 2 - 1
    while index >= 0:
        _siftup(x, index)
        index -= 1


def _siftdown(heap, startpos, pos):
    newitem = heap[pos]
    while pos > startpos:
        parentpos = (pos - 1) >> 1
        parent = heap[parentpos]
        if newitem < parent:
            heap[pos] = parent
            pos = parentpos
            continue
        break
    heap[pos] = newitem


def _siftup(heap, pos):
    endpos = len(heap)
    startpos = pos
    newitem = heap[pos]
    childpos = 2 * pos + 1
    while childpos < endpos:
        rightpos = childpos + 1
        if rightpos < endpos and not heap[childpos] < heap[rightpos]:
            childpos = rightpos
        heap[pos] = heap[childpos]
        pos = childpos
        childpos = 2 * pos + 1
    heap[pos] = newitem
    _siftdown(heap, startpos, pos)


def _stable_sorted(items, key, reverse):
    count = len(items)
    decorated = []
    for item in items:
        if key is None:
            decorated.append([item, item])
        else:
            decorated.append([key(item), item])
    width = 1
    while width < count:
        merged = []
        start = 0
        while start < count:
            middle = start + width
            if middle > count:
                middle = count
            end = middle + width
            if end > count:
                end = count
            left = start
            right = middle
            while left < middle and right < end:
                if reverse:
                    take_left = not (decorated[left][0] < decorated[right][0])
                else:
                    take_left = not (decorated[right][0] < decorated[left][0])
                if take_left:
                    merged.append(decorated[left])
                    left += 1
                else:
                    merged.append(decorated[right])
                    right += 1
            while left < middle:
                merged.append(decorated[left])
                left += 1
            while right < end:
                merged.append(decorated[right])
                right += 1
            start = end
        decorated = merged
        width = width * 2
    result = []
    for pair in decorated:
        result.append(pair[1])
    return result


def nsmallest(n, iterable, key=None):
    if not isinstance(n, int):
        raise TypeError("an integer is required")
    if n <= 0:
        return []
    ordered = _stable_sorted(list(iterable), key, False)
    if n >= len(ordered):
        return ordered
    return ordered[:n]


def nlargest(n, iterable, key=None):
    if not isinstance(n, int):
        raise TypeError("an integer is required")
    if n <= 0:
        return []
    ordered = _stable_sorted(list(iterable), key, True)
    if n >= len(ordered):
        return ordered
    return ordered[:n]


def merge(*iterables, key=None, reverse=False):
    rows = []
    keys = []
    for iterable in iterables:
        values = list(iterable)
        row_keys = []
        for value in values:
            if key is None:
                row_keys.append(value)
            else:
                row_keys.append(key(value))
        rows.append(values)
        keys.append(row_keys)
    positions = [0] * len(rows)
    while True:
        best_row = -1
        best_key = None
        row_index = 0
        while row_index < len(rows):
            position = positions[row_index]
            if position < len(rows[row_index]):
                current_key = keys[row_index][position]
                if best_row < 0:
                    best_row = row_index
                    best_key = current_key
                elif reverse:
                    if best_key < current_key:
                        best_row = row_index
                        best_key = current_key
                else:
                    if current_key < best_key:
                        best_row = row_index
                        best_key = current_key
            row_index += 1
        if best_row < 0:
            return
        position = positions[best_row]
        yield rows[best_row][position]
        positions[best_row] = position + 1
