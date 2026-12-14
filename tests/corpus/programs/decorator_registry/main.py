"""A tiny command dispatcher combining decorators, closures and functools.

Commands register themselves through parameterised decorators, wrappers keep
call statistics with nonlocal counters, functools.partial binds constants and
functools.reduce folds a token script through the registry.
"""

from functools import partial, reduce, wraps

COMMANDS = {}
TRACE = []
CALL_COUNTS = {}


def command(name):
    def register(function):
        COMMANDS[name] = function
        return function

    return register


def traced(label):
    calls = 0

    def decorate(function):
        @wraps(function)
        def wrapper(*args, **kwargs):
            nonlocal calls
            calls += 1
            CALL_COUNTS[label] = calls
            result = function(*args, **kwargs)
            TRACE.append((label, calls, result))
            return result

        return wrapper

    return decorate


def memoize(function):
    cache = {}

    @wraps(function)
    def wrapper(value):
        if value not in cache:
            cache[value] = function(value)
        return cache[value]

    def cache_size():
        return len(cache)

    return wrapper, cache_size


@command("add")
@traced("add")
def add(accumulator, value):
    return accumulator + value


@command("mul")
@traced("mul")
def multiply(accumulator, value):
    return accumulator * value


@command("sub")
@traced("sub")
def subtract(accumulator, value):
    return accumulator - value


@command("clamp")
@traced("clamp")
def clamp(accumulator, value):
    if accumulator < 0:
        return 0
    if accumulator > value:
        return value
    return accumulator


def fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)


fib, fib_cache_size = memoize(fib)


script = [
    ("add", 5),
    ("mul", 3),
    ("sub", 4),
    ("add", 10),
    ("clamp", 12),
]

value = 0
for name, argument in script:
    handler = COMMANDS[name]
    value = handler(value, argument)
    print(f"{name} {argument} -> {value}")

print("trace:")
for label, count, result in TRACE:
    print(f"  {label}#{count} -> {result}")

add_ten = partial(add, 10)
double_mul = partial(multiply, 2)
print("partials:", add_ten(5), double_mul(7))

# reduce forwards only two positional arguments; build closures for each step.
pipeline = []
for name, argument in [("add", 3), ("mul", 4), ("sub", 5)]:
    pipeline.append(partial(COMMANDS[name], argument))
final = reduce(lambda current, step: step(current), pipeline, 1)
print("reduced:", final)

print("fib(20):", fib(20))
print("fib(12):", fib(12))
print("memo cache:", fib_cache_size())

counts = {}
for name in COMMANDS:
    counts[name] = name
print("registered:", sorted(counts))

try:
    COMMANDS["missing"](1, 2)
except KeyError as error:
    print("unknown command:", error)

print("add call count:", CALL_COUNTS["add"], "mul call count:", CALL_COUNTS["mul"])
print("script length:", len(script), "trace length:", len(TRACE))
