"""Lazy number streams built with generators, delegation and coroutine methods.

Fibonacci and prime streams are merged lazily, a `yield from` wrapper collects
a delegated generator's return value, and a small running-total generator shows
send, throw and close behaviour.
"""


def fibonacci(limit):
    a = 0
    b = 1
    produced = 0
    while produced < limit:
        yield a
        a, b = b, a + b
        produced += 1


def is_prime(value):
    if value < 2:
        return False
    divisor = 2
    while divisor * divisor <= value:
        if value % divisor == 0:
            return False
        divisor += 1
    return True


def primes(limit):
    candidate = 2
    produced = 0
    while produced < limit:
        if is_prime(candidate):
            yield candidate
            produced += 1
        candidate += 1


def merge_sorted(left, right):
    try:
        a = next(left)
        a_done = False
    except StopIteration:
        a = 0
        a_done = True
    try:
        b = next(right)
        b_done = False
    except StopIteration:
        b = 0
        b_done = True
    while not (a_done and b_done):
        if a_done:
            yield b
            try:
                b = next(right)
            except StopIteration:
                b_done = True
        elif b_done or a <= b:
            yield a
            try:
                a = next(left)
            except StopIteration:
                a_done = True
        else:
            yield b
            try:
                b = next(right)
            except StopIteration:
                b_done = True


def labelled(source, tag):
    count = 0
    for value in source:
        count += 1
        yield (tag, value)
    return count


def collect_labels(tag, limit):
    produced = yield from labelled(fibonacci(limit), tag)
    yield ("count", produced)


print("fibonacci:", list(fibonacci(12)))
print("primes:", list(primes(12)))
merged = list(merge_sorted(fibonacci(15), primes(15)))
print("merged:", merged)
print("merged length:", len(merged))
print("merged sorted:", merged == sorted(merged))

delegated = list(collect_labels("fib", 6))
print("delegated:", delegated)
print("delegated count:", delegated[-1][1])

gen = merge_sorted(fibonacci(5), primes(5))
first = next(gen)
second = next(gen)
rest = []
for value in gen:
    rest.append(value)
print("lazy first two:", first, second, "rest:", rest)
print("exhausted:", list(gen))

running = None


def running_total():
    total = 0
    while True:
        try:
            value = yield total
        except ValueError as error:
            total = 0
            yield "reset:" + str(error)
        else:
            total += value


running = running_total()
print("start:", next(running))
print("add 5:", running.send(5))
print("add 7:", running.send(7))
print("throw:", running.throw(ValueError("boom")))
print("add 2:", running.send(2))
running.close()
print("closed:", running.gi_suspended)

closed_probe = []


def audited(source):
    try:
        for value in source:
            closed_probe.append(value)
            yield value
    finally:
        closed_probe.append("closed")


probe = audited(fibonacci(100))
print("audit first:", next(probe))
probe.close()
print("audit probe:", closed_probe)
