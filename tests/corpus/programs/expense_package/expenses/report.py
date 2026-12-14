"""Human-readable expense ledger report."""

from .models import format_cents


def summarize(ledger):
    lines = []
    total = ledger.total_cents
    lines.append(f"expenses: {len(ledger)} total={format_cents(total)}")
    lines.append(f"budget: {format_cents(ledger.budget_cents)} remaining={format_cents(ledger.remaining_cents())}")

    totals = ledger.by_category()
    for category in sorted(totals):
        count = 0
        for entry_id, expense in ledger.records:
            if expense.category == category:
                count += 1
        lines.append(f"{category}: {count} entries, {format_cents(totals[category])}")

    largest = ledger.largest_category()
    if largest is None:
        lines.append("no categories recorded")
    else:
        lines.append(f"largest category: {largest}")
    if ledger.over_budget():
        lines.append("status: over budget")
    else:
        lines.append("status: within budget")
    return lines


def notes_by_category(ledger):
    grouped = {}
    for entry_id, expense in ledger.records:
        if expense.category not in grouped:
            grouped[expense.category] = []
        grouped[expense.category].append(expense.note)
    return grouped
