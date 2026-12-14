"""Task records."""

from .util import slugify


class Task:
    def __init__(self, task_id, title, priority):
        self.id = task_id
        self.title = title
        self.priority = priority
        self.done = False

    def mark_done(self):
        self.done = True

    def slug(self):
        return slugify(self.title)

    def __repr__(self):
        state = "done" if self.done else "open"
        return f"Task({self.id}, {self.title!r}, priority={self.priority}, {state})"
