"""Expense tracker built from a multi-module package with relative imports.

The package separates errors, record models, the ledger and reporting. The
entry point records valid and invalid expenses, checks a budget and prints a
deterministic summary.
"""

from expenses import Expense, InvalidAmount, Ledger, summarize
from expenses.errors import ExpenseError
from expenses.models import format_cents


ledger = Ledger(budget_cents=12000)
entries = [
    Expense("travel", 4500, "train tickets"),
    Expense("meals", 1825, "team lunch"),
    Expense("supplies", 799, "notebooks"),
    Expense("travel", 2300, "hotel deposit"),
    Expense("software", 15000, "annual licence"),
]

for expense in entries:
    try:
        ledger.add(expense)
        print("recorded:", expense)
    except InvalidAmount as error:
        print("rejected:", error)
    except ExpenseError as error:
        print("expense error:", error)

print("count:", len(ledger))
print("total:", format_cents(ledger.total_cents))
print("remaining:", format_cents(ledger.remaining_cents()))
print("over budget:", ledger.over_budget())

print("by category:")
for category in sorted(ledger.by_category()):
    amount = ledger.by_category()[category]
    print(f"  {category}: {format_cents(amount)} ({ledger.share(category):.1f}%)")

for line in summarize(ledger):
    print(" ", line)

try:
    ledger.add(Expense("meals", -100, "bad value"))
except InvalidAmount as error:
    print("negative rejected:", error)

try:
    ledger.remove(99)
except LookupError as error:
    print("missing id:", error)

try:
    summary_expense = Expense("", 100, "missing category")
    ledger.add(summary_expense)
except InvalidAmount as error:
    print("empty category rejected:", error)

print("isinstance:", isinstance(ledger, Ledger), isinstance(entries[0], Expense))
print("budget:", format_cents(ledger.budget_cents))
print("largest category:", ledger.largest_category())
print("mro:", [cls.__name__ for cls in InvalidAmount.__mro__])
