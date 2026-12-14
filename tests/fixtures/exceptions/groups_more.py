"""Exception groups: attributes, nesting, splitting and residuals."""

group = ExceptionGroup("g", [ValueError("a"), TypeError("b")])
print(isinstance(group, BaseExceptionGroup), isinstance(group, ExceptionGroup))
print(isinstance(group, Exception), type(group).__name__)
print(group.message, len(group.exceptions), type(group.exceptions).__name__)
print(str(group))
print(repr(group))

base = BaseExceptionGroup("base", [SystemExit(1), ValueError("v")])
print(type(base).__name__, str(base), isinstance(base, ExceptionGroup), isinstance(base, Exception))
promoted = BaseExceptionGroup("promoted", [ValueError("v")])
print(type(promoted).__name__)
same = ValueError("a")
print(ExceptionGroup("g", [same]) == ExceptionGroup("g", [same]))

try:
    ExceptionGroup("g", [])
except ValueError as exc:
    print("empty", exc)
try:
    ExceptionGroup("g", [1])
except ValueError as exc:
    print("item", exc)
try:
    ExceptionGroup("g", [SystemExit(1)])
except TypeError as exc:
    print("nest", exc)
try:
    ExceptionGroup(1, [ValueError()])
except TypeError as exc:
    print("message", exc)

try:
    try:
        raise ExceptionGroup("outer", [ExceptionGroup("inner", [ValueError("x"), TypeError("t")])])
    except* ValueError as exc:
        print("nested match", exc)
except ExceptionGroup as exc:
    print("nested rest", exc)

try:
    try:
        raise ExceptionGroup("g", [ValueError("a"), TypeError("b"), KeyError("k")])
    except* (ValueError, KeyError) as exc:
        print("tuple match", exc)
except ExceptionGroup as exc:
    print("tuple rest", len(exc.exceptions), type(exc.exceptions[0]).__name__)

try:
    try:
        raise ExceptionGroup("g", [ValueError("a"), TypeError("b")])
    except* ValueError:
        raise
except ExceptionGroup as exc:
    print("bare reraise", len(exc.exceptions), str(exc))

try:
    raise BaseExceptionGroup("b", [SystemExit(3), ValueError("v")])
except* ValueError as exc:
    print("base value", str(exc))
except* SystemExit as exc:
    print("base exit", str(exc))

try:
    try:
        raise ExceptionGroup("g", [ValueError("a")])
    except* ExceptionGroup:
        print("should not run")
except TypeError as exc:
    print("group target", exc)
