"""Async batch processing driven through the documented coroutine protocol.

Coroutines await each other, an async generator yields transformed records,
async comprehensions collect results and errors propagate through await and
finally blocks. The minimal driver is the same one used by the fixtures.
"""


def run(coro):
    try:
        coro.send(None)
    except StopIteration as stop:
        return stop.value
    raise RuntimeError("coroutine suspended")


EVENTS = []


async def double(value):
    EVENTS.append(("double", value))
    return value * 2


async def fetch(identifier):
    EVENTS.append(("fetch", identifier))
    if identifier == 4:
        raise ValueError("bad record 4")
    return await double(identifier) + 1


async def process(identifiers):
    results = []
    for identifier in identifiers:
        try:
            value = await fetch(identifier)
            results.append(("ok", value))
        except ValueError as error:
            results.append(("error", str(error)))
        finally:
            EVENTS.append(("done", identifier))
    return results


async def record_stream(identifiers):
    for identifier in identifiers:
        if identifier == 4:
            continue
        yield await double(identifier)


async def collect_stream(identifiers):
    values = []
    async for value in record_stream(identifiers):
        values.append(value)
    return values


async def squares(identifiers):
    return [value + 1 async for value in record_stream(identifiers)]


async def nested():
    a = await double(3)
    b = await double(a)
    c = await double(b)
    return a + b + c


lazy = nested()
print("lazy created before running:", len(EVENTS))
print("nested result:", run(lazy))
print("events after nested:", EVENTS)

EVENTS.clear()
print("processed:", run(process([1, 2, 4, 5])))
print("events:", EVENTS)

print("stream collected:", run(collect_stream([1, 2, 3, 4, 5])))
print("squares:", run(squares([1, 2, 3])))

try:
    run(fetch(4))
except ValueError as error:
    print("propagated:", error)

try:
    run(lazy)
except RuntimeError as error:
    print("reused:", error)


async def with_finally():
    try:
        return await double(10)
    finally:
        EVENTS.append("finally")


print("finally result:", run(with_finally()))
print("finally recorded:", EVENTS[-1])


async def recover():
    try:
        await fetch(4)
        return "no error"
    except ValueError as error:
        return "recovered: " + str(error)


print("recover:", run(recover()))
