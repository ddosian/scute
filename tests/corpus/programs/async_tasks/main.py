"""Async context managers and custom async iterables under the sync driver.

A transaction manager logs entry/exit and can suppress errors, AsyncRange is a
user-defined async iterable, and async comprehensions combine with loops,
break/continue and awaited coroutine calls.
"""


def run(coro):
    try:
        coro.send(None)
    except StopIteration as stop:
        return stop.value
    raise RuntimeError("coroutine suspended")


LOG = []


class AsyncTransaction:
    def __init__(self, name, suppress=False):
        self.name = name
        self.suppress = suppress

    async def __aenter__(self):
        LOG.append("enter:" + self.name)
        return self.name.upper()

    async def __aexit__(self, kind, error, traceback):
        label = kind.__name__ if kind is not None else "clean"
        LOG.append("exit:" + self.name + ":" + label)
        return self.suppress


class AsyncRange:
    def __init__(self, start, stop):
        self.current = start
        self.stop = stop

    def __aiter__(self):
        return self

    async def __anext__(self):
        if self.current >= self.stop:
            raise StopAsyncIteration
        value = self.current
        self.current += 1
        return value


async def scale(value):
    return value * 3


async def transactions():
    async with AsyncTransaction("outer") as outer:
        LOG.append("body:" + outer)
        async with AsyncTransaction("inner") as inner:
            LOG.append("body:" + inner)
    async with AsyncTransaction("quiet", suppress=True):
        LOG.append("before error")
        raise KeyError("ignored")
    LOG.append("after quiet")
    async with AsyncTransaction("failing"):
        raise ValueError("visible")
    return "unreachable"


def run_transactions():
    try:
        return run(transactions())
    except ValueError as error:
        return "caught:" + str(error)


print("transactions:", run_transactions())
print("log:", LOG)


async def iterate():
    collected = []
    async for value in AsyncRange(1, 6):
        if value == 2:
            continue
        if value == 5:
            break
        collected.append(await scale(value))
    else:
        collected.append("finished")
    return collected


print("iterated:", run(iterate()))

LOG.clear()


async def exhaust():
    values = []
    async for value in AsyncRange(0, 3):
        values.append(await scale(value))
    else:
        values.append("else")
    return values


print("exhausted:", run(exhaust()))

LOG.clear()


async def comprehension():
    return [value * 2 async for value in AsyncRange(1, 5) if value % 2 == 1]


print("async comprehension:", run(comprehension()))

LOG.clear()


async def nested_return():
    async with AsyncTransaction("returning"):
        return await scale(7)


print("nested return:", run(nested_return()))
print("return log:", LOG)

LOG.clear()


async def multiple():
    async with AsyncTransaction("first"), AsyncTransaction("second") as second:
        return second


print("multiple:", run(multiple()))
print("multiple log:", LOG)
