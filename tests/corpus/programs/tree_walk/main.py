"""Lazy traversal and reporting over a nested project tree.

Directory nodes are dictionaries with sorted children. Recursive generators
yield file paths with `yield from`; filters, pruning and a manually closed
traversal show lazy consumption and cleanup.
"""

TREE = {
    "name": "project",
    "children": {
        "src": {
            "name": "src",
            "children": {
                "parser.py": {"name": "parser.py", "size": 4200},
                "lexer.py": {"name": "lexer.py", "size": 3100},
                "native.py": {"name": "native.py", "size": 8900},
            },
        },
        "tests": {
            "name": "tests",
            "children": {
                "test_lexer.py": {"name": "test_lexer.py", "size": 1500},
                "test_parser.py": {"name": "test_parser.py", "size": 1800},
                "fixtures": {
                    "name": "fixtures",
                    "children": {
                        "basic.py": {"name": "basic.py", "size": 220},
                        "edge.py": {"name": "edge.py", "size": 340},
                    },
                },
            },
        },
        "README.md": {"name": "README.md", "size": 900},
    },
}


def walk(node, prefix=""):
    for name in sorted(node["children"]):
        child = node["children"][name]
        path = prefix + name
        if "children" in child:
            yield from walk(child, path + "/")
        else:
            yield (path, child["size"])


def with_extension(root, suffix):
    for path, size in walk(root):
        if path.endswith(suffix):
            yield (path, size)


def at_least(root, threshold):
    for path, size in walk(root):
        if size >= threshold:
            yield (path, size)


def directory_size(node):
    if "children" not in node:
        return node["size"]
    total = 0
    for name in sorted(node["children"]):
        total += directory_size(node["children"][name])
    return total


def find(root, target):
    for path, size in walk(root):
        if path == target:
            return size
    return None


def count_up_to(root, limit):
    seen = 0
    for path, size in walk(root):
        if seen >= limit:
            return seen
        yield (path, size)
        seen += 1
    return seen


all_files = list(walk(TREE))
print("file count:", len(all_files))
print("total bytes:", sum(size for path, size in all_files))
print("python files:")
for path, size in with_extension(TREE, ".py"):
    print(f"  {path} ({size})")
print("large files:")
for path, size in at_least(TREE, 1500):
    print(f"  {path} = {size}")
print("largest:", sorted([(size, path) for path, size in all_files])[-1])
print("smallest:", sorted([(size, path) for path, size in all_files])[0])
print("directory sizes:")
for name in sorted(TREE["children"]):
    print(f"  {name}: {directory_size(TREE['children'][name])}")
print("find edge.py:", find(TREE, "tests/fixtures/edge.py"))
print("find missing.py:", find(TREE, "missing.py"))

python_bytes = sum(size for path, size in with_extension(TREE, ".py"))
print("python share:", f"{100.0 * python_bytes / sum(size for path, size in all_files):.1f}%")

limited = []
gen = count_up_to(TREE, 2)
for item in gen:
    limited.append(item)
print("first two lazy:", limited)
print("generator stopped:", gen.gi_suspended)

events = []


def audited(node):
    try:
        yield from walk(node)
    finally:
        events.append("closed")


audit = audited(TREE)
print("audit first:", next(audit))
audit.close()
print("audit events:", events)

def drain(node):
    total = 0
    for path, size in walk(node):
        total += size
    return total


print("drained total:", drain(TREE))
print("recreated list count:", len(list(walk(TREE))))
