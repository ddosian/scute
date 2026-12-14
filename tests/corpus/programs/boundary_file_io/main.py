"""Boundary: file I/O is not part of the supported standard-library surface; open() fails explicitly."""

with open("data.txt") as handle:
    print(handle.read().strip())
