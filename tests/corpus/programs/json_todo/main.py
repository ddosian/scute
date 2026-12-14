"""A small task board round-tripped through JSON.

Loads an embedded JSON document, filters/updates tasks, computes priority
statistics, serialises with canonical options and reports malformed input.
"""

import json

DOCUMENT = "\n".join([
    "{",
    '  "project": "compiler",',
    '  "sprint": 7,',
    '  "tasks": [',
    '    {"id": 1, "title": "Finish parser", "points": 3, "done": true, "tags": ["frontend"]},',
    '    {"id": 2, "title": "Add descriptors", "points": 5, "done": true, "tags": ["runtime"]},',
    '    {"id": 3, "title": "Corpus expansion", "points": 2, "done": false, "tags": ["tests"]},',
    '    {"id": 4, "title": "Async generator edges", "points": 5, "done": false, "tags": ["runtime", "tests"]}',
    "  ],",
    '  "metadata": {"owner": "core", "labels": {"level": "alpha", "active": true}}',
    "}",
])

board = json.loads(DOCUMENT)
print("project:", board["project"], "sprint:", board["sprint"])
print("task count:", len(board["tasks"]))
print("metadata labels:", json.dumps(board["metadata"]["labels"], sort_keys=True))

open_tasks = []
done_tasks = []
for task in board["tasks"]:
    if task["done"]:
        done_tasks.append(task)
    else:
        open_tasks.append(task)

print("open:", len(open_tasks), "done:", len(done_tasks))
for task in open_tasks:
    print(f"  #{task['id']} {task['title']} ({task['points']} pts) tags={task['tags']}")

# Add a task and complete one existing task.
next_id = max(task["id"] for task in board["tasks"]) + 1
new_task = {
    "id": next_id,
    "title": "Document boundaries",
    "points": 2,
    "done": False,
    "tags": ["docs"],
}
board["tasks"].append(new_task)
for task in board["tasks"]:
    if task["id"] == 3:
        task["done"] = True
        task["points"] = 3

by_points = {}
for task in board["tasks"]:
    key = str(task["points"])
    if key not in by_points:
        by_points[key] = []
    by_points[key].append(task["title"])
print("by points:")
for key in sorted(by_points):
    print(f"  {key}: {by_points[key]}")

remaining_points = sum(task["points"] for task in board["tasks"] if not task["done"])
completed_points = sum(task["points"] for task in board["tasks"] if task["done"])
print("points remaining/completed:", remaining_points, completed_points)

canonical = json.dumps(board, sort_keys=True, separators=(",", ":"))
print("canonical length:", len(canonical))
print("canonical head:", canonical[:72])

pretty = json.dumps(board, indent=2, sort_keys=True)
print("pretty lines:", len(pretty.split("\n")))
restored = json.loads(canonical)
print("round trip equal:", restored == board)
print("restored task ids:", [task["id"] for task in restored["tasks"]])

unicode_doc = json.loads('{"label": "\\u0041\\u00e9", "value": 1.5, "ok": false}')
print("unicode:", unicode_doc["label"], unicode_doc["value"], unicode_doc["ok"])

try:
    json.loads('{"project": "compiler", "tasks": [1, 2,}')
except json.JSONDecodeError as error:
    print("decode error:", error.msg, "at", error.pos)
print("pretty preview:")
for line in pretty.split("\n")[:5]:
    print(" ", line)
