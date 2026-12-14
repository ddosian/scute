"""try/except/else semantics and user exception classes (P7.14)."""


class AppError(Exception):
    pass


class NotFound(AppError):
    pass


class BadRequest(AppError):
    def __init__(self, code):
        super().__init__("bad code " + str(code))
        self.code = code


def classify(value):
    try:
        if value == 0:
            raise NotFound("zero")
        if value == 1:
            raise BadRequest(400)
        if value == 2:
            raise KeyError("two")
        return "ok"
    except KeyError:
        return "key"
    except NotFound:
        return "notfound"
    except AppError as exc:
        return "app " + str(exc) + " " + str(exc.code)
    else:
        return "else"


print(classify(0), classify(1), classify(2), classify(3))


def else_runs_only_on_success():
    try:
        return "try"
    except ValueError:
        return "except"
    else:
        return "else"


print(else_runs_only_on_success())


def tuple_target():
    try:
        raise NotFound("missing")
    except (ValueError, NotFound, KeyError) as exc:
        return type(exc).__name__ + " " + str(exc)


print(tuple_target())


def base_catches():
    try:
        raise BadRequest(7)
    except BaseException as exc:
        return type(exc).__name__ + " " + str(exc)


print(base_catches())


def bare_reraise():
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


print(bare_reraise())


def binding_cleared():
    try:
        raise ValueError("x")
    except ValueError as exc:
        print("bound", exc)
    try:
        print(str(exc))
    except UnboundLocalError:
        print("cleared")


binding_cleared()


def binding_cleared_on_raise():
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
        print("cleared on raise")


binding_cleared_on_raise()


def binding_cleared_on_break():
    for _ in range(2):
        try:
            raise ValueError
        except ValueError as exc:
            break
    try:
        print(str(exc))
    except UnboundLocalError:
        print("cleared on break")


binding_cleared_on_break()


def binding_cleared_on_continue():
    for _ in range(1):
        try:
            raise ValueError
        except ValueError as exc:
            continue
    try:
        print(str(exc))
    except UnboundLocalError:
        print("cleared on continue")


binding_cleared_on_continue()


def binding_cleared_on_return():
    try:
        raise ValueError
    except ValueError as exc:
        return type(exc).__name__


print(binding_cleared_on_return())


def nested_finally():
    events = []
    try:
        try:
            raise KeyError("inner")
        finally:
            events.append("finally")
    except KeyError as exc:
        events.append("caught " + str(exc))
    return events


print(nested_finally())


def bare_except():
    try:
        raise RuntimeError("anything")
    except:
        return "bare"


print(bare_except())

exc = NotFound("top")
print(exc.args)
print(repr(exc))
print(isinstance(exc, AppError), isinstance(exc, NotFound), isinstance(exc, ValueError))
print(issubclass(NotFound, AppError), issubclass(AppError, Exception))
print(type(exc).__name__)

try:
    raise exc
except AppError as caught:
    print(caught is exc)
