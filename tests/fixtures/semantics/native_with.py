"""Native `with` statements: entry/exit order, suppression and transfers."""


class Manager:
    def __init__(self, name, suppress=False):
        self.name = name
        self.suppress = suppress

    def __enter__(self):
        print("enter", self.name)
        return self.name.upper()

    def __exit__(self, kind, exc, tb):
        if kind is None:
            print("exit", self.name, "clean", tb is None)
        else:
            print("exit", self.name, kind.__name__, exc)
        return self.suppress


with Manager("single") as value:
    print("body", value)

with Manager("outer"), Manager("inner") as value:
    print("body", value)

with Manager("quiet", suppress=True):
    raise ValueError("ignored")
print("after suppression")

try:
    with Manager("outer"), Manager("inner", suppress=True):
        raise ValueError("nested")
    print("after multiple suppression")
except ValueError:
    print("propagated")

try:
    with Manager("passing"):
        raise KeyError("k")
except KeyError as exc:
    print("caught", exc.args[0])


def returns():
    with Manager("returning"):
        return "result"


print(returns())

for index in range(3):
    with Manager("loop"):
        if index == 0:
            continue
        if index == 1:
            break
        print("body", index)
print("loop done")


class Failing:
    def __enter__(self):
        print("enter failing")
        raise RuntimeError("boom")

    def __exit__(self, kind, exc, tb):
        print("wrong exit")


try:
    with Manager("first"), Failing():
        print("body")
except RuntimeError as exc:
    print("caught", exc)
