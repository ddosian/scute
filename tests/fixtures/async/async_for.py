"""Async iteration through async generators and user async iterables.

The driver is the minimal event-loop contract for this slice: `send(None)`
runs the coroutine to completion and StopIteration carries its result. No
external suspension exists yet, so the same driver works under CPython 3.12.
"""


def run(coro):
    try:
        coro.send(None)
    except StopIteration as stop:
        return stop.value
    raise RuntimeError("coroutine suspended")


async def count(n, offset=0):
    for i in range(n):
        yield i + offset


async def total(n):
    result = 0
    async for value in count(n):
        result += value
    return result


print(run(total(4)))


class Counter:
    def __init__(self, n):
        self.n = n
        self.i = 0

    def __aiter__(self):
        return self

    async def __anext__(self):
        if self.i >= self.n:
            raise StopAsyncIteration
        self.i += 1
        return self.i * 10


async def collect():
    out = []
    async for value in Counter(3):
        out.append(value)
    return out


print(run(collect()))


async def control():
    seen = []
    async for value in count(6):
        if value == 1:
            continue
        if value == 4:
            break
        seen.append(value)
    else:
        seen.append("else")

    exhausted = []
    async for value in count(2):
        exhausted.append(value)
    else:
        exhausted.append("done")
    return seen, exhausted


print(run(control()))


async def squares():
    return [value * value async for value in count(4)]


print(run(squares()))


async def direct():
    agen = count(2)
    first = await agen.__anext__()
    second = await agen.__anext__()
    try:
        await agen.__anext__()
    except StopAsyncIteration:
        return [first, second, "exhausted"]


print(run(direct()))
