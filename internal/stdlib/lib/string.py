# string -- pinned pure-Python subset for Scute (P11.03).
#
# Supported: the CPython 3.12 character-class constants whitespace,
# ascii_lowercase, ascii_uppercase, ascii_letters, digits, hexdigits,
# octdigits, punctuation and printable, plus capwords(s, sep=None).
#
# Divergence from CPython 3.12: capwords() implements ASCII capitalization.
# A non-ASCII code point is rejected with NotImplementedError instead of being
# case-mapped by a Unicode table, because Scute has no Unicode case tables.
# The constants are byte-identical to CPython 3.12.
#
# Formatter and Template are absent from this subset, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError.  There is no host-stdlib fallback.

whitespace = " \t\n\r\x0b\x0c"
ascii_lowercase = "abcdefghijklmnopqrstuvwxyz"
ascii_uppercase = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
ascii_letters = ascii_lowercase + ascii_uppercase
digits = "0123456789"
hexdigits = digits + "abcdef" + "ABCDEF"
octdigits = "01234567"
punctuation = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"
printable = digits + ascii_letters + punctuation + whitespace


def _capitalize(text):
    result = []
    first = True
    for character in text:
        if character > "\x7f":
            raise NotImplementedError("string.capwords supports only ASCII input")
        if first:
            first = False
            position = ascii_lowercase.find(character)
            if position >= 0:
                result.append(ascii_uppercase[position])
            else:
                result.append(character)
        else:
            position = ascii_uppercase.find(character)
            if position >= 0:
                result.append(ascii_lowercase[position])
            else:
                result.append(character)
    return "".join(result)


def capwords(s, sep=None):
    if sep is None:
        joiner = " "
        words = s.split()
    else:
        if sep == "":
            raise ValueError("empty separator")
        joiner = sep
        words = s.split(sep)
    result = []
    for word in words:
        result.append(_capitalize(word))
    return joiner.join(result)
