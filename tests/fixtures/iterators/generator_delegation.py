"""Generator delegation, send, throw and close."""


def counter(n):
    i = 0
    while i < n:
        yield i
        i += 1


def delegating():
    yield "start"
    yield from counter(2)
    return "done"


gen = delegating()
print(next(gen), next(gen), next(gen))
try:
    next(gen)
except StopIteration as exc:
    print("stopped", exc.value)


def echo():
    received = yield "ready"
    print("received", received)
    yield "second"
    return 42


def outer():
    result = yield from echo()
    print("result", result)
    yield "end"


gen = outer()
print(next(gen))
print(gen.send(7))
print(next(gen))
try:
    next(gen)
except StopIteration:
    print("outer closed")


def caught():
    try:
        yield 1
        yield 2
    except ValueError as exc:
        yield "caught " + str(exc)


gen = caught()
print(next(gen), gen.gi_suspended)
print(gen.throw(ValueError("boom")))
try:
    next(gen)
except StopIteration:
    print("throw done", gen.gi_suspended)


def cleanup():
    try:
        yield 1
    finally:
        print("cleanup")


gen = cleanup()
print(next(gen))
gen.close()
print("closed", gen.gi_suspended)
