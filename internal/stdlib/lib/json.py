# json -- pinned pure-Python subset for Scute (P7.32, extended P11.04).
#
# Supported: dumps, loads, dump, load, JSONDecodeError.
#
# dumps serialises dict, list, tuple, str, int, float, bool and None. The
# keyword arguments indent, separators, sort_keys and skipkeys follow CPython
# 3.12 for ASCII and non-ASCII input; ensure_ascii is accepted but cannot
# escape non-ASCII code points (see the divergence below). dump writes the
# dumps() text through fp.write and returns None; load reads fp.read() and
# passes the text to loads().
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * Non-ASCII characters are written as UTF-8 even when ensure_ascii is true.
#   There is no ord()/chr() to compute \uXXXX escapes, so affecting this
#   keyword would be a lie. ASCII output is byte-identical to CPython.
# * loads accepts \uXXXX escapes only up to U+00FF and rejects larger code
#   points, surrogate pairs and unknown escapes with JSONDecodeError. There is
#   no chr() to build arbitrary code points.
# * Numeric parsing goes through the documented int()/float() conversion
#   subset. Floats with more than 15 significant digits or an exponent outside
#   [-22, 22] raise ValueError instead of silently rounding twice.
# * The object_hook, object_pairs_hook, parse_float, parse_int, parse_constant
#   and cls hooks are not accepted; passing them is an explicit TypeError.
# * Circular references are reported after 200 nesting levels rather than by
#   object identity, because id() is not available.
# * Object keys must be str, int, float, bool or None; other key types raise
#   TypeError (or are skipped with skipkeys=True).
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

_DIGITS = "0123456789"
_HEX_DIGITS = "0123456789abcdefABCDEF"
_HEX_LOWER = "0123456789abcdef"
_WS = " \t\n\r"
_CONTROL = "\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f"
_LATIN1 = "\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x20\x21\x22\x23\x24\x25\x26\x27\x28\x29\x2a\x2b\x2c\x2d\x2e\x2f\x30\x31\x32\x33\x34\x35\x36\x37\x38\x39\x3a\x3b\x3c\x3d\x3e\x3f\x40\x41\x42\x43\x44\x45\x46\x47\x48\x49\x4a\x4b\x4c\x4d\x4e\x4f\x50\x51\x52\x53\x54\x55\x56\x57\x58\x59\x5a\x5b\x5c\x5d\x5e\x5f\x60\x61\x62\x63\x64\x65\x66\x67\x68\x69\x6a\x6b\x6c\x6d\x6e\x6f\x70\x71\x72\x73\x74\x75\x76\x77\x78\x79\x7a\x7b\x7c\x7d\x7e\x7f ¡¢£¤¥¦§¨©ª«¬­®¯°±²³´µ¶·¸¹º»¼½¾¿ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖ×ØÙÚÛÜÝÞßàáâãäåæçèéêëìíîïðñòóôõö÷øùúûüýþÿ"


class JSONDecodeError(ValueError):
    def __init__(self, message, document, position):
        super().__init__(message)
        self.msg = message
        self.doc = document
        self.pos = position


class _Missing:
    pass


_MISSING = _Missing()


class _State:
    pass


def _make_state(indent, separators, sort_keys, skipkeys, ensure_ascii, allow_nan):
    state = _State()
    if indent is None:
        state.indent = None
    elif isinstance(indent, int):
        if indent < 0:
            raise ValueError("indent must be a non-negative integer")
        state.indent = " " * indent
    elif isinstance(indent, str):
        state.indent = indent
    else:
        raise TypeError("indent must be None, an integer or a string")
    if separators is None:
        if state.indent is None:
            state.item_separator = ", "
        else:
            state.item_separator = ","
        state.key_separator = ": "
    else:
        if not isinstance(separators, (tuple, list)) or len(separators) != 2:
            raise TypeError("separators must be a (item_separator, key_separator) tuple")
        if not isinstance(separators[0], str) or not isinstance(separators[1], str):
            raise TypeError("separators must contain strings")
        state.item_separator = separators[0]
        state.key_separator = separators[1]
    state.sort_keys = sort_keys
    state.skipkeys = skipkeys
    state.ensure_ascii = ensure_ascii
    state.allow_nan = allow_nan
    return state


def _hex_digit(value):
    return _HEX_LOWER[value]


def _escape_string(text):
    result = '"'
    for character in text:
        if character == '"':
            result += '\\"'
        elif character == "\\":
            result += "\\\\"
        elif character == "\n":
            result += "\\n"
        elif character == "\r":
            result += "\\r"
        elif character == "\t":
            result += "\\t"
        elif character == "\b":
            result += "\\b"
        elif character == "\f":
            result += "\\f"
        else:
            control = _CONTROL.find(character)
            if control >= 0:
                code = control + 1
                result += "\\u00" + _hex_digit(code // 16) + _hex_digit(code % 16)
            else:
                result += character
    return result + '"'


def _key_text(key, skipkeys):
    if isinstance(key, str):
        return key
    if isinstance(key, bool):
        if key:
            return "true"
        return "false"
    if key is None:
        return "null"
    if isinstance(key, int) or isinstance(key, float):
        return str(key)
    if skipkeys:
        return None
    raise TypeError("keys must be str, int, float, bool or None")


def _encode_sequence(values, level, state):
    if len(values) == 0:
        return "[]"
    result = "["
    index = 0
    for value in values:
        if index > 0:
            result += state.item_separator
        if state.indent is not None:
            result += "\n"
            indent = 0
            while indent < level + 1:
                result += state.indent
                indent += 1
        result += _encode(value, level + 1, state)
        index += 1
    if state.indent is not None:
        result += "\n"
        indent = 0
        while indent < level:
            result += state.indent
            indent += 1
    return result + "]"


def _encode_mapping(mapping, level, state):
    if len(mapping) == 0:
        return "{}"
    keys = []
    if state.sort_keys:
        keys = sorted(mapping)
    else:
        for key in mapping:
            keys.append(key)
    result = "{"
    first = True
    for key in keys:
        text = _key_text(key, state.skipkeys)
        if text is None:
            continue
        if not first:
            result += state.item_separator
        first = False
        if state.indent is not None:
            result += "\n"
            indent = 0
            while indent < level + 1:
                result += state.indent
                indent += 1
        result += _escape_string(text)
        result += state.key_separator
        result += _encode(mapping[key], level + 1, state)
    if state.indent is not None and not first:
        result += "\n"
        indent = 0
        while indent < level:
            result += state.indent
            indent += 1
    return result + "}"


def _encode(value, level, state):
    if level > 200:
        raise ValueError("circular reference detected (nesting limit reached)")
    if value is None:
        return "null"
    if value is True:
        return "true"
    if value is False:
        return "false"
    if isinstance(value, str):
        return _escape_string(value)
    if isinstance(value, int):
        return str(value)
    if isinstance(value, float):
        if value != value:
            if not state.allow_nan:
                raise ValueError("Out of range float values are not JSON compliant")
            return "NaN"
        if value != 0 and value * 2 == value:
            if not state.allow_nan:
                raise ValueError("Out of range float values are not JSON compliant")
            if value > 0:
                return "Infinity"
            return "-Infinity"
        return repr(value)
    if isinstance(value, list):
        return _encode_sequence(value, level, state)
    if isinstance(value, tuple):
        return _encode_sequence(value, level, state)
    if isinstance(value, dict):
        return _encode_mapping(value, level, state)
    raise TypeError("Object of type " + type(value).__name__ + " is not JSON serializable")


def dumps(obj, *, skipkeys=False, ensure_ascii=True, check_circular=True,
          allow_nan=True, cls=None, indent=None, separators=None,
          default=None, sort_keys=False, **keywords):
    if len(keywords) > 0:
        raise TypeError("dumps() got an unexpected keyword argument")
    if cls is not None:
        raise TypeError("dumps() cls= is not supported by the pinned json subset")
    if default is not None:
        raise TypeError("dumps() default= is not supported by the pinned json subset")
    if check_circular is False:
        raise TypeError("dumps() check_circular=False is not supported by the pinned json subset")
    state = _make_state(indent, separators, sort_keys, skipkeys, ensure_ascii, allow_nan)
    return _encode(obj, 0, state)


def _decode_error(message, document, position):
    return JSONDecodeError(message, document, position)


def _skip_ws(text, position):
    while position < len(text) and text[position] in _WS:
        position += 1
    return position


def _hex_value(text):
    value = 0
    for character in text:
        digit = _HEX_DIGITS.find(character)
        if digit < 0:
            raise _decode_error("Invalid \\uXXXX escape", text, 0)
        if digit >= 16:
            digit -= 6
        value = value * 16 + digit
    return value


def _parse_string(text, position):
    position += 1
    result = ""
    while position < len(text):
        character = text[position]
        if character == '"':
            return result, position + 1
        if character == "\\":
            position += 1
            if position >= len(text):
                raise _decode_error("Unterminated string", text, position)
            escape = text[position]
            if escape == '"':
                result += '"'
            elif escape == "\\":
                result += "\\"
            elif escape == "/":
                result += "/"
            elif escape == "b":
                result += "\b"
            elif escape == "f":
                result += "\f"
            elif escape == "n":
                result += "\n"
            elif escape == "r":
                result += "\r"
            elif escape == "t":
                result += "\t"
            elif escape == "u":
                if position + 4 >= len(text):
                    raise _decode_error("Invalid \\uXXXX escape", text, position)
                code = _hex_value(text[position + 1:position + 5])
                if code == 0:
                    raise _decode_error("\\u0000 is not representable in a Scute string", text, position)
                if code > 255:
                    raise _decode_error("\\u escapes above U+00FF are not supported", text, position)
                result += _LATIN1[code - 1]
                position += 4
            else:
                raise _decode_error("Invalid \\escape", text, position)
            position += 1
        else:
            if character < " ":
                raise _decode_error("Invalid control character", text, position)
            result += character
            position += 1
    raise _decode_error("Unterminated string", text, position)


def _parse_number(text, position):
    start = position
    if position < len(text) and text[position] == "-":
        position += 1
    if position >= len(text):
        raise _decode_error("Expecting value", text, start)
    if text[position] == "0":
        position += 1
    elif text[position] in _DIGITS:
        while position < len(text) and text[position] in _DIGITS:
            position += 1
    else:
        raise _decode_error("Expecting value", text, start)
    is_float = False
    if position < len(text) and text[position] == ".":
        is_float = True
        position += 1
        if position >= len(text) or text[position] not in _DIGITS:
            raise _decode_error("Expecting value", text, start)
        while position < len(text) and text[position] in _DIGITS:
            position += 1
    if position < len(text) and (text[position] == "e" or text[position] == "E"):
        is_float = True
        position += 1
        if position < len(text) and (text[position] == "+" or text[position] == "-"):
            position += 1
        if position >= len(text) or text[position] not in _DIGITS:
            raise _decode_error("Expecting value", text, start)
        while position < len(text) and text[position] in _DIGITS:
            position += 1
    literal = text[start:position]
    if is_float:
        return float(literal), position
    return int(literal), position


def _parse_array(text, position):
    position += 1
    values = []
    position = _skip_ws(text, position)
    if position < len(text) and text[position] == "]":
        return values, position + 1
    while True:
        value, position = _parse_value(text, _skip_ws(text, position))
        values.append(value)
        position = _skip_ws(text, position)
        if position >= len(text):
            raise _decode_error("Expecting ',' delimiter", text, position)
        if text[position] == ",":
            position += 1
            position = _skip_ws(text, position)
            continue
        if text[position] == "]":
            return values, position + 1
        raise _decode_error("Expecting ',' delimiter", text, position)


def _parse_object(text, position):
    position += 1
    result = {}
    position = _skip_ws(text, position)
    if position < len(text) and text[position] == "}":
        return result, position + 1
    while True:
        if position >= len(text) or text[position] != '"':
            raise _decode_error("Expecting property name enclosed in double quotes", text, position)
        key, position = _parse_string(text, position)
        position = _skip_ws(text, position)
        if position >= len(text) or text[position] != ":":
            raise _decode_error("Expecting ':' delimiter", text, position)
        position += 1
        value, position = _parse_value(text, _skip_ws(text, position))
        result[key] = value
        position = _skip_ws(text, position)
        if position >= len(text):
            raise _decode_error("Expecting ',' delimiter", text, position)
        if text[position] == ",":
            position += 1
            position = _skip_ws(text, position)
            continue
        if text[position] == "}":
            return result, position + 1
        raise _decode_error("Expecting ',' delimiter", text, position)


def _parse_value(text, position):
    if position >= len(text):
        raise _decode_error("Expecting value", text, position)
    character = text[position]
    if character == '"':
        return _parse_string(text, position)
    if character == "{":
        return _parse_object(text, position)
    if character == "[":
        return _parse_array(text, position)
    if character == "-" or character in _DIGITS:
        return _parse_number(text, position)
    if character == "t":
        if text[position:position + 4] == "true":
            return True, position + 4
        raise _decode_error("Expecting value", text, position)
    if character == "f":
        if text[position:position + 5] == "false":
            return False, position + 5
        raise _decode_error("Expecting value", text, position)
    if character == "n":
        if text[position:position + 4] == "null":
            return None, position + 4
        raise _decode_error("Expecting value", text, position)
    raise _decode_error("Expecting value", text, position)


def loads(s, *, cls=None, object_hook=None, parse_float=None, parse_int=None,
          parse_constant=None, object_pairs_hook=None, **keywords):
    if len(keywords) > 0:
        raise TypeError("loads() got an unexpected keyword argument")
    if not isinstance(s, str):
        raise TypeError("the JSON object must be str")
    if cls is not None:
        raise TypeError("loads() cls= is not supported by the pinned json subset")
    if object_hook is not None or object_pairs_hook is not None:
        raise TypeError("loads() object hooks are not supported by the pinned json subset")
    if parse_float is not None or parse_int is not None or parse_constant is not None:
        raise TypeError("loads() parse hooks are not supported by the pinned json subset")
    value, position = _parse_value(s, _skip_ws(s, 0))
    position = _skip_ws(s, position)
    if position != len(s):
        raise _decode_error("Extra data", s, position)
    return value


def dump(obj, fp, *, skipkeys=False, ensure_ascii=True, check_circular=True,
         allow_nan=True, indent=None, separators=None, sort_keys=False,
         **keywords):
    if len(keywords) > 0:
        raise TypeError("dumps() got an unexpected keyword argument")
    text = dumps(obj, skipkeys=skipkeys, ensure_ascii=ensure_ascii,
                 check_circular=check_circular, allow_nan=allow_nan,
                 indent=indent, separators=separators,
                 sort_keys=sort_keys)
    fp.write(text)
    return None


def load(fp, *, cls=None, object_hook=None, parse_float=None, parse_int=None,
         parse_constant=None, object_pairs_hook=None, **keywords):
    return loads(fp.read(), cls=cls, object_hook=object_hook,
                 parse_float=parse_float, parse_int=parse_int,
                 parse_constant=parse_constant,
                 object_pairs_hook=object_pairs_hook)
