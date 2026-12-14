"""Shortest path through an embedded ASCII maze with breadth-first search.

The grid is parsed into characters, BFS records predecessors, and the path is
drawn back onto a copy of the grid. A blocked variant verifies unreachable
handling.
"""

from collections import deque

MAZE = [
    "#########",
    "#S..#...#",
    "#.#.#.#.#",
    "#.#...#.#",
    "#.#####.#",
    "#.......#",
    "#.#.###.#",
    "#...#..E#",
    "#########",
]

DIRECTIONS = [(-1, 0), (1, 0), (0, -1), (0, 1)]


def find_marker(grid, marker):
    for row in range(len(grid)):
        for col in range(len(grid[row])):
            if grid[row][col] == marker:
                return (row, col)
    return None


def inside(grid, row, col):
    return 0 <= row < len(grid) and 0 <= col < len(grid[row])


def shortest_path(grid, start, goal):
    queue = deque([start])
    previous = {start: None}
    visited = [start]
    while queue:
        row, col = queue.popleft()
        if (row, col) == goal:
            break
        for drow, dcol in DIRECTIONS:
            nxt = (row + drow, col + dcol)
            if not inside(grid, nxt[0], nxt[1]):
                continue
            if grid[nxt[0]][nxt[1]] == "#" or nxt in previous:
                continue
            previous[nxt] = (row, col)
            queue.append(nxt)
            visited.append(nxt)
    if goal not in previous:
        return None, visited
    path = []
    node = goal
    while node is not None:
        path.append(node)
        node = previous[node]
    path.reverse()
    return path, visited


def render(grid, path):
    canvas = [list(row) for row in grid]
    for row, col in path:
        if canvas[row][col] == ".":
            canvas[row][col] = "*"
    return ["".join(row) for row in canvas]


start = find_marker(MAZE, "S")
goal = find_marker(MAZE, "E")
print("start:", start, "goal:", goal)
path, visited = shortest_path(MAZE, start, goal)
print("reachable:", path is not None)
print("steps:", len(path) - 1)
print("visited cells:", len(visited))

if path is not None:
    print("first steps:", path[:5])
    print("last steps:", path[-4:])
    for row in render(MAZE, path):
        print(row)
    directions = []
    for index in range(1, len(path)):
        dr = path[index][0] - path[index - 1][0]
        dc = path[index][1] - path[index - 1][1]
        if dr == -1:
            directions.append("U")
        elif dr == 1:
            directions.append("D")
        elif dc == -1:
            directions.append("L")
        else:
            directions.append("R")
    print("moves:", "".join(directions))

blocked = [list(row) for row in MAZE]
blocked[5][4] = "#"
blocked[5][5] = "#"
blocked = ["".join(row) for row in blocked]
blocked_path, blocked_visited = shortest_path(blocked, start, goal)
print("blocked reachable:", blocked_path is not None)
print("blocked visited:", len(blocked_visited))

# BFS distance table from start, ignoring the goal marker.
distances = {start: 0}
queue = deque([start])
while queue:
    row, col = queue.popleft()
    for drow, dcol in DIRECTIONS:
        nxt = (row + drow, col + dcol)
        if not inside(blocked, nxt[0], nxt[1]):
            continue
        if blocked[nxt[0]][nxt[1]] == "#" or nxt in distances:
            continue
        distances[nxt] = distances[(row, col)] + 1
        queue.append(nxt)
print("blocked max distance:", max(distances.values()))
print("corner distance:", distances.get(goal, -1))
