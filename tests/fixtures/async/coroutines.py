"""Coroutines and await driven through the coroutine protocol.

There is no event loop yet, so the fixture uses CPython's own coroutine
protocol: `send(None)` starts the coroutine and raises StopIteration with its
return value. That tiny driver runs unchanged under CPython and Scute.
"""


def run(coro):
    try:
        coro.send(None)
    except StopIteration as stop:
        return stop.value
    raise RuntimeError("coroutine suspended")


async def add(a, b):
    return a + b


async def lazy(value):
    print("body", value)
    return value


created = lazy(1)
print("created")


async def chain():
    first = await add(2, 3)
    second = await add(first, 10)
    return second * 2


print(run(chain()))


async def nested():
    return await add(await add(1, 2), 3)


print(run(nested()))


async def total(n):
    result = 0
    for i in range(n):
        if i % 2 == 0:
            result += await add(i, 100)
        else:
            result += i
    return result


print(run(total(5)))


async def fail():
    raise ValueError("boom")


async def recover():
    try:
        await fail()
    except ValueError as exc:
        return "caught " + str(exc)


async def with_finally():
    try:
        return await add(20, 22)
    finally:
        print("finally ran")


async def error_finally():
    try:
        await fail()
    finally:
        print("finally on error")


print(run(recover()))
print(run(with_finally()))
try:
    run(error_finally())
except ValueError as exc:
    print("propagated", exc)


async def guarded():
    seen = []
    for i in range(3):
        try:
            if i == 1:
                raise LookupError("mid")
            seen.append(await add(i, 1))
        except LookupError as exc:
            seen.append("error:" + str(exc))
    return seen


print(run(guarded()))

try:
    for _ in created:
        pass
except TypeError:
    print("not iterable")

print(run(created))
try:
    run(created)
except RuntimeError:
    print("reused")


async def bad_await():
    await 1


try:
    run(bad_await())
except TypeError:
    print("bad await")
