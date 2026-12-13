"""Generator throw and state introspection."""


def gen():
    try:
        yield 1
        yield 2
    except ValueError as exc:
        yield "caught " + str(exc)


g = gen()
print(next(g), g.gi_suspended)
print(g.throw(ValueError("boom")))
try:
    next(g)
except StopIteration:
    print("done", g.gi_suspended)
