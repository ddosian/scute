"""Custom exception classes participate in matching through inheritance."""


class AppError(Exception):
    pass


class NotFound(AppError):
    pass


def lookup(key):
    raise NotFound(key)


try:
    lookup("missing")
except AppError as exc:
    print(type(exc).__name__, exc)

try:
    lookup("again")
except ValueError:
    print("wrong handler")
except NotFound as exc:
    print("caught", exc)
