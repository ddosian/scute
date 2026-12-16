"""File I/O: open() and the file context-manager protocol."""

with open("data.txt") as handle:
    print(handle.read().strip())
