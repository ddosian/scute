package native_test

import (
	"strings"
	"testing"
)

// TestNativeUserExceptionClasses covers the P7.14 bridge from the built-in
// exception hierarchy into the type/MRO model: `class MyError(Exception)` is an
// ordinary type object, so construction, args, __init__ overrides, type(),
// isinstance and issubclass all share the P7.08 rules.
func TestNativeUserExceptionClasses(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "mro matching",
			source: `class AppError(Exception):
    pass

class NotFound(AppError):
    pass

try:
    raise NotFound("missing")
except ValueError:
    print("wrong")
except AppError as exc:
    print(type(exc).__name__, exc)
`,
			want: "NotFound missing\n",
		},
		{
			name: "args and repr",
			source: `class AppError(Exception):
    pass

exc = AppError("a", 2)
print(exc.args)
print(str(exc))
print(repr(exc))
print(repr(AppError))
print(type(exc).__name__)
`,
			want: "('a', 2)\n('a', 2)\nAppError('a', 2)\n<class '__main__.AppError'>\nAppError\n",
		},
		{
			name: "init override and super",
			source: `class CodeError(Exception):
    def __init__(self, code):
        super().__init__("code " + str(code))
        self.code = code

exc = CodeError(42)
print(str(exc))
print(exc.args)
print(exc.code)
print(vars(exc))
`,
			want: "code 42\n('code 42',)\n42\n{'code': 42}\n",
		},
		{
			name: "inherited init accepts args",
			source: `class AppError(Exception):
    pass

exc = AppError("one", "two")
print(exc.args)
`,
			want: "('one', 'two')\n",
		},
		{
			name: "identity and predicates",
			source: `class AppError(Exception):
    pass

class Child(AppError):
    pass

exc = Child("x")
print(isinstance(exc, AppError), isinstance(exc, BaseException), isinstance(exc, ValueError))
print(issubclass(Child, AppError), issubclass(AppError, Exception), issubclass(Child, ValueError))
print(type(exc) is Child, Child is Child)
print(ValueError is ValueError)
`,
			want: "True True False\nTrue True False\nTrue True\nTrue\n",
		},
		{
			name: "bare class raise",
			source: `class AppError(Exception):
    pass

try:
    raise AppError
except AppError as exc:
    print(type(exc).__name__, exc.args, str(exc))
`,
			want: "AppError () \n",
		},
		{
			name: "multiple exception bases",
			source: `class Left(Exception):
    pass

class Right(Exception):
    pass

class Both(Left, Right):
    pass

exc = Both("x")
print(Both.__mro__[0].__name__, Both.__mro__[1].__name__, Both.__mro__[2].__name__)

try:
    raise exc
except Right as caught:
    print("right", caught)
`,
			want: "Both Left Right\nright x\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q", run.stdout, test.want)
			}
			if run.stderr != "" {
				t.Errorf("stderr = %q, want empty", run.stderr)
			}
		})
	}
}

// TestNativeTryExceptOrdering pins handler ordering, bare except, else on
// normal completion only, tuple targets and nested handlers.
func TestNativeTryExceptOrdering(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "first matching handler wins",
			source: `def classify(value):
    try:
        if value == 1:
            raise ValueError("v")
        if value == 2:
            raise KeyError("k")
        return "none"
    except KeyError:
        return "key"
    except ValueError:
        return "value"

print(classify(1), classify(2), classify(0))
`,
			want: "value key none\n",
		},
		{
			name: "else only on success",
			source: `def f(ok):
    try:
        if not ok:
            raise ValueError
        result = "try"
    except ValueError:
        result = "except"
    else:
        result = "else"
    return result

print(f(True), f(False))
`,
			want: "else except\n",
		},
		{
			name: "else does not run on return",
			source: `def f():
    try:
        return "try"
    except ValueError:
        return "except"
    else:
        return "else"

print(f())
`,
			want: "try\n",
		},
		{
			name: "bare except last",
			source: `try:
    raise RuntimeError("boom")
except ValueError:
    print("wrong")
except:
    print("bare")
`,
			want: "bare\n",
		},
		{
			name: "tuple target",
			source: `try:
    raise KeyError("k")
except (ValueError, KeyError) as exc:
    print(type(exc).__name__, exc.args[0])
`,
			want: "KeyError k\n",
		},
		{
			name: "tuple target non-exception",
			source: `try:
    try:
        raise ValueError("x")
    except (ValueError, 42):
        print("caught")
except TypeError as exc:
    print(str(exc))
`,
			want: "catching classes that do not inherit from BaseException is not allowed\n",
		},
		{
			name: "nested handlers",
			source: `events = []
try:
    try:
        raise KeyError("inner")
    except ValueError:
        events.append("wrong")
except KeyError as exc:
    events.append("outer " + str(exc))
print(events)
`,
			want: "[\"outer 'inner'\"]\n",
		},
		{
			name: "reraise from nested handler keeps the outer exception",
			source: `def f():
    try:
        try:
            raise ValueError("outer")
        except ValueError:
            try:
                raise TypeError("inner")
            except TypeError:
                pass
            raise
    except ValueError as exc:
        return "reraised " + str(exc)

print(f())
`,
			want: "reraised outer\n",
		},
		{
			name: "reraise preserves explicit cause",
			source: `try:
    raise ValueError("inner")
except ValueError as inner:
    try:
        raise TypeError("outer") from inner
    except TypeError as outer:
        try:
            raise outer
        except TypeError as again:
            print(again.__cause__ is inner)
`,
			want: "True\n",
		},
		{
			name: "else failure propagates",
			source: `try:
    try:
        pass
    except ValueError:
        print("wrong")
    else:
        raise ValueError("from else")
except ValueError as exc:
    print("outer", exc)
`,
			want: "outer from else\n",
		},
		{
			name: "handler type failure propagates",
			source: `def f():
    try:
        raise ValueError("x")
    except MissingName:
        print("wrong")

try:
    f()
except NameError as exc:
    print("type expr", str(exc))
`,
			want: "type expr name 'MissingName' is not defined\n",
		},
		{
			name: "bare raise re-raises the same object",
			source: `original = ValueError("same")
try:
    try:
        raise original
    except ValueError:
        raise
except ValueError as exc:
    print(exc is original, exc)
`,
			want: "True same\n",
		},
		{
			name: "handler raises new exception",
			source: `try:
    try:
        raise ValueError("inner")
    except ValueError:
        raise RuntimeError("outer")
except RuntimeError as exc:
    print(type(exc).__name__, exc)
`,
			want: "RuntimeError outer\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q", run.stdout, test.want)
			}
			if run.stderr != "" {
				t.Errorf("stderr = %q, want empty", run.stderr)
			}
		})
	}
}

// TestNativeExceptNameCleanup covers CPython's unbinding of `except E as name`
// after the clause: normal completion, raise, return, break and continue all
// leave the name unbound.
func TestNativeExceptNameCleanup(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "normal completion",
			source: `def f():
    try:
        raise ValueError("x")
    except ValueError as exc:
        print("bound", exc)
    try:
        print(str(exc))
    except UnboundLocalError:
        print("unbound")

f()
`,
			want: "bound x\nunbound\n",
		},
		{
			name: "handler raises",
			source: `def f():
    try:
        try:
            raise ValueError("a")
        except ValueError as exc:
            raise TypeError("b")
    except TypeError:
        pass
    try:
        print(str(exc))
    except UnboundLocalError:
        print("unbound")

f()
`,
			want: "unbound\n",
		},
		{
			name: "return",
			source: `def f():
    try:
        raise ValueError("x")
    except ValueError as exc:
        return type(exc).__name__

print(f())
`,
			want: "ValueError\n",
		},
		{
			name: "break",
			source: `def f():
    for _ in range(2):
        try:
            raise ValueError
        except ValueError as exc:
            break
    try:
        print(str(exc))
    except UnboundLocalError:
        print("unbound")

f()
`,
			want: "unbound\n",
		},
		{
			name: "continue",
			source: `def f():
    for _ in range(1):
        try:
            raise ValueError
        except ValueError as exc:
            continue
    try:
        print(str(exc))
    except UnboundLocalError:
        print("unbound")

f()
`,
			want: "unbound\n",
		},
		{
			name: "module global cleared",
			source: `try:
    raise ValueError("x")
except ValueError as exc:
    print("bound", exc)
print(exc)
`,
			want: "bound x\n",
			// The print above does not run: the module-global name is unbound.
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if test.name == "module global cleared" {
				// An uncaught NameError is reported at the module boundary.
				if run.status != 1 {
					t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
				}
				if run.stdout != test.want {
					t.Errorf("stdout = %q, want %q", run.stdout, test.want)
				}
				if !strings.Contains(run.stderr, "NameError: name 'exc' is not defined") {
					t.Errorf("stderr = %q, want the unbound-global NameError", run.stderr)
				}
				return
			}
			if run.status != 0 {
				t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q", run.stdout, test.want)
			}
			if run.stderr != "" {
				t.Errorf("stderr = %q, want empty", run.stderr)
			}
		})
	}
}

// TestNativeExceptInvalidTarget keeps the dynamic TypeError from except clauses
// that name a non-exception class, and proves it is catchable.
func TestNativeExceptInvalidTarget(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Plain:
    pass

try:
    try:
        raise ValueError("x")
    except Plain:
        print("wrong")
except TypeError as exc:
    print(str(exc))
`)
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
	want := "catching classes that do not inherit from BaseException is not allowed\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativeBuiltinExceptionConstructionUnchanged guards the P7.12 behaviour
// through the P7.14 class bridge: built-in classes stay positional-only,
// interns, and render str/repr as before.
func TestNativeBuiltinExceptionConstructionUnchanged(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `print(repr(ValueError))
print(str(ValueError("x")))
print(repr(ValueError("x")))
print(ValueError("a", 2).args)
print(ValueError is ValueError)
print(type(ValueError("x")) is ValueError)
try:
    raise ValueError("x", "y")
except ValueError as exc:
    print(exc.args, str(exc), repr(exc))
`)
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
	want := "<class 'ValueError'>\nx\nValueError('x')\n('a', 2)\nTrue\nTrue\n('x', 'y') ('x', 'y') ValueError('x', 'y')\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}
