"""Scope and binding rules that compilers commonly get wrong."""

x = "global"


def outer():
    x = "outer"

    def inner():
        return x

    x = "changed"
    return inner


print(outer()())


def counter():
    n = 0

    def bump():
        nonlocal n
        n += 1
        return n

    return bump


bump = counter()
print(bump(), bump(), bump())

# Closures bind names late, not at definition time.
funcs = [lambda: i for i in range(3)]
print([f() for f in funcs])

# Default arguments are evaluated once, at definition time.
def default_arg(v=[]):
    v.append(len(v))
    return v


print(default_arg(), default_arg())

# A walrus inside a list literal binds in the enclosing scope.
results = [y := 10, y * 2]
print(results, y)


class Box:
    value = "class"

    def get(self):
        return self.value


print(Box().get(), Box.value)
