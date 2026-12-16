# csv -- pinned pure-Python subset for Scute (P11.04).
#
# Supported: reader, writer, DictReader, DictWriter, Error, the QUOTE_*
# constants (QUOTE_MINIMAL..QUOTE_NOTNULL), the Dialect/excel/excel-tab/unix
# dialect definitions, register_dialect, get_dialect, unregister_dialect and
# list_dialects.
#
# reader returns a generator yielding rows of fields from a file object or any
# iterable of strings. It supports delimiter, quotechar, doublequote,
# escapechar, lineterminator, quoting, skipinitialspace and strict parsing,
# including quoted fields containing delimiters, escaped quotes, doubled quotes
# and embedded newlines. writer accepts a file object (or any object with a
# write method) and implements writerow and writerows with quoting modes and
# CPython-compatible return values.
#
# Divergences / limitations from CPython 3.12, forced by the native subset:
#
# * reader returns a generator rather than a _csv.reader object, so it has no
#   line_num attribute. DictReader similarly has no next() support from the
#   native next() builtin (the runtime has no user-defined __next__ dispatch);
#   use `for row in DictReader(...)`.
# * Dialects are ordinary Python classes/records, not C _csv.Dialect types.
# * QUOTE_NONNUMERIC and QUOTE_STRINGS conversion uses the native float()
#   parser, so the documented float() significant-digit limits apply.
# * Strict error messages are simplified to csv.Error with the CPython shape
#   for the common cases (unexpected end of data, ',' expected after '"' and
#   new-line character seen in unquoted field).
#
# Unsupported names are absent from the module. There is no host-stdlib
# fallback.

QUOTE_MINIMAL = 0
QUOTE_ALL = 1
QUOTE_NONNUMERIC = 2
QUOTE_NONE = 3
QUOTE_STRINGS = 4
QUOTE_NOTNULL = 5


class Error(Exception):
    pass


class Dialect:
    delimiter = ","
    quotechar = '"'
    doublequote = True
    skipinitialspace = False
    lineterminator = "\r\n"
    quoting = QUOTE_MINIMAL
    escapechar = None
    strict = False


class excel(Dialect):
    pass


class excel_tab(excel):
    delimiter = "\t"


class unix_dialect(Dialect):
    lineterminator = "\n"
    quoting = QUOTE_ALL


_DEFAULTS = {
    "delimiter": ",",
    "quotechar": '"',
    "doublequote": True,
    "skipinitialspace": False,
    "lineterminator": "\r\n",
    "quoting": QUOTE_MINIMAL,
    "escapechar": None,
    "strict": False,
}

_DIALECTS = {
    "excel": excel,
    "excel-tab": excel_tab,
    "unix": unix_dialect,
}


class _Format:
    pass


def _setting(source, name):
    try:
        return getattr(source, name)
    except AttributeError:
        return _DEFAULTS[name]


def _resolve_format(dialect, fmtparams):
    if dialect is None:
        dialect = "excel"
    if isinstance(dialect, str):
        if dialect not in _DIALECTS:
            raise Error("unknown dialect")
        source = _DIALECTS[dialect]
    else:
        source = dialect
    settings = {}
    for name in _DEFAULTS:
        settings[name] = _setting(source, name)
    for key in fmtparams:
        if key not in _DEFAULTS:
            raise TypeError("'" + key + "' is an invalid keyword argument for this function")
        settings[key] = fmtparams[key]
    delimiter = settings["delimiter"]
    if not isinstance(delimiter, str) or len(delimiter) != 1:
        raise TypeError("delimiter must be a 1-character string")
    quotechar = settings["quotechar"]
    if quotechar is not None and (not isinstance(quotechar, str) or len(quotechar) != 1):
        raise TypeError("quotechar must be a 1-character string")
    escapechar = settings["escapechar"]
    if escapechar is not None and (not isinstance(escapechar, str) or len(escapechar) != 1):
        raise TypeError("escapechar must be a 1-character string")
    lineterminator = settings["lineterminator"]
    if not isinstance(lineterminator, str):
        raise TypeError("lineterminator must be a string")
    quoting = settings["quoting"]
    if not isinstance(quoting, int):
        raise TypeError("bad quoting value")
    if quoting < QUOTE_MINIMAL or quoting > QUOTE_NOTNULL:
        raise TypeError("bad quoting value")
    fmt = _Format()
    fmt.delimiter = delimiter
    fmt.quotechar = quotechar
    fmt.doublequote = True if settings["doublequote"] else False
    fmt.skipinitialspace = True if settings["skipinitialspace"] else False
    fmt.lineterminator = lineterminator
    fmt.quoting = quoting
    fmt.escapechar = escapechar
    fmt.strict = True if settings["strict"] else False
    return fmt


def register_dialect(name, dialect="excel", **fmtparams):
    fmt = _resolve_format(dialect, fmtparams)
    _DIALECTS[name] = fmt
    return None


def get_dialect(name):
    if not isinstance(name, str) or name not in _DIALECTS:
        raise Error("unknown dialect")
    return _DIALECTS[name]


def unregister_dialect(name):
    if not isinstance(name, str) or name not in _DIALECTS:
        raise Error("unknown dialect")
    del _DIALECTS[name]
    return None


def list_dialects():
    result = []
    for name in _DIALECTS:
        result.append(name)
    return result


class _Parser:
    def __init__(self, fmt):
        self.delimiter = fmt.delimiter
        self.quotechar = fmt.quotechar
        self.doublequote = fmt.doublequote
        self.skipinitialspace = fmt.skipinitialspace
        self.quoting = fmt.quoting
        self.escapechar = fmt.escapechar
        self.strict = fmt.strict
        self.row = []
        self.field = []
        self.field_quoted = False
        self.at_field_start = True
        self.in_quotes = False
        self.after_quote = False
        self.escaped = False
        self.record_touched = False

    def _reset_record(self):
        self.row = []
        self.field = []
        self.field_quoted = False
        self.at_field_start = True
        self.in_quotes = False
        self.after_quote = False
        self.escaped = False
        self.record_touched = False

    def _finish_field(self):
        value = "".join(self.field)
        if not self.field_quoted:
            if self.quoting == QUOTE_NONNUMERIC:
                if value != "":
                    value = float(value)
            elif self.quoting == QUOTE_STRINGS:
                if value == "":
                    value = None
                else:
                    value = float(value)
            elif self.quoting == QUOTE_NOTNULL:
                if value == "":
                    value = None
        self.row.append(value)
        self.field = []
        self.field_quoted = False
        self.at_field_start = True
        self.in_quotes = False
        self.after_quote = False
        self.escaped = False

    def _end_record(self, out):
        if (not self.record_touched and len(self.row) == 0 and
                len(self.field) == 0 and self.at_field_start and
                not self.field_quoted):
            out.append([])
        else:
            self._finish_field()
            out.append(self.row)
        self._reset_record()

    def _raise_newline_error(self):
        raise Error("new-line character seen in unquoted field - do you need to open the file with newline=''?")

    def feed_line(self, line):
        out = []
        index = 0
        length = len(line)
        ended = False
        while index < length:
            character = line[index]
            index += 1
            if self.escaped:
                self.escaped = False
                self.record_touched = True
                self.at_field_start = False
                self.field.append(character)
                if character == "\n" or character == "\r":
                    ended = True
                continue
            if self.in_quotes:
                if self.escapechar is not None and character == self.escapechar:
                    self.escaped = True
                    self.record_touched = True
                    self.at_field_start = False
                    continue
                if self.quotechar is not None and character == self.quotechar:
                    self.in_quotes = False
                    self.after_quote = True
                    self.record_touched = True
                    continue
                self.record_touched = True
                self.at_field_start = False
                self.field.append(character)
                continue
            if self.after_quote:
                if (self.quotechar is not None and character == self.quotechar and
                        self.doublequote):
                    self.field.append(self.quotechar)
                    self.in_quotes = True
                    self.after_quote = False
                    continue
                if character == self.delimiter:
                    self.after_quote = False
                    self._finish_field()
                    self.record_touched = True
                    continue
                if character == "\r" or character == "\n":
                    self.after_quote = False
                    cursor = index
                    while cursor < length and (line[cursor] == "\r" or line[cursor] == "\n"):
                        cursor += 1
                    if cursor < length:
                        self._raise_newline_error()
                    index = cursor
                    self._end_record(out)
                    ended = True
                    continue
                if self.escapechar is not None and character == self.escapechar:
                    self.after_quote = False
                    self.escaped = True
                    self.record_touched = True
                    continue
                if self.strict:
                    raise Error("',' expected after '\"'")
                self.after_quote = False
                self.at_field_start = False
                self.field.append(character)
                self.record_touched = True
                continue
            if self.skipinitialspace and self.at_field_start and character == " ":
                self.record_touched = True
                continue
            if self.escapechar is not None and character == self.escapechar:
                self.escaped = True
                self.record_touched = True
                self.at_field_start = False
                continue
            if (self.quotechar is not None and self.quoting != QUOTE_NONE and
                    self.at_field_start and character == self.quotechar):
                self.in_quotes = True
                self.field_quoted = True
                self.at_field_start = False
                self.record_touched = True
                continue
            if character == self.delimiter:
                self._finish_field()
                self.record_touched = True
                continue
            if character == "\r" or character == "\n":
                cursor = index
                while cursor < length and (line[cursor] == "\r" or line[cursor] == "\n"):
                    cursor += 1
                if cursor < length:
                    self._raise_newline_error()
                index = cursor
                self._end_record(out)
                ended = True
                continue
            self.at_field_start = False
            self.field.append(character)
            self.record_touched = True
        if not ended and not self.in_quotes and not self.escaped:
            self._end_record(out)
        return out

    def finish(self):
        out = []
        if (self.in_quotes or self.after_quote or self.escaped or
                len(self.field) > 0 or len(self.row) > 0 or
                self.record_touched or self.field_quoted):
            if self.in_quotes and self.strict:
                raise Error("unexpected end of data")
            self.in_quotes = False
            self.after_quote = False
            self.escaped = False
            self._finish_field()
            out.append(self.row)
            self._reset_record()
        return out


def _make_reader(csvfile, fmt):
    parser = _Parser(fmt)

    def generate():
        for line in csvfile:
            if not isinstance(line, str):
                raise TypeError("iterator should return strings, not " +
                                type(line).__name__ +
                                " (the file should be opened in text mode)")
            for row in parser.feed_line(line):
                yield row
        for row in parser.finish():
            yield row

    return generate()


def reader(csvfile, dialect="excel", **fmtparams):
    fmt = _resolve_format(dialect, fmtparams)
    return _make_reader(csvfile, fmt)


def _contains_special(text, delimiter, quotechar, escapechar, lineterminator):
    for character in text:
        if character == delimiter:
            return True
        if quotechar is not None and character == quotechar:
            return True
        if character == "\r" or character == "\n":
            return True
        for terminator_char in lineterminator:
            if character == terminator_char:
                return True
    return False


def _escape_unquoted(text, fmt):
    result = []
    for character in text:
        special = False
        if character == fmt.delimiter:
            special = True
        elif fmt.quotechar is not None and character == fmt.quotechar:
            special = True
        elif fmt.escapechar is not None and character == fmt.escapechar:
            special = True
        elif character == "\r" or character == "\n":
            special = True
        else:
            for terminator_char in fmt.lineterminator:
                if character == terminator_char:
                    special = True
                    break
        if special:
            if fmt.escapechar is None:
                raise Error("need to escape, but no escapechar set")
            result.append(fmt.escapechar)
        result.append(character)
    return "".join(result)


def _escape_escapechars(text, fmt):
    if fmt.escapechar is None:
        return text
    return text.replace(fmt.escapechar, fmt.escapechar + fmt.escapechar)


def _quote_text(text, fmt):
    if fmt.doublequote:
        if fmt.quotechar is None:
            raise Error("need to escape, but no escapechar set")
        result = [fmt.quotechar]
        for character in text:
            if fmt.escapechar is not None and character == fmt.escapechar:
                result.append(fmt.escapechar)
                result.append(fmt.escapechar)
            elif character == fmt.quotechar:
                result.append(fmt.quotechar)
                result.append(fmt.quotechar)
            else:
                result.append(character)
        result.append(fmt.quotechar)
        return "".join(result)
    result = [fmt.quotechar]
    for character in text:
        if fmt.quotechar is not None and character == fmt.quotechar:
            if fmt.escapechar is None:
                raise Error("need to escape, but no escapechar set")
            result.append(fmt.escapechar)
        elif fmt.escapechar is not None and character == fmt.escapechar:
            result.append(fmt.escapechar)
        result.append(character)
    result.append(fmt.quotechar)
    return "".join(result)


def _format_field(field, fmt, single):
    if field is None:
        text = ""
    else:
        text = str(field)
    quoting = fmt.quoting
    numeric = isinstance(field, (int, float, bool))
    if quoting == QUOTE_NONE:
        if single and text == "":
            raise Error("single empty field record must be quoted")
        return _escape_unquoted(text, fmt)
    quoted = False
    if quoting == QUOTE_ALL:
        quoted = True
    elif quoting == QUOTE_NONNUMERIC:
        quoted = not numeric
    elif quoting == QUOTE_STRINGS:
        quoted = isinstance(field, str)
    elif quoting == QUOTE_NOTNULL:
        quoted = field is not None
    else:
        quoted = _contains_special(text, fmt.delimiter, fmt.quotechar,
                                   fmt.escapechar, fmt.lineterminator)
        if single and text == "":
            quoted = True
    if quoted:
        return _quote_text(text, fmt)
    if single and text == "":
        raise Error("single empty field record must be quoted")
    return _escape_escapechars(text, fmt)


class writer:
    def __init__(self, csvfile, dialect="excel", _prebuilt_format=None,
                 **fmtparams):
        self.csvfile = csvfile
        if _prebuilt_format is not None:
            self.fmt = _prebuilt_format
        else:
            self.fmt = _resolve_format(dialect, fmtparams)

    def writerow(self, row):
        fields = []
        for field in row:
            fields.append(field)
        parts = []
        index = 0
        while index < len(fields):
            parts.append(_format_field(fields[index], self.fmt, len(fields) == 1))
            index += 1
        line = self.fmt.delimiter.join(parts) + self.fmt.lineterminator
        self.csvfile.write(line)
        return len(line)

    def writerows(self, rows):
        for row in rows:
            self.writerow(row)
        return None


class _Sentinel:
    pass


_MISSING = _Sentinel()


class DictReader:
    def __init__(self, f, fieldnames=None, restkey=None, restval=None,
                 dialect="excel", **fmtparams):
        self._fieldnames = fieldnames
        self.restkey = restkey
        self.restval = restval
        self.line_num = 0
        self.reader = _make_reader(f, _resolve_format(dialect, fmtparams))

    @property
    def fieldnames(self):
        if self._fieldnames is None:
            row = next(self.reader, _MISSING)
            if row is _MISSING:
                return None
            self._fieldnames = row
            self.line_num += 1
        return self._fieldnames

    @fieldnames.setter
    def fieldnames(self, value):
        self._fieldnames = value

    def __iter__(self):
        names = self.fieldnames
        if names is None:
            return
        while True:
            row = next(self.reader, _MISSING)
            if row is _MISSING:
                break
            self.line_num += 1
            if len(row) == 0:
                continue
            result = {}
            index = 0
            while index < len(names) and index < len(row):
                result[names[index]] = row[index]
                index += 1
            if len(row) > len(names):
                result[self.restkey] = row[len(names):]
            for name in names:
                if name not in result:
                    result[name] = self.restval
            yield result


class DictWriter:
    def __init__(self, f, fieldnames, restval="", extrasaction="raise",
                 dialect="excel", **fmtparams):
        action = extrasaction
        if isinstance(action, str):
            action = action.lower()
        if action != "raise" and action != "ignore":
            raise ValueError("extrasaction (" + str(extrasaction) +
                             ") must be 'raise' or 'ignore'")
        self.fieldnames = fieldnames
        self.restval = restval
        self.extrasaction = action
        self.writer = writer(f, _prebuilt_format=_resolve_format(dialect, fmtparams))

    def writeheader(self):
        header = {}
        for name in self.fieldnames:
            header[name] = name
        return self.writerow(header)

    def writerow(self, rowdict):
        extras = []
        for key in rowdict:
            if key not in self.fieldnames:
                extras.append(key)
        if len(extras) > 0 and self.extrasaction == "raise":
            labels = []
            for key in extras:
                labels.append(repr(key))
            raise ValueError("dict contains fields not in fieldnames: " +
                             ", ".join(labels))
        values = []
        for name in self.fieldnames:
            if name in rowdict:
                values.append(rowdict[name])
            else:
                values.append(self.restval)
        return self.writer.writerow(values)

    def writerows(self, rowdicts):
        for rowdict in rowdicts:
            self.writerow(rowdict)
        return None
