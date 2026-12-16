# io -- pinned pure-Python subset for Scute (P11.04).
#
# Supported: open (delegating to the native file builtin), StringIO and
# BytesIO. open accepts the native subset's mode, encoding and errors values;
# buffering other than -1 is rejected explicitly because the native runtime
# does not expose configurable buffering.
#
# StringIO stores an in-memory str buffer and BytesIO stores a mutable
# bytearray buffer copied to bytes on reads and getvalue. Both expose the
# documented stream methods, context-manager hooks and line iteration. The
# closed property, ValueError/TypeError paths and seek/tell/truncate return
# values follow CPython 3.12 for the supported operations.
#
# Divergences / limitations from CPython 3.12, forced by the native subset:
#
# * Iteration is implemented through __iter__ returning a generator, because
#   the runtime has no user-defined __next__ dispatch. `for line in stream`
#   and list(stream) work, but next(stream) is not supported; call readline().
# * open() rejects buffering values other than -1 explicitly. newline is not a
#   parameter of StringIO/BytesIO here (the native file open has no newline
#   translation either).
# * BytesIO accepts bytes and bytearray only (no memoryview).
# * StringIO and BytesIO are ordinary Python classes, not C _io types.
#
# Unsupported names are absent from the module, so importing them fails
# explicitly. There is no host-stdlib fallback.

import builtins


def open(file, mode="r", buffering=-1, encoding=None, errors=None):
    if buffering != -1:
        raise ValueError("io.open() supports only buffering=-1 in Scute")
    return builtins.open(file, mode=mode, encoding=encoding, errors=errors)


class StringIO:
    def __init__(self, initial_value=""):
        if initial_value is None:
            initial_value = ""
        if not isinstance(initial_value, str):
            raise TypeError("initial_value must be str or None, not " +
                            type(initial_value).__name__)
        self._buffer = initial_value
        self._position = 0
        self._closed = False

    @property
    def closed(self):
        return self._closed

    def _check_open(self):
        if self._closed:
            raise ValueError("I/O operation on closed file")

    def write(self, s):
        self._check_open()
        if not isinstance(s, str):
            raise TypeError("string argument expected, got '" +
                            type(s).__name__ + "'")
        length = len(s)
        if self._position > len(self._buffer):
            padding = len(self._buffer)
            spaces = []
            while padding < self._position:
                spaces.append("\x00")
                padding += 1
            self._buffer = self._buffer + "".join(spaces)
        start = self._position
        end = start + length
        self._buffer = self._buffer[:start] + s + self._buffer[end:]
        self._position = end
        return length

    def writelines(self, lines):
        self._check_open()
        for line in lines:
            self.write(line)
        return None

    def read(self, size=-1):
        self._check_open()
        if size is None:
            size = -1
        elif not isinstance(size, int):
            raise TypeError("an integer is required")
        if size < 0:
            result = self._buffer[self._position:]
            self._position = len(self._buffer)
            return result
        end = self._position + size
        if end > len(self._buffer):
            end = len(self._buffer)
        result = self._buffer[self._position:end]
        self._position = end
        return result

    def readline(self, size=-1):
        self._check_open()
        if size is None:
            size = -1
        elif not isinstance(size, int):
            raise TypeError("an integer is required")
        if size == 0:
            return ""
        if self._position >= len(self._buffer):
            return ""
        remaining = self._buffer[self._position:]
        newline = remaining.find("\n")
        if newline < 0:
            end = len(self._buffer)
        else:
            end = self._position + newline + 1
        if size > 0 and end - self._position > size:
            end = self._position + size
        result = self._buffer[self._position:end]
        self._position = end
        return result

    def readlines(self, hint=-1):
        self._check_open()
        if hint is None:
            hint = -1
        elif not isinstance(hint, int):
            raise TypeError("an integer is required")
        lines = []
        total = 0
        while True:
            line = self.readline()
            if line == "":
                break
            lines.append(line)
            total += len(line)
            if hint > 0 and total >= hint:
                break
        return lines

    def seek(self, offset, whence=0):
        self._check_open()
        if not isinstance(offset, int):
            raise TypeError("an integer is required")
        if not isinstance(whence, int):
            raise TypeError("an integer is required")
        if whence == 0:
            target = offset
        elif whence == 1:
            target = self._position + offset
        elif whence == 2:
            target = len(self._buffer) + offset
        else:
            raise ValueError("Invalid whence (" + str(whence) +
                             ", should be 0, 1 or 2)")
        if target < 0:
            raise ValueError("Negative seek position " + str(target))
        self._position = target
        return target

    def tell(self):
        self._check_open()
        return self._position

    def truncate(self, size=None):
        self._check_open()
        if size is None:
            size = self._position
        elif not isinstance(size, int):
            raise TypeError("an integer is required")
        if size < 0:
            raise ValueError("negative size value " + str(size))
        if size < len(self._buffer):
            self._buffer = self._buffer[:size]
        return size

    def getvalue(self):
        self._check_open()
        return self._buffer

    def flush(self):
        return None

    def close(self):
        if not self._closed:
            self._closed = True
            self._buffer = ""
            self._position = 0
        return None

    def __iter__(self):
        self._check_open()
        while True:
            line = self.readline()
            if line == "":
                break
            yield line

    def __enter__(self):
        self._check_open()
        return self

    def __exit__(self, exc_type, exc_value, traceback):
        self.close()
        return None


class BytesIO:
    def __init__(self, initial_bytes=b""):
        if initial_bytes is None:
            initial_bytes = b""
        if not isinstance(initial_bytes, (bytes, bytearray)):
            raise TypeError("a bytes-like object is required, not '" +
                            type(initial_bytes).__name__ + "'")
        self._buffer = bytearray(initial_bytes)
        self._position = 0
        self._closed = False

    @property
    def closed(self):
        return self._closed

    def _check_open(self):
        if self._closed:
            raise ValueError("I/O operation on closed file")

    def write(self, data):
        self._check_open()
        if not isinstance(data, (bytes, bytearray)):
            raise TypeError("a bytes-like object is required, not '" +
                            type(data).__name__ + "'")
        payload = bytes(data)
        while len(self._buffer) < self._position:
            self._buffer.append(0)
        start = self._position
        end = start + len(payload)
        self._buffer[start:end] = payload
        self._position = end
        return len(payload)

    def writelines(self, lines):
        self._check_open()
        for line in lines:
            self.write(line)
        return None

    def read(self, size=-1):
        self._check_open()
        if size is None:
            size = -1
        elif not isinstance(size, int):
            raise TypeError("an integer is required")
        if size < 0:
            end = len(self._buffer)
        else:
            end = self._position + size
            if end > len(self._buffer):
                end = len(self._buffer)
        start = self._position
        self._position = end
        return bytes(self._buffer[start:end])

    def readline(self, size=-1):
        self._check_open()
        if size is None:
            size = -1
        elif not isinstance(size, int):
            raise TypeError("an integer is required")
        if size == 0:
            return b""
        start = self._position
        if start >= len(self._buffer):
            return b""
        limit = len(self._buffer)
        index = start
        count = 0
        while index < limit:
            if size > 0 and count >= size:
                break
            count += 1
            byte = self._buffer[index]
            index += 1
            if byte == 10:
                break
        self._position = index
        return bytes(self._buffer[start:index])

    def readlines(self, hint=-1):
        self._check_open()
        if hint is None:
            hint = -1
        elif not isinstance(hint, int):
            raise TypeError("an integer is required")
        lines = []
        total = 0
        while True:
            line = self.readline()
            if len(line) == 0:
                break
            lines.append(line)
            total += len(line)
            if hint > 0 and total >= hint:
                break
        return lines

    def seek(self, offset, whence=0):
        self._check_open()
        if not isinstance(offset, int):
            raise TypeError("an integer is required")
        if not isinstance(whence, int):
            raise TypeError("an integer is required")
        if whence == 0:
            target = offset
        elif whence == 1:
            target = self._position + offset
        elif whence == 2:
            target = len(self._buffer) + offset
        else:
            raise ValueError("Invalid whence (" + str(whence) +
                             ", should be 0, 1 or 2)")
        if target < 0:
            raise ValueError("Negative seek position " + str(target))
        self._position = target
        return target

    def tell(self):
        self._check_open()
        return self._position

    def truncate(self, size=None):
        self._check_open()
        if size is None:
            size = self._position
        elif not isinstance(size, int):
            raise TypeError("an integer is required")
        if size < 0:
            raise ValueError("negative size value " + str(size))
        if size < len(self._buffer):
            self._buffer = self._buffer[:size]
        return size

    def getvalue(self):
        self._check_open()
        return bytes(self._buffer)

    def flush(self):
        return None

    def close(self):
        if not self._closed:
            self._closed = True
            self._buffer = bytearray()
            self._position = 0
        return None

    def __iter__(self):
        self._check_open()
        while True:
            line = self.readline()
            if len(line) == 0:
                break
            yield line

    def __enter__(self):
        self._check_open()
        return self

    def __exit__(self, exc_type, exc_value, traceback):
        self.close()
        return None
