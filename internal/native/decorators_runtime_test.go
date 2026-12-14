package native_test

import (
	"strings"
	"testing"
)

// checkDecoratorOutput compiles and runs source with the native pipeline and
// checks that it exits cleanly with the CPython stdout.
func checkDecoratorOutput(t *testing.T, source, want string) {
	t.Helper()
	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}

// TestNativeDecoratorApplication covers single decorators, bottom-up stacking,
// parameterised decorators and the evaluation order of decorator expressions.
func TestNativeDecoratorApplication(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `def wrap(fn):
    def wrapper(x):
        return fn(x) + 1
    return wrapper

@wrap
def base(x):
    return x * 2

print(base(3))
print(base(4))

def outer(fn):
    def wrapper(x):
        return "outer(" + fn(x) + ")"
    return wrapper

def inner(fn):
    def wrapper(x):
        return "inner(" + fn(x) + ")"
    return wrapper

@outer
@inner
def tagged(x):
    return x

print(tagged("v"))

def factory(n):
    def decorate(fn):
        def wrapper(x):
            return fn(x) * n
        return wrapper
    return decorate

@factory(3)
@factory(5)
def stacked(x):
    return x

print(stacked(2))

order = []
def trace(name):
    order.append("eval " + name)
    def decorate(fn):
        order.append("apply " + name)
        return fn
    return decorate

@trace("a")
@trace("b")
def ordered():
    return "done"

print(order)
print(ordered())
`, "7\n9\nouter(inner(v))\n30\n['eval a', 'eval b', 'apply b', 'apply a']\ndone\n")
}

// TestNativeDecoratorClosureState covers decorators that return closures,
// nonlocal state, independent factory invocations and state shared by one
// configured decorator.
func TestNativeDecoratorClosureState(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `def counter():
    n = 0
    def decorate(fn):
        def wrapper():
            nonlocal n
            n += 1
            return (fn(), n)
        return wrapper
    return decorate

@counter()
def alpha():
    return "a"

@counter()
def beta():
    return "b"

print(alpha())
print(alpha())
print(beta())
print(alpha())

def indent(prefix):
    def decorate(fn):
        def wrapper(text):
            return prefix + fn(text)
        return wrapper
    return decorate

@indent("> ")
@indent("- ")
def line(text):
    return text

print(line("x"))

def make_counter():
    n = 0
    def decorate(fn):
        def wrapper():
            nonlocal n
            n += 1
            return (fn(), n)
        return wrapper
    return decorate

shared = make_counter()

@shared
def one():
    return 1

@shared
def two():
    return 2

print(one(), one(), two())
`, "('a', 1)\n('a', 2)\n('b', 1)\n('a', 3)\n> - x\n(1, 1) (1, 2) (2, 3)\n")
}

// TestNativeDecoratorCallShapes covers direct and indirect calls to decorated
// functions with positional defaults, *args, keyword-only parameters and
// **kwargs, plus values stored in containers and passed or returned.
func TestNativeDecoratorCallShapes(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `def trace(fn):
    def wrapper(*args, **kwargs):
        return (args, kwargs, fn(*args, **kwargs))
    return wrapper

@trace
def target(a, b=2, *rest, flag=False, **extra):
    return (a, b, rest, flag, extra)

print(target(1))
print(target(1, 3))
alias = target
print(alias(1, b=4))
print(alias(1, 3, 4, 5, flag=True, note="n"))
print(alias(*[1, 3], **{"flag": True}))
stored = [target, alias]
print(stored[1](2))

def apply(fn, *args, **kwargs):
    return fn(*args, **kwargs)
print(apply(target, 7, b=8))

def get():
    return target
print(get()(9, flag=True))
`, "((1,), {}, (1, 2, (), False, {}))\n((1, 3), {}, (1, 3, (), False, {}))\n((1,), {'b': 4}, (1, 4, (), False, {}))\n((1, 3, 4, 5), {'flag': True, 'note': 'n'}, (1, 3, (4, 5), True, {'note': 'n'}))\n((1, 3), {'flag': True}, (1, 3, (), True, {}))\n((2,), {}, (2, 2, (), False, {}))\n((7,), {'b': 8}, (7, 8, (), False, {}))\n((9,), {'flag': True}, (9, 2, (), True, {}))\n")
}

// TestNativeDecoratorNestedAndLambda covers decorated nested functions, a
// decorator defined in an enclosing scope, and decorator application to a
// lambda value (decorator syntax itself is invalid on a lambda in CPython).
func TestNativeDecoratorNestedAndLambda(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `def wrap(fn):
    def wrapper(x):
        return fn(x) + 1
    return wrapper

def outer(step):
    @wrap
    def inner(x):
        return x * step
    return inner

print(outer(3)(2))

def make(step):
    def deco(fn):
        return lambda x: fn(x) + step
    @deco
    def inner(x):
        return x * 2
    return inner

print(make(10)(3))

lambda_target = wrap(lambda x: x * 4)
print(lambda_target(2))

print(wrap(lambda x: x * 2)(5))

def scope():
    base = 100
    def deco(fn):
        def wrapper(x):
            return fn(x) + base
        return wrapper
    @deco
    def inner(x):
        return x
    return inner

print(scope()(1))
`, "7\n16\n9\n11\n101\n")
}

// TestNativeDecoratorRebinding covers rebinding a decorated name to a lambda,
// another decorated function and a plain function while aliases keep the old
// decorated value.
func TestNativeDecoratorRebinding(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `def wrap(fn):
    def wrapper(x):
        return fn(x) + 1
    return wrapper

@wrap
def value(x):
    return x * 10

original = value
value = lambda x: x + 100
print(value(1))
print(original(1))

@wrap
def other(x):
    return x * 2

value = other
print(value(2))
print(original(2))

def plain(x):
    return x - 5

value = plain
print(value(10))
print(original(10))
`, "101\n11\n5\n21\n5\n101\n")
}

// TestNativeDecoratorPositionalOnly is the regression test for the indirect
// binder treating positional-only parameters as keyword-bindable. Decorated
// functions always dispatch through the binder, so this path is distinct from
// a direct call to an undecorated function.
func TestNativeDecoratorPositionalOnly(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `def deco(fn):
    return fn

@deco
def f(a, /, b=2, **kw):
    return (a, b, kw)

print(f(1))
print(f(1, a=9))

@deco
def g(a, /, b=2):
    return (a, b)

print(g(1))
print(g(1, 3))
`, "(1, 2, {})\n(1, 2, {'a': 9})\n(1, 2)\n(1, 3)\n")

	run := runNative(t, `def deco(fn):
    return fn

@deco
def f(a, /, b=2):
    return (a, b)

print(f(a=1))
`)
	if run.status == 0 {
		t.Fatalf("keyword for positional-only parameter succeeded; stdout %q", run.stdout)
	}
	if !strings.Contains(run.stderr, "f() got some positional-only arguments passed as keyword arguments: 'a'") {
		t.Errorf("stderr = %q, want positional-only diagnostic", run.stderr)
	}
}
