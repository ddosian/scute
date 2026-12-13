"""Exception groups and except* splitting."""

try:
    raise ExceptionGroup("g", [ValueError("a"), TypeError("b")])
except* ValueError as exc:
    print("value", len(exc.exceptions), type(exc.exceptions[0]).__name__)
except* TypeError as exc:
    print("type", len(exc.exceptions), type(exc.exceptions[0]).__name__)

try:
    try:
        raise ExceptionGroup("g", [ValueError("a"), TypeError("b")])
    except* ValueError as exc:
        print("handled", exc)
except ExceptionGroup as exc:
    print("rest", len(exc.exceptions), type(exc.exceptions[0]).__name__)

try:
    raise ExceptionGroup("outer", [ExceptionGroup("inner", [ValueError("x")])])
except* ValueError as exc:
    print("nested", exc)
