"""PEP 701 f-strings: nesting, format specs, conversions and multiline."""

name = "world"
width = 8
number = 42

simple = f"hello {name}"
nested = f"{f'{name}'}"
same_quotes = f"{f"{name}"}"
conversion = f"{name!s} {name!r} {name!a}"
debug = f"{name=}"
debug_spaced = f"{name = }"
debug_spec = f"{number=:04d}"
format_spec = f"{number:04d}"
nested_spec = f"{number:{width}d}"
nested_at_end = f"{number:{width}}"
nested_precision = f"{3.14159:{width}.{2}f}"
empty_spec = f"{number:}"
literal_braces = f"{{literal}} {name}"
raw = rf"raw {{braces}} {name} \n"
raw_upper = Rf'raw {name}'
escaped = f"tab\tnewline\nunicode\u00e9"
backslash_expression = f"{'\n'.join([name, name])}"

multiline = f"""alpha {name}
beta {number:>4}
omega"""

multiline_replacement = f"""start {
    name
} end"""
