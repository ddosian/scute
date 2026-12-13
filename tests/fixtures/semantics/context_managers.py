"""Context managers: nesting, cleanup, suppression and return interaction."""


class Manager:
    def __init__(self, name, suppress=False):
        self.name = name
        self.suppress = suppress

    def __enter__(self):
        print("enter", self.name)
        return self.name.upper()

    def __exit__(self, kind, exc, tb):
        if kind is None:
            print("exit", self.name, "clean")
        else:
            print("exit", self.name, kind.__name__, exc)
        return self.suppress


with Manager("outer"), Manager("inner") as value:
    print("body", value)

with Manager("quiet", suppress=True):
    raise ValueError("ignored")
print("after suppression")


def returns():
    with Manager("returning"):
        return "result"


print(returns())
