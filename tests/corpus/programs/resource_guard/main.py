"""A bounded resource pool guarded by context managers and custom exceptions.

Checkouts return slots and always release them on normal exit, exceptions,
returns, breaks and continues. Failures are chained with explicit causes and
annotated with notes so callers can report the full diagnostic path.
"""


class PoolError(Exception):
    pass


class PoolExhausted(PoolError):
    pass


class OperationFailed(PoolError):
    pass


class Slot:
    def __init__(self, pool, name):
        self.pool = pool
        self.name = name
        self.uses = 0

    def run(self, job):
        self.uses += 1
        if job == "fail":
            raise ValueError("job failed on " + self.name)
        return f"{self.name}:{job}:{self.uses}"


class Pool:
    def __init__(self, capacity):
        self.capacity = capacity
        self.available = []
        for index in range(capacity):
            self.available.append(Slot(self, f"slot-{index}"))
        self.busy = []
        self.log = []

    def checkout(self, label):
        return Checkout(self, label)

    def acquire(self, label):
        if not self.available:
            raise PoolExhausted("no slots free for " + label)
        slot = self.available.pop(0)
        slot.uses = 0
        self.busy.append(slot)
        self.log.append("acquire:" + label + ":" + slot.name)
        return slot

    def release(self, slot, label):
        self.busy.remove(slot)
        self.available.append(slot)
        self.log.append("release:" + label + ":" + slot.name)


class Checkout:
    def __init__(self, pool, label):
        self.pool = pool
        self.label = label
        self.slot = None

    def __enter__(self):
        self.slot = self.pool.acquire(self.label)
        return self.slot

    def __exit__(self, kind, error, traceback):
        if self.slot is not None:
            self.pool.release(self.slot, self.label)
        if kind is not None:
            self.pool.log.append("error:" + self.label + ":" + kind.__name__)
        return False


class Quiet:
    def __init__(self, name, suppress=False):
        self.name = name
        self.suppress = suppress
        self.entries = 0

    def __enter__(self):
        self.entries += 1
        return self.name

    def __exit__(self, kind, error, traceback):
        if kind is not None:
            print(f"quiet {self.name} saw {kind.__name__}")
        return self.suppress


pool = Pool(2)
with pool.checkout("first") as slot:
    print("running:", slot.run("build"))

with pool.checkout("outer") as outer, pool.checkout("inner") as inner:
    print("nested:", outer.run("one"), inner.run("two"))

try:
    with pool.checkout("blocked") as slot:
        print("unexpected")
except PoolExhausted as error:
    print("exhausted:", error)

print("available before failure:", len(pool.available))
try:
    with pool.checkout("risky") as slot:
        slot.run("fail")
except OperationFailed:
    print("wrapped failure should not appear here")
except ValueError as error:
    print("raw failure:", error)
print("available after failure:", len(pool.available))

try:
    try:
        with pool.checkout("chain") as slot:
            slot.run("fail")
    except ValueError as cause:
        raise OperationFailed("wrapped " + str(cause)) from cause
except OperationFailed as error:
    print("chained:", error)
    print("cause:", type(error.__cause__).__name__, error.__cause__)
    error.add_note("pool " + str(pool.capacity))
    print("notes:", error.__notes__)

with Quiet("swallow", suppress=True) as name:
    raise KeyError("ignored while using " + name)
print("continued after suppression")

try:
    with Quiet("propagate"):
        raise LookupError("visible")
except LookupError as error:
    print("propagated:", error)

seen = []
for index in range(4):
    if index == 2:
        continue
    with pool.checkout("loop") as slot:
        if index == 3:
            break
        seen.append(slot.run(str(index)))
print("loop results:", seen)
print("available final:", len(pool.available), "busy:", len(pool.busy))
print("log:")
for entry in pool.log:
    print(" ", entry)
