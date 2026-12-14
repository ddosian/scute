"""A small in-memory task board.

The entry point imports the `taskboard` package, which uses relative imports
between its modules and a nested `util` subpackage. It demonstrates packages,
re-exports, custom exceptions and deterministic reporting.
"""

from taskboard import Task, TaskStore, summary
from taskboard.util import slugify, truncate

store = TaskStore()
task1 = store.add("Write close-out report", 2)
task2 = store.add("Run real-world corpus", 1)
task3 = store.add("Review unsupported surface", 2)
task4 = store.add("Update the roadmap", 3)

print("created:", task1.id, task2.id, task3.id, task4.id)
print("open:", len(store.open_tasks()))
print("task:", task1)
print("slug:", slugify("Write close-out report!"))
print("truncated:", truncate("A deliberately long task title for the board", 20))

store.complete(task2.id)
store.complete(task1.id)
print("completed:", task2.done, task1.done)
print("open after completion:", len(store.open_tasks()))

try:
    store.complete(99)
except LookupError as error:
    print("missing task:", error)

try:
    store.add("Duplicate work", 1, task_id=1)
except ValueError as error:
    print("duplicate id:", error)

print("summary:")
for line in summary(store):
    print(" ", line)

print("pending titles:")
for task in store.open_tasks():
    print(" ", task.id, task.title, task.priority)
