"""Ledger storing expenses, category totals and a budget."""

from .errors import ExpenseError
from .models import Expense


class Ledger:
    def __init__(self, budget_cents=0):
        if budget_cents < 0:
            raise ExpenseError("budget must not be negative")
        self.budget_cents = budget_cents
        self.records = []
        self.next_id = 1

    def add(self, expense):
        if not isinstance(expense, Expense):
            raise ExpenseError("only Expense instances can be added")
        entry_id = self.next_id
        self.next_id += 1
        self.records.append((entry_id, expense))
        return entry_id

    def remove(self, entry_id):
        for index in range(len(self.records)):
            if self.records[index][0] == entry_id:
                removed = self.records.pop(index)
                return removed[1]
        raise LookupError("no expense with id " + str(entry_id))

    @property
    def total_cents(self):
        total = 0
        for entry_id, expense in self.records:
            total += expense.amount_cents
        return total

    def remaining_cents(self):
        return self.budget_cents - self.total_cents

    def over_budget(self):
        return self.total_cents > self.budget_cents

    def by_category(self):
        totals = {}
        for entry_id, expense in self.records:
            totals[expense.category] = totals.get(expense.category, 0) + expense.amount_cents
        return totals

    def largest_category(self):
        totals = self.by_category()
        if len(totals) == 0:
            return None
        ranked = []
        for category in totals:
            ranked.append((totals[category], category))
        ranked.sort()
        return ranked[-1][1]

    def share(self, category):
        total = self.total_cents
        if total == 0:
            return 0.0
        return 100.0 * self.by_category().get(category, 0) / total

    def __len__(self):
        return len(self.records)
