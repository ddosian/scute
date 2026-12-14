"""In-memory task storage with explicit failure modes."""

from .models import Task


class TaskStore:
    def __init__(self):
        self.tasks = {}
        self.next_id = 1

    def add(self, title, priority, task_id=None):
        if task_id is None:
            task_id = self.next_id
        if task_id in self.tasks:
            raise ValueError("duplicate task id: " + str(task_id))
        task = Task(task_id, title, priority)
        self.tasks[task_id] = task
        if task_id >= self.next_id:
            self.next_id = task_id + 1
        return task

    def complete(self, task_id):
        if task_id not in self.tasks:
            raise LookupError("no such task: " + str(task_id))
        task = self.tasks[task_id]
        task.mark_done()
        return task

    def open_tasks(self):
        pending = []
        for task_id in sorted(self.tasks):
            task = self.tasks[task_id]
            if not task.done:
                pending.append(task)
        return pending

    def __len__(self):
        return len(self.tasks)
