"""Expense records and small formatting helpers."""

from .errors import InvalidAmount


def format_cents(cents):
    sign = "-" if cents < 0 else ""
    value = abs(cents)
    remainder = value % 100
    cents_text = str(remainder) if remainder >= 10 else "0" + str(remainder)
    return f"{sign}{value // 100}.{cents_text}"


class Expense:
    def __init__(self, category, amount_cents, note=""):
        if category.strip() == "":
            raise InvalidAmount("category must not be empty")
        if amount_cents <= 0:
            raise InvalidAmount("amount must be positive")
        self.category = category.strip().lower()
        self.amount_cents = amount_cents
        self.note = note

    def __repr__(self):
        return f"Expense({self.category!r}, {self.amount_cents}, {self.note!r})"

    def __eq__(self, other):
        return (
            isinstance(other, Expense)
            and self.category == other.category
            and self.amount_cents == other.amount_cents
            and self.note == other.note
        )
