"""Closures, `nonlocal`, first-class functions and decorators."""


def make_counter(start):
    value = start

    def increment():
        nonlocal value
        value += 1
        return value

    return increment


counter = make_counter(10)
print(counter())
print(counter())
print(counter())


def repeat(times):
    def decorate(function):
        def wrapper(*args, **kwargs):
            result = None
            for _ in range(times):
                result = function(*args, **kwargs)
            return result

        return wrapper

    return decorate


@repeat(2)
def greet(name):
    print(f"Hello, {name}!")
    return name


last = greet("Ada")
print(last)


def apply_twice(function, value):
    return function(function(value))


def add_one(value):
    return value + 1


print(apply_twice(add_one, 5))
