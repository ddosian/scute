# textwrap -- pinned pure-Python subset for Scute (P11.03).
#
# Supported: TextWrapper, wrap, fill, shorten, dedent and indent.  The public
# TextWrapper attributes and options match CPython 3.12, and the chunking,
# wrapping, sentence-ending, max_lines/placeholder, dedent and indent
# algorithms follow CPython's pure-Python implementation.
#
# Divergences from CPython 3.12, forced by the language subset:
#
# * Word/punctuation classification is ASCII-only.  CPython's regex uses
#   Unicode word characters; this subset treats ASCII letters, digits and
#   underscore as word characters and leaves other code points as ordinary
#   characters.
# * Whitespace handling recognizes the six US-ASCII whitespace characters
#   CPython's textwrap module uses (space, tab, newline, vertical tab,
#   form feed and carriage return).
# * Unicode line separators beyond \n, \r, \v and \f are not treated as line
#   breaks by indent().
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError.  There is no host-stdlib fallback.

__all__ = ["TextWrapper", "wrap", "fill", "dedent", "indent", "shorten"]

_whitespace = "\t\n\x0b\x0c\r "
_ascii_lowercase = "abcdefghijklmnopqrstuvwxyz"
_ascii_uppercase = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
_ascii_letters = _ascii_lowercase + _ascii_uppercase
_digits = "0123456789"
_letters = _ascii_letters + "_"
_word_chars = _ascii_letters + _digits + "_"
_word_punct = _word_chars + "!\"'&.,?"


def _is_letter(character):
    return character in _letters


def _is_word(character):
    return character in _word_chars


def _is_word_punct(character):
    return character in _word_punct


def _lstrip(text):
    index = 0
    while index < len(text) and text[index] in _whitespace:
        index += 1
    return text[index:]


def _rstrip(text):
    index = len(text)
    while index > 0 and text[index - 1] in _whitespace:
        index -= 1
    return text[:index]


def _expand_tabs(text, tabsize):
    result = []
    column = 0
    for character in text:
        if character == "\t":
            if tabsize > 0:
                spaces = tabsize - (column % tabsize)
                result.append(" " * spaces)
                column += spaces
        elif character == "\n" or character == "\r":
            result.append(character)
            column = 0
        else:
            result.append(character)
            column += 1
    return "".join(result)


def _replace_whitespace(text):
    result = []
    for character in text:
        if character in _whitespace:
            result.append(" ")
        else:
            result.append(character)
    return "".join(result)


def _hyphen_boundary(text, index):
    before_ok = False
    if index >= 2 and _is_letter(text[index - 2]) and _is_letter(text[index - 1]):
        before_ok = True
    elif index >= 3 and _is_letter(text[index - 3]) and text[index - 2] == "-" and _is_letter(text[index - 1]):
        before_ok = True
    if not before_ok:
        return False
    after = index + 1
    if after >= len(text):
        return False
    if not _is_letter(text[after]):
        return False
    following = after + 1
    if following < len(text) and text[following] == "-":
        return following + 1 < len(text) and _is_letter(text[following + 1])
    return following < len(text) and _is_letter(text[following])


def _split_text(text, break_on_hyphens):
    chunks = []
    length = len(text)
    index = 0
    while index < length:
        if text[index] in _whitespace:
            end = index + 1
            while end < length and text[end] in _whitespace:
                end += 1
            chunks.append(text[index:end])
            index = end
            continue
        if break_on_hyphens and index > 0 and text[index] == "-" and _is_word_punct(text[index - 1]):
            end = index
            while end < length and text[end] == "-":
                end += 1
            if end - index >= 2 and end < length and _is_word(text[end]):
                chunks.append(text[index:end])
                index = end
                continue
        if not break_on_hyphens:
            end = index + 1
            while end < length and text[end] not in _whitespace:
                end += 1
            chunks.append(text[index:end])
            index = end
            continue
        position = index + 1
        end = length
        while position <= length:
            if position == length:
                end = position
                break
            character = text[position]
            if character in _whitespace:
                end = position
                break
            if character == "-":
                if _hyphen_boundary(text, position):
                    end = position + 1
                    break
                if position + 1 < length and text[position + 1] == "-" and _is_word_punct(text[position - 1]):
                    dash_end = position
                    while dash_end < length and text[dash_end] == "-":
                        dash_end += 1
                    if dash_end < length and _is_word(text[dash_end]):
                        end = position
                        break
            position += 1
        chunks.append(text[index:end])
        index = end
    return chunks


def _sentence_ending(chunk):
    length = len(chunk)
    if length < 2:
        return False
    last = chunk[length - 1]
    if last == "\"" or last == "'":
        if length < 3:
            return False
        punctuation = chunk[length - 2]
        letter = chunk[length - 3]
    else:
        punctuation = last
        letter = chunk[length - 2]
    if punctuation != "." and punctuation != "!" and punctuation != "?":
        return False
    return letter in _ascii_lowercase


class TextWrapper:
    def __init__(self, width=70, initial_indent="", subsequent_indent="",
                 expand_tabs=True, replace_whitespace=True,
                 fix_sentence_endings=False, break_long_words=True,
                 drop_whitespace=True, break_on_hyphens=True, tabsize=8, *,
                 max_lines=None, placeholder=" [...]"):
        self.width = width
        self.initial_indent = initial_indent
        self.subsequent_indent = subsequent_indent
        self.expand_tabs = expand_tabs
        self.replace_whitespace = replace_whitespace
        self.fix_sentence_endings = fix_sentence_endings
        self.break_long_words = break_long_words
        self.drop_whitespace = drop_whitespace
        self.break_on_hyphens = break_on_hyphens
        self.tabsize = tabsize
        self.max_lines = max_lines
        self.placeholder = placeholder

    def _munge_whitespace(self, text):
        if self.expand_tabs:
            text = _expand_tabs(text, self.tabsize)
        if self.replace_whitespace:
            text = _replace_whitespace(text)
        return text

    def _split(self, text):
        if not self.break_on_hyphens:
            return _split_text(text, False)
        return _split_text(text, True)

    def _fix_sentence_endings(self, chunks):
        index = 0
        while index < len(chunks) - 1:
            if chunks[index + 1] == " " and _sentence_ending(chunks[index]):
                chunks[index + 1] = "  "
                index += 2
            else:
                index += 1

    def _handle_long_word(self, reversed_chunks, cur_line, cur_len, width):
        if width < 1:
            space_left = 1
        else:
            space_left = width - cur_len
        if self.break_long_words:
            end = space_left
            chunk = reversed_chunks[-1]
            if self.break_on_hyphens and len(chunk) > space_left:
                hyphen = space_left - 1
                while hyphen >= 0:
                    if chunk[hyphen] == "-":
                        break
                    hyphen -= 1
                if hyphen > 0:
                    has_non_hyphen = False
                    scan = 0
                    while scan < hyphen:
                        if chunk[scan] != "-":
                            has_non_hyphen = True
                            break
                        scan += 1
                    if has_non_hyphen:
                        end = hyphen + 1
            cur_line.append(chunk[:end])
            reversed_chunks[-1] = chunk[end:]
        elif len(cur_line) == 0:
            cur_line.append(reversed_chunks.pop())

    def _wrap_chunks(self, chunks):
        lines = []
        if self.width <= 0:
            raise ValueError("invalid width " + repr(self.width) + " (must be > 0)")
        if self.max_lines is not None:
            if self.max_lines > 1:
                indent = self.subsequent_indent
            else:
                indent = self.initial_indent
            if len(indent) + len(_lstrip(self.placeholder)) > self.width:
                raise ValueError("placeholder too large for max width")
        chunks.reverse()
        while len(chunks) > 0:
            cur_line = []
            cur_len = 0
            if len(lines) > 0:
                indent = self.subsequent_indent
            else:
                indent = self.initial_indent
            width = self.width - len(indent)
            if self.drop_whitespace and len(chunks) > 0 and chunks[-1].strip() == "" and len(lines) > 0:
                del chunks[-1]
            while len(chunks) > 0:
                chunk_length = len(chunks[-1])
                if cur_len + chunk_length <= width:
                    cur_line.append(chunks.pop())
                    cur_len += chunk_length
                else:
                    break
            if len(chunks) > 0 and len(chunks[-1]) > width:
                self._handle_long_word(chunks, cur_line, cur_len, width)
                cur_len = 0
                for piece in cur_line:
                    cur_len += len(piece)
            if self.drop_whitespace and len(cur_line) > 0 and cur_line[-1].strip() == "":
                cur_len -= len(cur_line[-1])
                del cur_line[-1]
            if len(cur_line) > 0:
                keep_line = False
                if self.max_lines is None or len(lines) + 1 < self.max_lines:
                    keep_line = True
                else:
                    no_chunks = len(chunks) == 0
                    trailing_whitespace = False
                    if self.drop_whitespace and len(chunks) == 1 and chunks[0].strip() == "":
                        trailing_whitespace = True
                    if (no_chunks or trailing_whitespace) and cur_len <= width:
                        keep_line = True
                if keep_line:
                    lines.append(indent + "".join(cur_line))
                else:
                    broke = False
                    while len(cur_line) > 0:
                        if cur_line[-1].strip() != "" and cur_len + len(self.placeholder) <= width:
                            cur_line.append(self.placeholder)
                            lines.append(indent + "".join(cur_line))
                            broke = True
                            break
                        cur_len -= len(cur_line[-1])
                        del cur_line[-1]
                    if not broke:
                        if len(lines) > 0:
                            prev_line = _rstrip(lines[-1])
                            if len(prev_line) + len(self.placeholder) <= self.width:
                                lines[-1] = prev_line + self.placeholder
                                break
                        lines.append(indent + _lstrip(self.placeholder))
                    break
        return lines

    def _split_chunks(self, text):
        text = self._munge_whitespace(text)
        return self._split(text)

    def wrap(self, text):
        chunks = self._split_chunks(text)
        if self.fix_sentence_endings:
            self._fix_sentence_endings(chunks)
        return self._wrap_chunks(chunks)

    def fill(self, text):
        return "\n".join(self.wrap(text))


def wrap(text, width=70, **kwargs):
    wrapper = TextWrapper(width=width, **kwargs)
    return wrapper.wrap(text)


def fill(text, width=70, **kwargs):
    wrapper = TextWrapper(width=width, **kwargs)
    return wrapper.fill(text)


def shorten(text, width, **kwargs):
    if "max_lines" in kwargs:
        raise TypeError("shorten() got multiple values for keyword argument 'max_lines'")
    wrapper = TextWrapper(width=width, max_lines=1, **kwargs)
    return wrapper.fill(" ".join(text.strip().split()))


def _only_spaces_and_tabs(text):
    if len(text) == 0:
        return False
    for character in text:
        if character != " " and character != "\t":
            return False
    return True


def _common_prefix(left, right):
    limit = len(left)
    if len(right) < limit:
        limit = len(right)
    index = 0
    while index < limit and left[index] == right[index]:
        index += 1
    return left[:index]


def dedent(text):
    lines = text.split("\n")
    normalized = []
    for line in lines:
        if _only_spaces_and_tabs(line):
            normalized.append("")
        else:
            normalized.append(line)
    text = "\n".join(normalized)
    lines = text.split("\n")
    margin = None
    for line in lines:
        index = 0
        while index < len(line) and (line[index] == " " or line[index] == "\t"):
            index += 1
        if index >= len(line):
            continue
        indent = line[:index]
        if margin is None:
            margin = indent
        elif indent.startswith(margin):
            pass
        elif margin.startswith(indent):
            margin = indent
        else:
            margin = _common_prefix(margin, indent)
    if margin is not None and len(margin) > 0:
        result = []
        for line in lines:
            if line.startswith(margin):
                result.append(line[len(margin):])
            else:
                result.append(line)
        return "\n".join(result)
    return text


def _splitlines_keepends(text):
    lines = []
    length = len(text)
    index = 0
    start = 0
    while index < length:
        character = text[index]
        if character == "\r":
            if index + 1 < length and text[index + 1] == "\n":
                index += 2
            else:
                index += 1
            lines.append(text[start:index])
            start = index
        elif character == "\n" or character == "\x0b" or character == "\x0c":
            index += 1
            lines.append(text[start:index])
            start = index
        else:
            index += 1
    if start < length:
        lines.append(text[start:])
    return lines


def _default_predicate(line):
    return line.strip() != ""


def indent(text, prefix, predicate=None):
    check = predicate
    if check is None:
        check = _default_predicate
    result = []
    for line in _splitlines_keepends(text):
        if check(line):
            result.append(prefix + line)
        else:
            result.append(line)
    return "".join(result)
