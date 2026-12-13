"""Every non-f string prefix, quote style, escape and concatenation form."""

plain_double = "double quoted"
plain_single = 'single quoted'
raw_lower = r"raw\nnot a newline"
raw_upper = R'raw\tnot a tab'
unicode_lower = u"unicode prefixed"
unicode_upper = U'unicode prefixed'
bytes_lower = b"bytes\x41\n"
bytes_upper = B'bytes\101'
raw_bytes = rb"raw\bytes\n"
raw_bytes_alternate = br'raw\bytes'
raw_bytes_mixed_case = rB"raw\bytes"
raw_bytes_mixed_case_2 = Br'raw\bytes'

triple_double = """first line with "quotes" and '' pairs
second line"""
triple_single = '''first line with 'quotes' and "" pairs
second line'''
triple_raw = r"""raw \n stays literal
second line"""
triple_bytes = b"""bytes in a triple literal
second line"""

escapes = (
    "\a\b\f\n\r\t\v\\\'\""
    "\0\101\x41\u00e9\U0001F600\N{GREEK SMALL LETTER ALPHA}"
)

continued = "a backslash at the end of this line \
continues the literal"

adjacent = (
    "first"
    ' second'
    r" third"
)

adjacent_bytes = (
    b"first"
    rb" second"
)
