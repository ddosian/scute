"""Async generators: laziness, single-pass exhaustion, aclose and athrow.

The driver is the minimal event-loop contract: `send(None)` runs the coroutine
to completion and StopIteration carries its result.
"""


def run(coro):
    try:
        coro.send(None)
    except StopIteration as stop:
        return stop.value
    raise RuntimeError("coroutine suspended")


async def add(a, b):
    return a + b


async def values(n):
    print("start", n)
    for i in range(n):
        yield await add(i, 100)
    print("finish", n)


async def driven():
    agen = values(2)
    print("created")
    first = await agen.__anext__()
    second = await agen.__anext__()
    try:
        await agen.__anext__()
    except StopAsyncIteration:
        print("exhausted")
    return [first, second]


print(run(driven()))


async def repeated():
    agen = values(1)
    results = []
    for attempt in range(3):
        try:
            results.append(await agen.__anext__())
        except StopAsyncIteration:
            results.append("stop")
    return results


print(run(repeated()))


async def collected():
    out = []
    async for value in values(3):
        out.append(value)
    return out


print(run(collected()))


async def closing():
    started = values(5)
    print(await started.__anext__())
    await started.aclose()
    try:
        await started.__anext__()
    except StopAsyncIteration:
        print("closed")

    fresh = values(5)
    await fresh.aclose()
    try:
        await fresh.__anext__()
    except StopAsyncIteration:
        print("fresh closed")
    return None


print(run(closing()))


async def throwing():
    agen = values(5)
    print(await agen.__anext__())
    try:
        await agen.athrow(ValueError("boom"))
    except ValueError as exc:
        print("threw", exc)
    try:
        await agen.__anext__()
    except StopAsyncIteration:
        print("terminated")
    return None


print(run(throwing()))


async def broken():
    raise LookupError("late")


async def failure():
    yield 1
    await broken()
    yield 2


async def failing():
    agen = failure()
    print(await agen.__anext__())
    try:
        await agen.__anext__()
    except LookupError as exc:
        print("propagated", exc)
    return None


print(run(failing()))


async def inner(n):
    for i in range(n):
        yield i


async def outer():
    async for value in inner(3):
        yield value * 10


async def nested():
    out = []
    async for value in outer():
        out.append(value)
    return out


print(run(nested()))
