"""Explicit and implicit line continuation in every bracket kind."""

explicit = 1 + \
    2 + \
    3

explicit_in_parens = (1 + \
    2)

implicit_paren = (
    1
    + 2
    + 3
)

implicit_list = [
    1,
    2,
    3,
]

implicit_dict = {
    "a": 1,
    "b": 2,
}

implicit_set = {
    1,
    2,
    3,
}

implicit_call = max(
    1,
    2,
)

implicit_subscript = [
    10,
    20,
    30,
][
    0
]

nested = (
    [
        {
            "key": (
                1
            ),
        }
    ]
)
