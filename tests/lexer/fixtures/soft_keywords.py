"""Soft keywords stay ordinary names to the tokenizer."""

value = 1

match value:
    case 1:
        result = "one"
    case [x, *rest]:
        result = (x, rest)
    case {"key": item} if item > 0:
        result = item
    case _:
        result = None

type Alias = tuple[int, ...]
type Generic[T] = list[T]

_ = 1
match = 2
case = 3
type = 4
