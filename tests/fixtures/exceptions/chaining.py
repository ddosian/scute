"""Implicit context, explicit cause, suppression and add_note."""

try:
    try:
        raise ValueError("inner")
    except ValueError as original:
        raise TypeError("outer")
except TypeError as exc:
    print("context", type(exc.__context__).__name__, str(exc.__context__))
    print("cause", exc.__cause__, "suppress", exc.__suppress_context__)

try:
    try:
        raise ValueError("inner")
    except ValueError:
        raise TypeError("outer") from None
except TypeError as exc:
    print("from none", exc.__cause__, exc.__suppress_context__, type(exc.__context__).__name__)

first = ValueError("first")
try:
    try:
        raise first
    except ValueError:
        raise RuntimeError("second") from first
except RuntimeError as exc:
    print("cause set", exc.__cause__ is first, exc.__suppress_context__)

def callee():
    raise KeyError("deep")

try:
    try:
        raise ValueError("handled")
    except ValueError:
        callee()
except KeyError as exc:
    print("callee context", type(exc.__context__).__name__)

try:
    try:
        raise ValueError("handled")
    except ValueError:
        pass
    try:
        raise KeyError("later")
    except KeyError as exc:
        print("clean", exc.__context__)
except KeyError:
    pass

try:
    try:
        raise ValueError("flight")
    finally:
        raise TypeError("finally")
except TypeError as exc:
    print("finally context", type(exc.__context__).__name__)

note = ValueError("noted")
note.add_note("first note")
note.add_note("second note")
print("notes", note.__notes__)
print("str", str(note))
print("repr", repr(note))
print("missing", getattr(ValueError("plain"), "__notes__", "missing"))
try:
    note.add_note(7)
except TypeError as exc:
    print("non-str", type(exc).__name__)

manual = ValueError("manual")
manual.__notes__ = ["seed"]
manual.add_note("grown")
print("manual", manual.__notes__)
