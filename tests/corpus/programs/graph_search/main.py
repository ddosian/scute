"""Graph algorithms over a small directed graph.

Breadth-first distances, depth-first reachability, a topological order and a
cycle check. Neighbour iteration is sorted so output never depends on set or
dict order.
"""

from collections import deque

GRAPH = {
    "build": ["test", "lint"],
    "test": ["package"],
    "lint": ["package"],
    "package": ["deploy"],
    "deploy": [],
    "docs": ["package"],
}

print("nodes:", len(GRAPH))
for node in sorted(GRAPH):
    print(f"  {node} -> {' '.join(sorted(GRAPH[node]))}")


def bfs(start):
    distances = {start: 0}
    queue = deque([start])
    while queue:
        node = queue.popleft()
        for neighbour in sorted(GRAPH[node]):
            if neighbour not in distances:
                distances[neighbour] = distances[node] + 1
                queue.append(neighbour)
    return distances


def dfs(start, seen, order):
    if start in seen:
        return
    seen[start] = True
    for neighbour in sorted(GRAPH[start]):
        dfs(neighbour, seen, order)
    order.append(start)


distances = bfs("build")
print("bfs from build:")
for node in sorted(distances):
    print(f"  {node}: {distances[node]}")

seen = {}
order = []
dfs("build", seen, order)
print("dfs postorder:", order)
print("reachable:", len(seen))

# Kahn's algorithm with a sorted ready list keeps the order deterministic.
indegree = {}
for node in GRAPH:
    indegree[node] = 0
for node in GRAPH:
    for neighbour in GRAPH[node]:
        indegree[neighbour] += 1

ready = []
for node in sorted(GRAPH):
    if indegree[node] == 0:
        ready.append(node)

topological = []
while ready:
    ready.sort()
    node = ready.pop(0)
    topological.append(node)
    for neighbour in sorted(GRAPH[node]):
        indegree[neighbour] -= 1
        if indegree[neighbour] == 0:
            ready.append(neighbour)

print("topological:", topological)
print("all scheduled:", len(topological) == len(GRAPH))


def find_cycle():
    state = {}
    path = []

    def visit(node):
        if state.get(node) == 1:
            return True
        if state.get(node) == 2:
            return False
        state[node] = 1
        path.append(node)
        for neighbour in sorted(GRAPH[node]):
            if visit(neighbour):
                return True
        path.pop()
        state[node] = 2
        return False

    for node in sorted(GRAPH):
        if visit(node):
            return True
    return False


print("cycle:", find_cycle())

GRAPH["deploy"].append("build")
print("cycle after adding deploy -> build:", find_cycle())
