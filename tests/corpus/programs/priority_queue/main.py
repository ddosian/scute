"""A binary min-heap used to schedule deterministic batch jobs.

Tasks carry a priority, an insertion sequence and a duration. The heap breaks
priority ties by insertion order so the schedule is fully deterministic.
"""


class HeapEmpty(Exception):
    pass


class TaskHeap:
    def __init__(self):
        self.entries = []
        self.next_sequence = 0
        self.pushes = 0
        self.pops = 0

    def push(self, priority, name, duration):
        entry = (priority, self.next_sequence, name, duration)
        self.next_sequence += 1
        self.entries.append(entry)
        self.pushes += 1
        self._sift_up(len(self.entries) - 1)

    def pop(self):
        if not self.entries:
            raise HeapEmpty("heap is empty")
        top = self.entries[0]
        last = self.entries.pop()
        self.pops += 1
        if self.entries:
            self.entries[0] = last
            self._sift_down(0)
        return top

    def peek(self):
        if not self.entries:
            raise HeapEmpty("heap is empty")
        return self.entries[0]

    def __len__(self):
        return len(self.entries)

    def _sift_up(self, index):
        while index > 0:
            parent = (index - 1) // 2
            if self.entries[parent] <= self.entries[index]:
                break
            self.entries[parent], self.entries[index] = (
                self.entries[index],
                self.entries[parent],
            )
            index = parent

    def _sift_down(self, index):
        size = len(self.entries)
        while True:
            left = index * 2 + 1
            right = left + 1
            smallest = index
            if left < size and self.entries[left] < self.entries[smallest]:
                smallest = left
            if right < size and self.entries[right] < self.entries[smallest]:
                smallest = right
            if smallest == index:
                break
            self.entries[index], self.entries[smallest] = (
                self.entries[smallest],
                self.entries[index],
            )
            index = smallest


heap = TaskHeap()
jobs = [
    (5, "rebuild-index", 12),
    (1, "flush-journal", 4),
    (3, "send-emails", 20),
    (1, "rotate-logs", 2),
    (4, "compact-store", 15),
    (3, "refresh-cache", 8),
    (2, "backup-snapshot", 30),
]
for priority, name, duration in jobs:
    heap.push(priority, name, duration)
    top = heap.peek()
    print(f"pushed {name}: next is {top[2]} (priority {top[0]})")

print("heap size:", len(heap))
clock = 0
completed = []
while len(heap) > 0:
    priority, sequence, name, duration = heap.pop()
    start = clock
    clock += duration
    completed.append((name, priority, duration))
    print(f"run {name}: p={priority} seq={sequence} {start}->{clock}")

print("done:", len(completed), "total time:", clock)
print("order:", [name for name, priority, duration in completed])
print("stats:", heap.pushes, heap.pops, len(heap))

try:
    heap.pop()
except HeapEmpty as error:
    print("empty:", error)

# Check tie-breaking explicitly.
tie_heap = TaskHeap()
tie_heap.push(2, "first", 1)
tie_heap.push(2, "second", 1)
tie_heap.push(1, "urgent", 1)
results = []
while len(tie_heap) > 0:
    priority, sequence, name, duration = tie_heap.pop()
    results.append((priority, name))
print("tie order:", results)
