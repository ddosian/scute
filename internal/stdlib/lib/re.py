# re -- pinned pure-Python subset for Scute (P7.32/P11).
#
# Supported: compile, match, search, fullmatch, findall, finditer, sub, subn,
# split, escape, Pattern, Match, error, and the flag constants TEMPLATE/T,
# IGNORECASE/I, LOCALE/L, MULTILINE/M, DOTALL/S, UNICODE/U, VERBOSE/X, DEBUG,
# ASCII/A and NOFLAG.
#
# The engine is a small backtracking matcher over the subject string. It
# supports literals, `.`, character classes (including ranges and negation),
# `^`, `$`, `\A`, `\Z`, `\b`, the predefined classes `\d`, `\D`, `\w`, `\W`,
# `\s`, `\S`, capturing and non-capturing groups, named groups `(?P<name>...)`,
# named backreferences `(?P=name)`, numbered backreferences `\1`..`\9`,
# positive and negative lookahead `(?=...)` / `(?!...)`, alternation, greedy
# or lazy quantifiers `*`, `+`, `?`, `{m}`, `{m,}`, `{m,n}` and the
# IGNORECASE, MULTILINE, DOTALL, VERBOSE and ASCII/UNICODE flags.
#
# Unsupported syntax raises re.error instead of returning a wrong match. That
# includes lookbehind, conditional groups, inline flags, possessive
# quantifiers, and unknown escapes.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * Matching is code-point based over Scute's UTF-8 strings. `\w`, `\d` and
#   `\s` are ASCII-only, unlike CPython's Unicode-aware defaults, and
#   IGNORECASE folds only ASCII letters (`str.lower`/`upper` are ASCII here).
# * LOCALE is rejected for str patterns exactly like CPython; the implicit
#   UNICODE bit is reported in Pattern.flags like CPython 3.12, but Unicode
#   character properties are not available beyond the ASCII classes above.
# * Patterns are re-parsed on every module-level call; there is no compile
#   cache. Pattern.groupindex is a plain dict copy rather than a mapping proxy.
# * re.escape escapes only regex metacharacters, not the additional whitespace
#   and punctuation characters CPython 3.12 escapes.
# * Replacements treat an unmatched group as the empty string, matching
#   CPython, but octal escapes and unknown escapes in replacement strings raise
#   re.error.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

_DIGITS = "0123456789"
_LETTERS = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
_WORD = _LETTERS + _DIGITS + "_"
_SPACE = " \t\n\r\x0c\x0b"
_SPECIAL = ".^$*+?{}[]\\|()"

NOFLAG = 0
TEMPLATE = 1
T = 1
IGNORECASE = 2
I = 2
LOCALE = 4
L = 4
MULTILINE = 8
M = 8
DOTALL = 16
S = 16
UNICODE = 32
U = 32
VERBOSE = 64
X = 64
DEBUG = 128
ASCII = 256
A = 256


class error(Exception):
    pass


def _skip_verbose(pattern, position, flags):
    if (flags & VERBOSE) == 0:
        return position
    while position < len(pattern):
        character = pattern[position]
        if character in _SPACE:
            position += 1
        elif character == "#":
            position += 1
            while position < len(pattern) and pattern[position] != "\n":
                position += 1
        else:
            break
    return position


def _parse_alternation(pattern, position, groups, names, flags):
    branches = []
    node, position = _parse_sequence(pattern, position, groups, names, flags)
    branches.append(node)
    while position < len(pattern) and pattern[position] == "|":
        position += 1
        node, position = _parse_sequence(pattern, position, groups, names, flags)
        branches.append(node)
    if len(branches) == 1:
        return branches[0], position
    return ("alt", branches), position


def _parse_sequence(pattern, position, groups, names, flags):
    items = []
    position = _skip_verbose(pattern, position, flags)
    while position < len(pattern):
        character = pattern[position]
        if character == "|" or character == ")":
            break
        node, position = _parse_atom(pattern, position, groups, names, flags)
        position = _skip_verbose(pattern, position, flags)
        node, position = _parse_quantifier(pattern, position, node)
        position = _skip_verbose(pattern, position, flags)
        items.append(node)
    return ("seq", items), position


def _parse_escape_character(character):
    if character == "n":
        return "\n"
    if character == "r":
        return "\r"
    if character == "t":
        return "\t"
    if character == "f":
        return "\x0c"
    if character == "v":
        return "\x0b"
    if character == "a":
        return "\x07"
    if character in _SPECIAL:
        return character
    if character not in _WORD:
        return character
    return None


def _parse_atom(pattern, position, groups, names, flags):
    character = pattern[position]
    if character == "(":
        position += 1
        if position < len(pattern) and pattern[position] == "?":
            position += 1
            if position < len(pattern) and pattern[position] == ":":
                position += 1
                child, position = _parse_alternation(pattern, position, groups, names, flags)
                if position >= len(pattern) or pattern[position] != ")":
                    raise error("missing ), unterminated subpattern")
                return ("group", -1, child), position + 1
            if (position + 1 < len(pattern) and pattern[position] == "P"
                    and pattern[position + 1] == "<"):
                end = position + 2
                while end < len(pattern) and pattern[end] != ">":
                    end += 1
                if end >= len(pattern):
                    raise error("missing >, unterminated name")
                name = pattern[position + 2:end]
                if name == "":
                    raise error("missing group name")
                for letter in name:
                    if letter not in _WORD:
                        raise error("bad character in group name")
                groups[0] += 1
                index = groups[0]
                names[name] = index
                groups[1].append(index)
                child, position = _parse_alternation(pattern, end + 1, groups, names, flags)
                if position >= len(pattern) or pattern[position] != ")":
                    raise error("missing ), unterminated subpattern")
                groups[1].pop()
                return ("group", index, child), position + 1
            if (position + 1 < len(pattern) and pattern[position] == "P"
                    and pattern[position + 1] == "="):
                end = position + 2
                while end < len(pattern) and pattern[end] != ")":
                    end += 1
                if end >= len(pattern):
                    raise error("missing ), unterminated name")
                name = pattern[position + 2:end]
                if name not in names:
                    raise error("unknown group name " + repr(name))
                for open_index in groups[1]:
                    if open_index == names[name]:
                        raise error("cannot refer to an open group")
                return ("backref", names[name]), end + 1
            if position < len(pattern) and pattern[position] == "=":
                child, position = _parse_alternation(pattern, position + 1, groups, names, flags)
                if position >= len(pattern) or pattern[position] != ")":
                    raise error("missing ), unterminated subpattern")
                return ("lookahead", True, child), position + 1
            if position < len(pattern) and pattern[position] == "!":
                child, position = _parse_alternation(pattern, position + 1, groups, names, flags)
                if position >= len(pattern) or pattern[position] != ")":
                    raise error("missing ), unterminated subpattern")
                return ("lookahead", False, child), position + 1
            if (position + 1 < len(pattern) and pattern[position] == "<"
                    and (pattern[position + 1] == "=" or pattern[position + 1] == "!")):
                raise error("lookbehind assertions are not supported")
            raise error("unsupported group extension")
        groups[0] += 1
        index = groups[0]
        groups[1].append(index)
        child, position = _parse_alternation(pattern, position, groups, names, flags)
        if position >= len(pattern) or pattern[position] != ")":
            raise error("missing ), unterminated subpattern")
        groups[1].pop()
        return ("group", index, child), position + 1
    if character == ")":
        raise error("unbalanced parenthesis")
    if character == "[":
        return _parse_class(pattern, position)
    if character == "\\":
        if position + 1 >= len(pattern):
            raise error("bad escape (end of pattern)")
        escape = pattern[position + 1]
        if escape == "d":
            return ("class", False, [("digit",)]), position + 2
        if escape == "D":
            return ("class", False, [("notdigit",)]), position + 2
        if escape == "w":
            return ("class", False, [("word",)]), position + 2
        if escape == "W":
            return ("class", False, [("notword",)]), position + 2
        if escape == "s":
            return ("class", False, [("space",)]), position + 2
        if escape == "S":
            return ("class", False, [("notspace",)]), position + 2
        if escape == "b":
            return ("boundary",), position + 2
        if escape == "A":
            return ("start",), position + 2
        if escape == "Z":
            return ("end",), position + 2
        if escape in _DIGITS:
            if escape == "0":
                raise error("octal escapes are not supported")
            index = int(escape)
            if index > groups[0]:
                raise error("invalid group reference " + str(index))
            for open_index in groups[1]:
                if open_index == index:
                    raise error("cannot refer to an open group")
            return ("backref", index), position + 2
        mapped = _parse_escape_character(escape)
        if mapped is None:
            raise error("bad escape")
        return ("char", mapped), position + 2
    if character == ".":
        return ("any",), position + 1
    if character == "^":
        return ("bol",), position + 1
    if character == "$":
        return ("eol",), position + 1
    if character == "*" or character == "+" or character == "?":
        raise error("nothing to repeat")
    if character == "{":
        raise error("nothing to repeat")
    return ("char", character), position + 1


def _parse_class(pattern, position):
    position += 1
    negated = False
    if position < len(pattern) and pattern[position] == "^":
        negated = True
        position += 1
    items = []
    first = True
    while position < len(pattern):
        character = pattern[position]
        if character == "]" and not first:
            return ("class", negated, items), position + 1
        first = False
        if character == "\\":
            if position + 1 >= len(pattern):
                raise error("bad escape (end of pattern)")
            escape = pattern[position + 1]
            if escape == "d":
                items.append(("digit",))
            elif escape == "D":
                items.append(("notdigit",))
            elif escape == "w":
                items.append(("word",))
            elif escape == "W":
                items.append(("notword",))
            elif escape == "s":
                items.append(("space",))
            elif escape == "S":
                items.append(("notspace",))
            elif escape == "b":
                items.append(("set", "\x08"))
            else:
                mapped = _parse_escape_character(escape)
                if mapped is None:
                    raise error("bad escape in character class")
                items.append(("set", mapped))
            position += 2
            continue
        if position + 2 < len(pattern) and pattern[position + 1] == "-" and pattern[position + 2] != "]":
            high = pattern[position + 2]
            if high == "\\":
                raise error("escaped range endpoints are not supported")
            if character > high:
                raise error("bad character range")
            items.append(("range", character, high))
            position += 3
            continue
        items.append(("set", character))
        position += 1
    raise error("unterminated character set")


def _parse_quantifier(pattern, position, node):
    if position >= len(pattern):
        return node, position
    character = pattern[position]
    minimum = 0
    maximum = 0
    if character == "*":
        minimum = 0
        maximum = -1
        position += 1
    elif character == "+":
        minimum = 1
        maximum = -1
        position += 1
    elif character == "?":
        minimum = 0
        maximum = 1
        position += 1
    elif character == "{":
        end = position + 1
        while end < len(pattern) and pattern[end] != "}":
            end += 1
        if end >= len(pattern):
            raise error("unterminated quantifier")
        body = pattern[position + 1:end]
        comma = body.find(",")
        if comma < 0:
            minimum_text = body
            maximum_text = body
        else:
            minimum_text = body[:comma]
            maximum_text = body[comma + 1:]
        if minimum_text == "":
            raise error("missing lower bound in quantifier")
        for digit in minimum_text:
            if digit not in _DIGITS:
                raise error("bad quantifier")
        minimum = int(minimum_text)
        if maximum_text == "":
            maximum = -1
        else:
            for digit in maximum_text:
                if digit not in _DIGITS:
                    raise error("bad quantifier")
            maximum = int(maximum_text)
            if maximum < minimum:
                raise error("min repeat greater than max repeat")
        position = end + 1
    else:
        return node, position
    greedy = True
    if position < len(pattern) and pattern[position] == "?":
        greedy = False
        position += 1
    elif position < len(pattern) and pattern[position] == "+":
        raise error("possessive quantifiers are not supported")
    return ("repeat", node, minimum, maximum, greedy), position


def _validate_node(node, count):
    kind = node[0]
    if kind == "backref":
        index = node[1]
        if index < 1 or index > count:
            raise error("invalid group reference " + str(index))
    elif kind == "seq":
        for child in node[1]:
            _validate_node(child, count)
    elif kind == "alt":
        for branch in node[1]:
            _validate_node(branch, count)
    elif kind == "group":
        _validate_node(node[2], count)
    elif kind == "repeat":
        _validate_node(node[1], count)
    elif kind == "lookahead":
        _validate_node(node[2], count)


def _parse_pattern(pattern, flags):
    if not isinstance(pattern, str):
        raise TypeError("first argument must be a string")
    groups = [0, []]
    names = {}
    node, position = _parse_alternation(pattern, 0, groups, names, flags)
    if position != len(pattern):
        raise error("unbalanced parenthesis")
    _validate_node(node, groups[0])
    return node, groups[0], names


def _chars_equal(first, second, flags):
    if first == second:
        return True
    if (flags & IGNORECASE) != 0:
        return first.lower() == second.lower()
    return False


def _range_matches(low, high, character, flags):
    if character >= low and character <= high:
        return True
    if (flags & IGNORECASE) != 0:
        lowered = character.lower()
        if lowered != character and lowered >= low and lowered <= high:
            return True
        raised = character.upper()
        if raised != character and raised >= low and raised <= high:
            return True
    return False


def _class_matches(node, character, flags):
    matched = False
    for item in node[2]:
        kind = item[0]
        if kind == "set":
            if _chars_equal(character, item[1], flags):
                matched = True
        elif kind == "range":
            if _range_matches(item[1], item[2], character, flags):
                matched = True
        elif kind == "digit":
            if character in _DIGITS:
                matched = True
        elif kind == "notdigit":
            if character not in _DIGITS:
                matched = True
        elif kind == "word":
            if character in _WORD:
                matched = True
        elif kind == "notword":
            if character not in _WORD:
                matched = True
        elif kind == "space":
            if character in _SPACE:
                matched = True
        elif kind == "notspace":
            if character not in _SPACE:
                matched = True
    if node[1]:
        return not matched
    return matched


def _match_repeat(node, text, position, end, captures, count, flags):
    child = node[1]
    minimum = node[2]
    maximum = node[3]
    greedy = node[4]
    results = []
    if not greedy and count >= minimum:
        results.append((position, captures))
    if maximum < 0 or count < maximum:
        for state in _match_node(child, text, position, end, captures, flags):
            if state[0] == position:
                if count + 1 >= minimum:
                    results.append((state[0], state[1]))
                continue
            results.extend(_match_repeat(node, text, state[0], end, state[1], count + 1, flags))
    if greedy and count >= minimum:
        results.append((position, captures))
    return results


def _match_node(node, text, position, end, captures, flags):
    kind = node[0]
    if kind == "char":
        if position < end and _chars_equal(node[1], text[position], flags):
            return [(position + 1, captures)]
        return []
    if kind == "any":
        if position < end and ((flags & DOTALL) != 0 or text[position] != "\n"):
            return [(position + 1, captures)]
        return []
    if kind == "class":
        if position < end and _class_matches(node, text[position], flags):
            return [(position + 1, captures)]
        return []
    if kind == "seq":
        states = [(position, captures)]
        for child in node[1]:
            next_states = []
            for state in states:
                next_states.extend(_match_node(child, text, state[0], end, state[1], flags))
            states = next_states
            if len(states) == 0:
                break
        return states
    if kind == "alt":
        results = []
        for branch in node[1]:
            results.extend(_match_node(branch, text, position, end, captures, flags))
        return results
    if kind == "group":
        results = []
        index = node[1]
        for state in _match_node(node[2], text, position, end, captures, flags):
            if index >= 0:
                copied = state[1].copy()
                copied[index] = (position, state[0])
            else:
                copied = state[1]
            results.append((state[0], copied))
        return results
    if kind == "repeat":
        return _match_repeat(node, text, position, end, captures, 0, flags)
    if kind == "bol":
        if position == 0:
            return [(position, captures)]
        if (flags & MULTILINE) != 0 and position > 0 and text[position - 1] == "\n":
            return [(position, captures)]
        return []
    if kind == "eol":
        if position == end:
            return [(position, captures)]
        if position == end - 1 and text[position] == "\n":
            return [(position, captures)]
        if (flags & MULTILINE) != 0 and position < end and text[position] == "\n":
            return [(position, captures)]
        return []
    if kind == "start":
        if position == 0:
            return [(position, captures)]
        return []
    if kind == "end":
        if position == end:
            return [(position, captures)]
        return []
    if kind == "boundary":
        before = position > 0 and text[position - 1] in _WORD
        after = position < end and text[position] in _WORD
        if before != after:
            return [(position, captures)]
        return []
    if kind == "backref":
        index = node[1]
        if index not in captures:
            return []
        span = captures[index]
        length = span[1] - span[0]
        if position + length > end:
            return []
        offset = 0
        while offset < length:
            if not _chars_equal(text[span[0] + offset], text[position + offset], flags):
                return []
            offset += 1
        return [(position + length, captures)]
    if kind == "lookahead":
        states = _match_node(node[2], text, position, end, captures, flags)
        if node[1]:
            results = []
            for state in states:
                results.append((position, state[1]))
            return results
        if len(states) == 0:
            return [(position, captures)]
        return []
    return []


def _match_at(node, text, start, end, flags):
    for state in _match_node(node, text, start, end, {}, flags):
        return state
    return None


def _search_node(node, text, start, end, flags):
    position = start
    while position <= end:
        state = _match_at(node, text, position, end, flags)
        if state is not None:
            return position, state[0], state[1]
        position += 1
    return None


class Match:
    def __init__(self, pattern, string, start, stop, captures, names, groups):
        self.re = pattern
        self.string = string
        self._start = start
        self._stop = stop
        self._captures = captures
        self._names = names
        self._groups = groups

    def group(self, *groups):
        if len(groups) == 0:
            return self._one_group(0)
        if len(groups) == 1:
            return self._one_group(groups[0])
        result = []
        for group in groups:
            result.append(self._one_group(group))
        return tuple(result)

    def _one_group(self, group):
        if group == 0:
            return self.string[self._start:self._stop]
        if isinstance(group, str):
            if group not in self._names:
                raise IndexError("no such group")
            group = self._names[group]
        if group not in self._captures:
            return None
        span = self._captures[group]
        return self.string[span[0]:span[1]]

    def groups(self, default=None):
        result = []
        index = 1
        while index <= self._groups:
            if index in self._captures:
                result.append(self._one_group(index))
            else:
                result.append(default)
            index += 1
        return tuple(result)

    def groupdict(self, default=None):
        result = {}
        for name in self._names:
            index = self._names[name]
            if index in self._captures:
                result[name] = self._one_group(index)
            else:
                result[name] = default
        return result

    def start(self, group=0):
        if group == 0:
            return self._start
        if isinstance(group, str):
            if group not in self._names:
                raise IndexError("no such group")
            group = self._names[group]
        if group not in self._captures:
            return -1
        return self._captures[group][0]

    def end(self, group=0):
        if group == 0:
            return self._stop
        if isinstance(group, str):
            if group not in self._names:
                raise IndexError("no such group")
            group = self._names[group]
        if group not in self._captures:
            return -1
        return self._captures[group][1]

    def span(self, group=0):
        return self.start(group), self.end(group)

    def __repr__(self):
        return "<re.Match object; span=(" + str(self._start) + ", " + str(self._stop) + "), match=" + repr(self.group(0)) + ">"


class Pattern:
    def __init__(self, pattern, flags=0):
        if not isinstance(pattern, str):
            raise TypeError("first argument must be a string")
        if not isinstance(flags, int):
            raise TypeError("flags must be an integer")
        if (flags & LOCALE) != 0:
            raise ValueError("cannot use LOCALE flag with a str pattern")
        if (flags & ASCII) != 0 and (flags & UNICODE) != 0:
            raise ValueError("ASCII and UNICODE flags are incompatible")
        effective = flags
        if (effective & ASCII) == 0:
            effective = effective | UNICODE
        self.pattern = pattern
        self.flags = effective
        self._node, self._groups, self._names = _parse_pattern(pattern, effective)
        self.groups = self._groups
        self.groupindex = self._names.copy()

    def _clamp(self, string, pos, endpos):
        if not isinstance(pos, int):
            raise TypeError("pos must be an integer")
        end = len(string)
        if endpos is not None:
            if not isinstance(endpos, int):
                raise TypeError("endpos must be an integer")
            end = endpos
        if pos < 0:
            pos = 0
        if end > len(string):
            end = len(string)
        if end < 0:
            end = 0
        if pos > len(string):
            pos = len(string)
        return pos, end

    def match(self, string, pos=0, endpos=None):
        position, end = self._clamp(string, pos, endpos)
        if position > end:
            return None
        state = _match_at(self._node, string, position, end, self.flags)
        if state is None:
            return None
        return Match(self, string, position, state[0], state[1], self._names, self._groups)

    def fullmatch(self, string, pos=0, endpos=None):
        position, end = self._clamp(string, pos, endpos)
        if position > end:
            return None
        state = _match_at(self._node, string, position, end, self.flags)
        if state is None or state[0] != end:
            return None
        return Match(self, string, position, state[0], state[1], self._names, self._groups)

    def search(self, string, pos=0, endpos=None):
        position, end = self._clamp(string, pos, endpos)
        if position > end:
            return None
        found = _search_node(self._node, string, position, end, self.flags)
        if found is None:
            return None
        return Match(self, string, found[0], found[1], found[2], self._names, self._groups)

    def findall(self, string, pos=0, endpos=None):
        position, end = self._clamp(string, pos, endpos)
        result = []
        while position <= end:
            found = _search_node(self._node, string, position, end, self.flags)
            if found is None:
                break
            match = Match(self, string, found[0], found[1], found[2], self._names, self._groups)
            if self._groups == 0:
                result.append(match.group(0))
            elif self._groups == 1:
                value = match.group(1)
                if value is None:
                    value = ""
                result.append(value)
            else:
                values = []
                index = 1
                while index <= self._groups:
                    value = match.group(index)
                    if value is None:
                        value = ""
                    values.append(value)
                    index += 1
                result.append(tuple(values))
            if found[1] == found[0]:
                position = found[1] + 1
            else:
                position = found[1]
        return result

    def finditer(self, string, pos=0, endpos=None):
        position, end = self._clamp(string, pos, endpos)
        while position <= end:
            found = _search_node(self._node, string, position, end, self.flags)
            if found is None:
                return
            yield Match(self, string, found[0], found[1], found[2], self._names, self._groups)
            if found[1] == found[0]:
                position = found[1] + 1
            else:
                position = found[1]

    def subn(self, repl, string, count=0):
        pieces = []
        last = 0
        total = 0
        position = 0
        while position <= len(string):
            if count > 0 and total >= count:
                break
            found = _search_node(self._node, string, position, len(string), self.flags)
            if found is None:
                break
            match = Match(self, string, found[0], found[1], found[2], self._names, self._groups)
            pieces.append(string[last:found[0]])
            if isinstance(repl, str):
                pieces.append(_expand_replacement(repl, match))
            else:
                replacement = repl(match)
                if not isinstance(replacement, str):
                    raise TypeError("replacement must be a string")
                pieces.append(replacement)
            last = found[1]
            total += 1
            if found[1] == found[0]:
                position = found[1] + 1
            else:
                position = found[1]
        pieces.append(string[last:])
        return "".join(pieces), total

    def sub(self, repl, string, count=0):
        return self.subn(repl, string, count)[0]

    def split(self, string, maxsplit=0):
        pieces = []
        last = 0
        total = 0
        position = 0
        while position <= len(string):
            if maxsplit > 0 and total >= maxsplit:
                break
            found = _search_node(self._node, string, position, len(string), self.flags)
            if found is None:
                break
            match = Match(self, string, found[0], found[1], found[2], self._names, self._groups)
            pieces.append(string[last:found[0]])
            index = 1
            while index <= self._groups:
                pieces.append(match.group(index))
                index += 1
            last = found[1]
            total += 1
            if found[1] == found[0]:
                position = found[1] + 1
            else:
                position = found[1]
        pieces.append(string[last:])
        return pieces

    def __repr__(self):
        return "re.compile(" + repr(self.pattern) + ")"


def _expand_replacement(replacement, match):
    result = ""
    position = 0
    while position < len(replacement):
        character = replacement[position]
        if character == "\\" and position + 1 < len(replacement):
            escape = replacement[position + 1]
            digit = _DIGITS.find(escape)
            if digit >= 0:
                value = match.group(digit)
                if value is None:
                    value = ""
                result += value
                position += 2
                continue
            if escape == "g" and position + 2 < len(replacement) and replacement[position + 2] == "<":
                end = position + 3
                while end < len(replacement) and replacement[end] != ">":
                    end += 1
                if end >= len(replacement):
                    raise error("missing > in group name")
                value = match.group(replacement[position + 3:end])
                if value is None:
                    value = ""
                result += value
                position = end + 1
                continue
            mapped = _parse_escape_character(escape)
            if mapped is not None:
                result += mapped
                position += 2
                continue
            raise error("bad escape in replacement")
        result += character
        position += 1
    return result


def compile(pattern, flags=0):
    if isinstance(pattern, Pattern):
        if flags != 0:
            raise ValueError("cannot process flags argument with a compiled pattern")
        return pattern
    return Pattern(pattern, flags)


def match(pattern, string, flags=0):
    return compile(pattern, flags).match(string)


def fullmatch(pattern, string, flags=0):
    return compile(pattern, flags).fullmatch(string)


def search(pattern, string, flags=0):
    return compile(pattern, flags).search(string)


def findall(pattern, string, flags=0):
    return compile(pattern, flags).findall(string)


def finditer(pattern, string, flags=0):
    return compile(pattern, flags).finditer(string)


def sub(pattern, repl, string, count=0, flags=0):
    return compile(pattern, flags).sub(repl, string, count)


def subn(pattern, repl, string, count=0, flags=0):
    return compile(pattern, flags).subn(repl, string, count)


def split(pattern, string, maxsplit=0, flags=0):
    return compile(pattern, flags).split(string, maxsplit)


def escape(pattern):
    result = ""
    for character in pattern:
        if character in _SPECIAL:
            result += "\\"
        result += character
    return result
