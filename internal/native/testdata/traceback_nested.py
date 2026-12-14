"""Uncaught exception through nested calls (P7.16 traceback fixture)."""


def divide(a, b):
    return a / b


def middle(value):
    return divide(10, value)


def outer():
    middle(0)


outer()
