"""Async context managers: entry/exit order, nesting, suppression and cleanup.

The driver is the minimal event-loop contract: `send(None)` runs the coroutine
to completion and StopIteration carries its result.
"""


def run(coro):
    try:
        coro.send(None)
    except StopIteration as stop:
        return stop.value
    raise RuntimeError("coroutine suspended")


class Manager:
    def __init__(self, name, suppress=False):
        self.name = name
        self.suppress = suppress

    async def __aenter__(self):
        print("enter", self.name)
        return self.name

    async def __aexit__(self, kind, exc, tb):
        print("exit", self.name, kind.__name__ if kind else None)
        return self.suppress


async def single():
    async with Manager("one") as value:
        print("body", value)
    return value


print(run(single()))


async def multiple():
    async with Manager("outer"), Manager("inner") as value:
        print("body", value)
    return value


print(run(multiple()))


async def nested():
    async with Manager("first"):
        async with Manager("second"):
            print("nested body")
    return None


print(run(nested()))


async def suppressed():
    async with Manager("quiet", suppress=True):
        raise ValueError("ignored")
    print("after suppression")
    return None


print(run(suppressed()))


async def propagating():
    try:
        async with Manager("probe"):
            raise KeyError("k")
    except KeyError as exc:
        print("caught", exc.args[0])
    return None


print(run(propagating()))


async def returning():
    async with Manager("return"):
        return 7


print(run(returning()))


async def looping():
    total = 0
    for i in range(3):
        async with Manager("loop"):
            if i == 1:
                break
            if i == 2:
                continue
            total += i
    return total


print(run(looping()))


class SyncOnly:
    def __enter__(self):
        return self

    def __exit__(self, kind, exc, tb):
        return False


async def mismatched():
    try:
        async with SyncOnly():
            pass
    except TypeError as exc:
        print("typeerror", type(exc).__name__)
    return None


print(run(mismatched()))
