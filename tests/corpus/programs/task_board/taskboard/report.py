"""Human-readable task-board reports."""

from .models import Task
from .util import truncate


def summary(store):
    total = len(store)
    pending = store.open_tasks()
    done = total - len(pending)
    lines = [f"{total} tasks: {done} done, {len(pending)} open"]

    ranked = []
    for task in pending:
        ranked.append((task.priority, task.id, task.title))
    ranked.sort()

    for priority, task_id, title in ranked:
        lines.append(f"P{priority} #{task_id} {truncate(title, 24)}")
    return lines


def overview(tasks):
    counts = {}
    for task in tasks:
        counts[task.priority] = counts.get(task.priority, 0) + 1
    return counts
