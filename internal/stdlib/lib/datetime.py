# datetime -- pinned pure-Python subset for Scute (P11.03).
#
# Supported: date, time, datetime, timedelta, timezone and tzinfo, with
# MINYEAR = 1 and MAXYEAR = 9999.
#
# Surface:
# * date: constructors with validation, year/month/day, replace, weekday,
#   isoweekday, toordinal, fromordinal, isoformat, str/repr, equality,
#   ordering, hashing, date +/- timedelta (days), date - date, date.today(),
#   date.fromisoformat and date.fromtimestamp.
# * time: constructor with hour/minute/second/microsecond/tzinfo/fold,
#   replace, isoformat(timespec), str/repr, equality/ordering/hashing and
#   tzinfo delegation (utcoffset/dst/tzname).
# * datetime: date plus time fields, replace, date()/time()/timetz(),
#   isoformat(sep, timespec), str/repr, comparisons, aware/naive arithmetic
#   with timedelta, datetime - datetime, combine, now(tz), utcnow(), today(),
#   fromtimestamp, isoformat parsing and *_fromisoformat.
# * timedelta: constructor with days/seconds/microseconds/milliseconds/
#   minutes/hours/weeks including int and float inputs (nearest microsecond,
#   half-to-even), normalized days/seconds/microseconds, total_seconds,
#   str/repr, comparisons, +/- timedelta, * and / by int/float/timedelta,
#   //, unary plus/minus/abs and bool.
# * timezone: fixed offset with validation, timezone.utc, utcoffset, tzname,
#   dst, fromutc, equality/hash, str/repr; tzinfo base class with
#   utcoffset/dst/tzname/fromutc.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * Local time zone data is unavailable. date.today(), datetime.now() with
#   no tz argument, datetime.utcnow() and datetime.today() return UTC wall
#   time; naive timestamp conversions (fromtimestamp(tz=None)) also use UTC.
#   datetime.now(timezone.utc) and fixed-offset timezones are exact.
# * tzinfo.fromutc applies the tzinfo's utcoffset directly and does not model
#   DST transitions or historical zone rules; only timezone fixed offsets
#   and custom tzinfo subclasses implementing utcoffset are meaningful.
# * strftime/strptime, calendar/timezone offset seconds-free zones,
#   fold-aware ambiguity resolution, isocalendar, astimezone, timestamp,
#   timezone.utcfromtimestamp deprecation warnings, __format__ and pickling
#   are absent.
# * hash() values are deterministic small integers built from the normalized
#   ordinal/microsecond key rather than CPython's per-process date hashes;
#   equal objects still hash equally.
# * Exceptions are raised with CPython-shaped ValueError/TypeError messages
#   for the common constructor validation paths; some edge messages differ.
# * fromisoformat accepts the common extended and basic ISO date/time forms
#   (YYYY-MM-DD / YYYYMMDD, HH:MM[:SS[.f]] / HHMMSS[.f], T or space
#   separator, Z or +-HH:MM[:SS[.f]] offsets). Week dates, ordinal dates and
#   unusual separators are rejected with ValueError.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

import time as _time_mod

__all__ = [
    "MINYEAR", "MAXYEAR", "date", "time", "datetime", "timedelta", "timezone",
    "tzinfo",
]

MINYEAR = 1
MAXYEAR = 9999
_DIGITS = "0123456789"
_US_PER_SECOND = 1000000
_US_PER_DAY = 86400000000
_DAYS_IN_MONTH = [0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]
_DAYS_BEFORE_MONTH = [0, 0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334]
_EPOCH_ORDINAL = 719163


class _Missing:
    pass


_MISSING = _Missing()


def _is_leap(year):
    if year % 4 != 0:
        return False
    if year % 100 != 0:
        return True
    return year % 400 == 0


def _days_in_month(year, month):
    if month == 2 and _is_leap(year):
        return 29
    return _DAYS_IN_MONTH[month]


def _check_int(value, what):
    if not isinstance(value, int):
        raise TypeError("integer argument expected, got " + type(value).__name__)


def _check_date_fields(year, month, day):
    _check_int(year, "year")
    _check_int(month, "month")
    _check_int(day, "day")
    if year < MINYEAR or year > MAXYEAR:
        raise ValueError("year " + str(year) + " is out of range")
    if month < 1 or month > 12:
        raise ValueError("month must be in 1..12")
    last = _days_in_month(year, month)
    if day < 1 or day > last:
        raise ValueError("day is out of range for month")


def _check_time_fields(hour, minute, second, microsecond, fold):
    _check_int(hour, "hour")
    _check_int(minute, "minute")
    _check_int(second, "second")
    _check_int(microsecond, "microsecond")
    _check_int(fold, "fold")
    if hour < 0 or hour > 23:
        raise ValueError("hour must be in 0..23")
    if minute < 0 or minute > 59:
        raise ValueError("minute must be in 0..59")
    if second < 0 or second > 59:
        raise ValueError("second must be in 0..59")
    if microsecond < 0 or microsecond > 999999:
        raise ValueError("microsecond must be in 0..999999")
    if fold != 0 and fold != 1:
        raise ValueError("fold must be either 0 or 1")


def _check_tzinfo(value):
    if value is None:
        return
    if not isinstance(value, _TZBase):
        raise TypeError("tzinfo argument must be None or of a tzinfo subclass")


def _days_before_year(year):
    y = year - 1
    return y * 365 + y // 4 - y // 100 + y // 400


def _days_before_month(year, month):
    days = _DAYS_BEFORE_MONTH[month]
    if month > 2 and _is_leap(year):
        days += 1
    return days


def _to_ordinal(year, month, day):
    return _days_before_year(year) + _days_before_month(year, month) + day


def _from_ordinal(ordinal):
    if not isinstance(ordinal, int):
        raise TypeError("integer argument expected, got " + type(ordinal).__name__)
    if ordinal < 1:
        raise ValueError("ordinal must be >= 1")
    if ordinal > 3652059:
        raise ValueError("ordinal must be <= 3652059")
    low = MINYEAR
    high = MAXYEAR
    while low < high:
        mid = (low + high + 1) // 2
        if _days_before_year(mid) < ordinal:
            low = mid
        else:
            high = mid - 1
    year = low
    day_of_year = ordinal - _days_before_year(year)
    month = 1
    while month <= 12:
        length = _days_in_month(year, month)
        if day_of_year <= length:
            break
        day_of_year -= length
        month += 1
    return year, month, day_of_year


def _pad(number, width):
    text = str(number)
    while len(text) < width:
        text = "0" + text
    return text


def _round_half_even(value):
    if value >= 0:
        lower = int(value)
        fraction = value - lower
        if fraction > 0.5:
            return lower + 1
        if fraction < 0.5:
            return lower
        if lower % 2 == 0:
            return lower
        return lower + 1
    return -_round_half_even(-value)


def _hash_combine(left, right):
    return (left * 1000003 + right) % 2147483647


def _parse_int(text, start, end):
    if end <= start:
        raise ValueError("Invalid isoformat string: " + repr(text))
    index = start
    while index < end:
        if text[index] not in _DIGITS:
            raise ValueError("Invalid isoformat string: " + repr(text))
        index += 1
    return int(text[start:end])


def _format_clock(hour, minute, second, microsecond, timespec):
    if timespec == "auto":
        text = _pad(hour, 2) + ":" + _pad(minute, 2) + ":" + _pad(second, 2)
        if microsecond != 0:
            text += "." + _pad(microsecond, 6)
        return text
    if timespec == "hours":
        return _pad(hour, 2)
    if timespec == "minutes":
        return _pad(hour, 2) + ":" + _pad(minute, 2)
    if timespec == "seconds":
        return _pad(hour, 2) + ":" + _pad(minute, 2) + ":" + _pad(second, 2)
    if timespec == "milliseconds":
        return (_pad(hour, 2) + ":" + _pad(minute, 2) + ":" + _pad(second, 2)
                + "." + _pad(microsecond // 1000, 3))
    if timespec == "microseconds":
        return (_pad(hour, 2) + ":" + _pad(minute, 2) + ":" + _pad(second, 2)
                + "." + _pad(microsecond, 6))
    raise ValueError("Unknown timespec value")


def _format_offset(offset):
    total = offset._total_us()
    sign = "+"
    if total < 0:
        sign = "-"
        total = -total
    seconds = total // _US_PER_SECOND
    micro = total % _US_PER_SECOND
    hours = seconds // 3600
    minutes = (seconds % 3600) // 60
    secs = seconds % 60
    text = sign + _pad(hours, 2) + ":" + _pad(minutes, 2)
    if secs != 0 or micro != 0:
        text += ":" + _pad(secs, 2)
    if micro != 0:
        text += "." + _pad(micro, 6)
    return text


class timedelta:
    def __init__(self, days=0, seconds=0, microseconds=0, milliseconds=0,
                 minutes=0, hours=0, weeks=0):
        components = (
            (days, _US_PER_DAY),
            (seconds, _US_PER_SECOND),
            (microseconds, 1),
            (milliseconds, 1000),
            (minutes, 60000000),
            (hours, 3600000000),
            (weeks, 7 * _US_PER_DAY),
        )
        integer_us = 0
        float_us = 0.0
        has_float = False
        for pair in components:
            value = pair[0]
            factor = pair[1]
            if isinstance(value, int):
                integer_us += value * factor
            elif isinstance(value, float):
                float_us += value * factor
                has_float = True
            else:
                raise TypeError("unsupported type for timedelta component: " + type(value).__name__)
        total = integer_us
        if has_float:
            total += _round_half_even(float_us)
        days_value = total // _US_PER_DAY
        remainder = total % _US_PER_DAY
        self._days_ = days_value
        self._seconds_ = remainder // _US_PER_SECOND
        self._microseconds_ = remainder % _US_PER_SECOND

    @property
    def days(self):
        return self._days_

    @property
    def seconds(self):
        return self._seconds_

    @property
    def microseconds(self):
        return self._microseconds_

    def _total_us(self):
        return (self._days_ * _US_PER_DAY +
                self._seconds_ * _US_PER_SECOND +
                self._microseconds_)

    def total_seconds(self):
        return (self._days_ * 86400.0 + self._seconds_ +
                self._microseconds_ / 1000000.0)

    def __repr__(self):
        parts = []
        if self._days_ != 0:
            parts.append("days=" + str(self._days_))
        if self._seconds_ != 0:
            parts.append("seconds=" + str(self._seconds_))
        if self._microseconds_ != 0:
            parts.append("microseconds=" + str(self._microseconds_))
        if len(parts) == 0:
            return "datetime.timedelta(0)"
        return "datetime.timedelta(" + ", ".join(parts) + ")"

    def __str__(self):
        day_text = ""
        days = self._days_
        if days != 0:
            if days == 1 or days == -1:
                unit = " day"
            else:
                unit = " days"
            day_text = str(days) + unit + ", "
        hours = self._seconds_ // 3600
        minutes = (self._seconds_ % 3600) // 60
        seconds = self._seconds_ % 60
        clock = str(hours) + ":" + _pad(minutes, 2) + ":" + _pad(seconds, 2)
        if self._microseconds_ != 0:
            clock += "." + _pad(self._microseconds_, 6)
        return day_text + clock

    def __bool__(self):
        return self._total_us() != 0

    def __hash__(self):
        return self._total_us() % 2147483647

    def __eq__(self, other):
        if not isinstance(other, timedelta):
            return NotImplemented
        return self._total_us() == other._total_us()

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result

    def __lt__(self, other):
        if not isinstance(other, timedelta):
            return NotImplemented
        return self._total_us() < other._total_us()

    def __le__(self, other):
        if not isinstance(other, timedelta):
            return NotImplemented
        return self._total_us() <= other._total_us()

    def __gt__(self, other):
        if not isinstance(other, timedelta):
            return NotImplemented
        return self._total_us() > other._total_us()

    def __ge__(self, other):
        if not isinstance(other, timedelta):
            return NotImplemented
        return self._total_us() >= other._total_us()

    def __add__(self, other):
        if isinstance(other, timedelta):
            return timedelta(microseconds=self._total_us() + other._total_us())
        if isinstance(other, datetime):
            return other.__add__(self)
        if isinstance(other, date):
            return other.__add__(self)
        return NotImplemented

    def __radd__(self, other):
        return self.__add__(other)

    def __sub__(self, other):
        if not isinstance(other, timedelta):
            return NotImplemented
        return timedelta(microseconds=self._total_us() - other._total_us())

    def __neg__(self):
        return timedelta(microseconds=-self._total_us())

    def __pos__(self):
        return timedelta(microseconds=self._total_us())

    def __abs__(self):
        total = self._total_us()
        if total < 0:
            total = -total
        return timedelta(microseconds=total)

    def __mul__(self, other):
        if isinstance(other, int):
            return timedelta(microseconds=self._total_us() * other)
        if isinstance(other, float):
            return timedelta(microseconds=self._total_us() * other)
        return NotImplemented

    def __rmul__(self, other):
        return self.__mul__(other)

    def __truediv__(self, other):
        if isinstance(other, timedelta):
            return self._total_us() / other._total_us()
        if isinstance(other, int):
            return timedelta(microseconds=self._total_us() / other)
        if isinstance(other, float):
            return timedelta(microseconds=self._total_us() / other)
        return NotImplemented

    def __floordiv__(self, other):
        if isinstance(other, timedelta):
            return self._total_us() // other._total_us()
        if isinstance(other, int):
            return timedelta(microseconds=self._total_us() // other)
        return NotImplemented

    def __mod__(self, other):
        if isinstance(other, timedelta):
            return timedelta(microseconds=self._total_us() % other._total_us())
        if isinstance(other, int):
            return timedelta(microseconds=self._total_us() % other)
        return NotImplemented


class tzinfo:
    def utcoffset(self, dt):
        raise NotImplementedError("tzinfo subclass must implement utcoffset")

    def dst(self, dt):
        raise NotImplementedError("tzinfo subclass must implement dst")

    def tzname(self, dt):
        raise NotImplementedError("tzinfo subclass must implement tzname")

    def fromutc(self, dt):
        offset = self.utcoffset(dt)
        if offset is None:
            return dt
        return (dt + offset).replace(tzinfo=self)

    def __repr__(self):
        return "<" + type(self).__name__ + " object>"


_TZBase = tzinfo


class timezone(tzinfo):
    def __init__(self, offset, name=None):
        if not isinstance(offset, timedelta):
            raise TypeError("offset must be a timedelta")
        total = offset._total_us()
        if total <= -_US_PER_DAY or total >= _US_PER_DAY:
            raise ValueError(
                "offset must be a timedelta strictly between "
                "-timedelta(hours=24) and timedelta(hours=24), not " +
                repr(offset))
        if name is not None and not isinstance(name, str):
            raise TypeError("name must be a string or None")
        if total == 0 and name is None:
            name = "UTC"
        self._offset = offset
        self._name = name

    def utcoffset(self, dt):
        return self._offset

    def dst(self, dt):
        return None

    def tzname(self, dt):
        if self._name is not None:
            return self._name
        if self._offset._total_us() == 0:
            return "UTC"
        return "UTC" + _format_offset(self._offset)

    def fromutc(self, dt):
        return (dt + self._offset).replace(tzinfo=self)

    def __eq__(self, other):
        if not isinstance(other, timezone):
            return NotImplemented
        return self._offset == other._offset and self._name == other._name

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result

    def __hash__(self):
        value = self._offset._total_us() % 2147483647
        if self._name is not None:
            for character in self._name:
                value = (value * 31 + ord(character)) % 2147483647
        return value

    def __str__(self):
        if self._name is not None:
            return self._name
        if self._offset._total_us() == 0:
            return "UTC"
        return "UTC" + _format_offset(self._offset)

    def __repr__(self):
        if self._offset._total_us() == 0 and (self._name is None or self._name == "UTC"):
            return "datetime.timezone.utc"
        if self._name is None:
            return "datetime.timezone(" + repr(self._offset) + ")"
        return "datetime.timezone(" + repr(self._offset) + ", " + repr(self._name) + ")"


timezone.utc = timezone(timedelta(0), "UTC")


def _now_utc_parts():
    seconds = _time_mod.time()
    whole = int(seconds)
    fraction = seconds - whole
    micro = int(fraction * 1000000.0 + 0.5)
    if micro >= 1000000:
        micro -= 1000000
        whole += 1
    total_us = whole * _US_PER_SECOND + micro
    days = total_us // _US_PER_DAY
    remainder = total_us % _US_PER_DAY
    year, month, day = _from_ordinal(_EPOCH_ORDINAL + days)
    seconds_of_day = remainder // _US_PER_SECOND
    microsecond = remainder % _US_PER_SECOND
    hour = seconds_of_day // 3600
    minute = (seconds_of_day % 3600) // 60
    second = seconds_of_day % 60
    return year, month, day, hour, minute, second, microsecond


def _utc_from_timestamp(timestamp):
    value = float(timestamp)
    whole = int(value)
    fraction = value - whole
    if fraction < 0:
        fraction += 1.0
        whole -= 1
    micro = int(fraction * 1000000.0 + 0.5)
    if micro >= 1000000:
        micro -= 1000000
        whole += 1
    total_us = whole * _US_PER_SECOND + micro
    days = total_us // _US_PER_DAY
    remainder = total_us % _US_PER_DAY
    ordinal = _EPOCH_ORDINAL + days
    if ordinal < 1 or ordinal > 3652059:
        raise OverflowError("date value out of range")
    year, month, day = _from_ordinal(ordinal)
    seconds_of_day = remainder // _US_PER_SECOND
    microsecond = remainder % _US_PER_SECOND
    return (year, month, day, seconds_of_day // 3600,
            (seconds_of_day % 3600) // 60, seconds_of_day % 60, microsecond)


class date:
    def __init__(self, year, month, day):
        _check_date_fields(year, month, day)
        self._year = year
        self._month = month
        self._day = day

    @property
    def year(self):
        return self._year

    @property
    def month(self):
        return self._month

    @property
    def day(self):
        return self._day

    @classmethod
    def fromordinal(cls, n):
        year, month, day = _from_ordinal(n)
        return cls(year, month, day)

    @classmethod
    def fromisoformat(cls, date_string):
        if not isinstance(date_string, str):
            raise TypeError("fromisoformat: argument must be str")
        year, month, day = _parse_iso_date(date_string, 0)
        if len(date_string) != _iso_date_length(date_string, 0):
            raise ValueError("Invalid isoformat string: " + repr(date_string))
        return cls(year, month, day)

    @classmethod
    def fromtimestamp(cls, timestamp):
        year, month, day, hour, minute, second, micro = _utc_from_timestamp(timestamp)
        return cls(year, month, day)

    @classmethod
    def today(cls):
        year, month, day, hour, minute, second, micro = _now_utc_parts()
        return cls(year, month, day)

    def replace(self, year=_MISSING, month=_MISSING, day=_MISSING):
        if year is _MISSING:
            year = self._year
        if month is _MISSING:
            month = self._month
        if day is _MISSING:
            day = self._day
        return type(self)(year, month, day)

    def weekday(self):
        return (self.toordinal() - 1) % 7

    def isoweekday(self):
        return self.weekday() + 1

    def toordinal(self):
        return _to_ordinal(self._year, self._month, self._day)

    def isoformat(self):
        return _pad(self._year, 4) + "-" + _pad(self._month, 2) + "-" + _pad(self._day, 2)

    def __str__(self):
        return self.isoformat()

    def __repr__(self):
        return ("datetime.date(" + str(self._year) + ", " + str(self._month) +
                ", " + str(self._day) + ")")

    def __hash__(self):
        return self.toordinal() % 2147483647

    def _date_fields_equal(self, other):
        return (self._year == other._year and self._month == other._month and
                self._day == other._day)

    def __eq__(self, other):
        if not isinstance(other, date):
            return NotImplemented
        if isinstance(self, datetime) or isinstance(other, datetime):
            if not (isinstance(self, datetime) and isinstance(other, datetime)):
                return False
            return self._datetime_compare(other) == 0
        return self._date_fields_equal(other)

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result

    def __lt__(self, other):
        if isinstance(self, datetime) or isinstance(other, datetime):
            if isinstance(self, datetime) and isinstance(other, datetime):
                return self._datetime_compare(other) < 0
            return NotImplemented
        if not isinstance(other, date):
            return NotImplemented
        return self.toordinal() < other.toordinal()

    def __le__(self, other):
        if isinstance(self, datetime) or isinstance(other, datetime):
            if isinstance(self, datetime) and isinstance(other, datetime):
                return self._datetime_compare(other) <= 0
            return NotImplemented
        if not isinstance(other, date):
            return NotImplemented
        return self.toordinal() <= other.toordinal()

    def __gt__(self, other):
        if isinstance(self, datetime) or isinstance(other, datetime):
            if isinstance(self, datetime) and isinstance(other, datetime):
                return self._datetime_compare(other) > 0
            return NotImplemented
        if not isinstance(other, date):
            return NotImplemented
        return self.toordinal() > other.toordinal()

    def __ge__(self, other):
        if isinstance(self, datetime) or isinstance(other, datetime):
            if isinstance(self, datetime) and isinstance(other, datetime):
                return self._datetime_compare(other) >= 0
            return NotImplemented
        if not isinstance(other, date):
            return NotImplemented
        return self.toordinal() >= other.toordinal()

    def __add__(self, other):
        if not isinstance(other, timedelta):
            return NotImplemented
        year, month, day = _from_ordinal(self.toordinal() + other._days_)
        return type(self)(year, month, day)

    def __radd__(self, other):
        if isinstance(other, timedelta):
            return self.__add__(other)
        return NotImplemented

    def __sub__(self, other):
        if isinstance(other, timedelta):
            year, month, day = _from_ordinal(self.toordinal() - other._days_)
            return type(self)(year, month, day)
        if isinstance(other, date):
            if isinstance(self, datetime) or isinstance(other, datetime):
                return NotImplemented
            return timedelta(days=self.toordinal() - other.toordinal())
        return NotImplemented


date.min = date(MINYEAR, 1, 1)
date.max = date(MAXYEAR, 12, 31)
date.resolution = timedelta(days=1)


def _parse_iso_date(text, start):
    length = len(text)
    if length - start < 8:
        raise ValueError("Invalid isoformat string: " + repr(text))
    if length - start >= 10 and text[start + 4] == "-":
        year = _parse_int(text, start, start + 4)
        if text[start + 7] != "-":
            raise ValueError("Invalid isoformat string: " + repr(text))
        month = _parse_int(text, start + 5, start + 7)
        day = _parse_int(text, start + 8, start + 10)
        _check_date_fields(year, month, day)
        return year, month, day
    year = _parse_int(text, start, start + 4)
    month = _parse_int(text, start + 4, start + 6)
    day = _parse_int(text, start + 6, start + 8)
    _check_date_fields(year, month, day)
    return year, month, day


def _iso_date_length(text, start):
    if len(text) - start >= 10 and text[start + 4] == "-":
        return start + 10
    return start + 8


def _parse_iso_time(text, start):
    length = len(text)
    if length - start < 2:
        raise ValueError("Invalid isoformat string: " + repr(text))
    position = start
    if length - start >= 5 and text[start + 2] == ":":
        hour = _parse_int(text, start, start + 2)
        minute = _parse_int(text, start + 3, start + 5)
        position = start + 5
        second = 0
        microsecond = 0
        if position < length and text[position] == ":":
            if position + 3 > length:
                raise ValueError("Invalid isoformat string: " + repr(text))
            second = _parse_int(text, position + 1, position + 3)
            position += 3
            if position < length and text[position] == ".":
                position += 1
                digits_start = position
                while position < length and text[position] in _DIGITS:
                    position += 1
                digits = text[digits_start:position]
                if len(digits) == 0:
                    raise ValueError("Invalid isoformat string: " + repr(text))
                microsecond = _parse_fraction(digits)
    else:
        digits_end = start
        while digits_end < length and text[digits_end] in _DIGITS:
            digits_end += 1
        digits = text[start:digits_end]
        if len(digits) == 2:
            hour = int(digits)
            minute = 0
            second = 0
            microsecond = 0
            position = digits_end
        elif len(digits) == 4:
            hour = int(digits[0:2])
            minute = int(digits[2:4])
            second = 0
            microsecond = 0
            position = digits_end
        elif len(digits) == 6:
            hour = int(digits[0:2])
            minute = int(digits[2:4])
            second = int(digits[4:6])
            microsecond = 0
            position = digits_end
            if position < length and text[position] == ".":
                position += 1
                digits_start = position
                while position < length and text[position] in _DIGITS:
                    position += 1
                frac = text[digits_start:position]
                if len(frac) == 0:
                    raise ValueError("Invalid isoformat string: " + repr(text))
                microsecond = _parse_fraction(frac)
        else:
            raise ValueError("Invalid isoformat string: " + repr(text))
    return hour, minute, second, microsecond, position


def _parse_fraction(digits):
    if len(digits) > 6:
        digits = digits[:6]
    value = int(digits)
    remaining = 6 - len(digits)
    while remaining > 0:
        value *= 10
        remaining -= 1
    return value


def _parse_iso_tz(text, position):
    length = len(text)
    if position >= length:
        return None, position
    character = text[position]
    if character == "Z":
        return timezone.utc, position + 1
    if character != "+" and character != "-":
        return None, position
    sign = 1
    if character == "-":
        sign = -1
    position += 1
    if length - position < 2:
        raise ValueError("Invalid isoformat string: " + repr(text))
    if length - position >= 5 and text[position + 2] == ":":
        hour = _parse_int(text, position, position + 2)
        minute = _parse_int(text, position + 3, position + 5)
        position += 5
    elif length - position >= 4 and text[position + 2] != ":":
        hour = _parse_int(text, position, position + 2)
        minute = _parse_int(text, position + 2, position + 4)
        position += 4
    elif (length - position == 2 and
          text[position] in _DIGITS and text[position + 1] in _DIGITS):
        hour = _parse_int(text, position, position + 2)
        minute = 0
        position += 2
    else:
        raise ValueError("Invalid isoformat string: " + repr(text))
    second = 0
    microsecond = 0
    if position < length and text[position] == ":":
        if position + 3 > length:
            raise ValueError("Invalid isoformat string: " + repr(text))
        second = _parse_int(text, position + 1, position + 3)
        position += 3
        if position < length and text[position] == ".":
            position += 1
            digits_start = position
            while position < length and text[position] in _DIGITS:
                position += 1
            digits = text[digits_start:position]
            if len(digits) == 0:
                raise ValueError("Invalid isoformat string: " + repr(text))
            microsecond = _parse_fraction(digits)
    if hour > 23 or minute > 59 or second > 59:
        raise ValueError("Invalid isoformat string: " + repr(text))
    offset = timedelta(hours=sign * hour, minutes=sign * minute,
                       seconds=sign * second, microseconds=sign * microsecond)
    return timezone(offset), position


class time:
    def __init__(self, hour=0, minute=0, second=0, microsecond=0, tzinfo=None, *, fold=0):
        _check_time_fields(hour, minute, second, microsecond, fold)
        _check_tzinfo(tzinfo)
        self._hour = hour
        self._minute = minute
        self._second = second
        self._microsecond = microsecond
        self._tzinfo = tzinfo
        self._fold = fold

    @property
    def hour(self):
        return self._hour

    @property
    def minute(self):
        return self._minute

    @property
    def second(self):
        return self._second

    @property
    def microsecond(self):
        return self._microsecond

    @property
    def tzinfo(self):
        return self._tzinfo

    @property
    def fold(self):
        return self._fold

    @classmethod
    def fromisoformat(cls, time_string):
        if not isinstance(time_string, str):
            raise TypeError("fromisoformat: argument must be str")
        hour, minute, second, microsecond, position = _parse_iso_time(time_string, 0)
        tz_value = None
        if position < len(time_string):
            tz_value, position = _parse_iso_tz(time_string, position)
        if position != len(time_string):
            raise ValueError("Invalid isoformat string: " + repr(time_string))
        _check_time_fields(hour, minute, second, microsecond, 0)
        return cls(hour, minute, second, microsecond, tz_value)

    def replace(self, hour=_MISSING, minute=_MISSING, second=_MISSING,
                microsecond=_MISSING, tzinfo=_MISSING, *, fold=_MISSING):
        if hour is _MISSING:
            hour = self._hour
        if minute is _MISSING:
            minute = self._minute
        if second is _MISSING:
            second = self._second
        if microsecond is _MISSING:
            microsecond = self._microsecond
        if tzinfo is _MISSING:
            tzinfo = self._tzinfo
        if fold is _MISSING:
            fold = self._fold
        return type(self)(hour, minute, second, microsecond, tzinfo, fold=fold)

    def utcoffset(self):
        if self._tzinfo is None:
            return None
        return self._tzinfo.utcoffset(None)

    def dst(self):
        if self._tzinfo is None:
            return None
        return self._tzinfo.dst(None)

    def tzname(self):
        if self._tzinfo is None:
            return None
        return self._tzinfo.tzname(None)

    def _offset_us(self):
        offset = self.utcoffset()
        if offset is None:
            return 0
        return offset._total_us()

    def _is_aware(self):
        return self.utcoffset() is not None

    def _wall_us(self):
        return ((self._hour * 3600 + self._minute * 60 + self._second) *
                _US_PER_SECOND + self._microsecond)

    def _compare_key(self):
        offset = self.utcoffset()
        if offset is None:
            return self._wall_us(), False
        return self._wall_us() - offset._total_us(), True

    def isoformat(self, timespec="auto"):
        clock = _format_clock(self._hour, self._minute, self._second,
                              self._microsecond, timespec)
        if self._tzinfo is None:
            return clock
        offset = self.utcoffset()
        if offset is None:
            return clock
        return clock + _format_offset(offset)

    def __str__(self):
        return self.isoformat()

    def __repr__(self):
        text = "datetime.time(" + str(self._hour) + ", " + str(self._minute)
        if self._second != 0 or self._microsecond != 0:
            text += ", " + str(self._second)
            if self._microsecond != 0:
                text += ", " + str(self._microsecond)
        if self._tzinfo is not None:
            text += ", tzinfo=" + repr(self._tzinfo)
        return text + ")"

    def __hash__(self):
        key, aware = self._compare_key()
        return key % 2147483647

    def __eq__(self, other):
        if not isinstance(other, time):
            return NotImplemented
        left, left_aware = self._compare_key()
        right, right_aware = other._compare_key()
        if left_aware != right_aware:
            return False
        return left == right

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result

    def _ordering_compare(self, other):
        left, left_aware = self._compare_key()
        right, right_aware = other._compare_key()
        if left_aware != right_aware:
            raise TypeError("can't compare offset-naive and offset-aware times")
        if left < right:
            return -1
        if left > right:
            return 1
        return 0

    def __lt__(self, other):
        if not isinstance(other, time):
            return NotImplemented
        return self._ordering_compare(other) < 0

    def __le__(self, other):
        if not isinstance(other, time):
            return NotImplemented
        return self._ordering_compare(other) <= 0

    def __gt__(self, other):
        if not isinstance(other, time):
            return NotImplemented
        return self._ordering_compare(other) > 0

    def __ge__(self, other):
        if not isinstance(other, time):
            return NotImplemented
        return self._ordering_compare(other) >= 0


class datetime(date):
    def __init__(self, year, month, day, hour=0, minute=0, second=0,
                 microsecond=0, tzinfo=None, *, fold=0):
        _check_date_fields(year, month, day)
        _check_time_fields(hour, minute, second, microsecond, fold)
        _check_tzinfo(tzinfo)
        self._year = year
        self._month = month
        self._day = day
        self._hour = hour
        self._minute = minute
        self._second = second
        self._microsecond = microsecond
        self._tzinfo = tzinfo
        self._fold = fold

    @property
    def hour(self):
        return self._hour

    @property
    def minute(self):
        return self._minute

    @property
    def second(self):
        return self._second

    @property
    def microsecond(self):
        return self._microsecond

    @property
    def tzinfo(self):
        return self._tzinfo

    @property
    def fold(self):
        return self._fold

    @classmethod
    def now(cls, tz=None):
        year, month, day, hour, minute, second, micro = _now_utc_parts()
        if tz is None:
            return cls(year, month, day, hour, minute, second, micro)
        _check_tzinfo(tz)
        utc_value = cls(year, month, day, hour, minute, second, micro, tz)
        return tz.fromutc(utc_value)

    @classmethod
    def utcnow(cls):
        year, month, day, hour, minute, second, micro = _now_utc_parts()
        return cls(year, month, day, hour, minute, second, micro)

    @classmethod
    def today(cls):
        year, month, day, hour, minute, second, micro = _now_utc_parts()
        return cls(year, month, day, hour, minute, second, micro)

    @classmethod
    def fromtimestamp(cls, timestamp, tz=None):
        year, month, day, hour, minute, second, micro = _utc_from_timestamp(timestamp)
        if tz is None:
            return cls(year, month, day, hour, minute, second, micro)
        _check_tzinfo(tz)
        utc_value = cls(year, month, day, hour, minute, second, micro, tz)
        return tz.fromutc(utc_value)

    @classmethod
    def utcfromtimestamp(cls, timestamp):
        year, month, day, hour, minute, second, micro = _utc_from_timestamp(timestamp)
        return cls(year, month, day, hour, minute, second, micro)

    @classmethod
    def combine(cls, date_part, time_part, tzinfo=_MISSING):
        if not isinstance(date_part, date):
            raise TypeError("date argument must be a date instance")
        if not isinstance(time_part, time):
            raise TypeError("time argument must be a time instance")
        if tzinfo is _MISSING:
            tz_value = time_part.tzinfo
        else:
            tz_value = tzinfo
        return cls(date_part.year, date_part.month, date_part.day,
                   time_part.hour, time_part.minute, time_part.second,
                   time_part.microsecond, tz_value, fold=time_part.fold)

    @classmethod
    def fromisoformat(cls, date_string):
        if not isinstance(date_string, str):
            raise TypeError("fromisoformat: argument must be str")
        year, month, day = _parse_iso_date(date_string, 0)
        position = _iso_date_length(date_string, 0)
        if position == len(date_string):
            return cls(year, month, day)
        position += 1
        hour, minute, second, microsecond, position = _parse_iso_time(date_string, position)
        tz_value = None
        if position < len(date_string):
            tz_value, position = _parse_iso_tz(date_string, position)
        if position != len(date_string):
            raise ValueError("Invalid isoformat string: " + repr(date_string))
        _check_time_fields(hour, minute, second, microsecond, 0)
        return cls(year, month, day, hour, minute, second, microsecond, tz_value)

    def date(self):
        return date(self._year, self._month, self._day)

    def time(self):
        return time(self._hour, self._minute, self._second, self._microsecond,
                    fold=self._fold)

    def timetz(self):
        return time(self._hour, self._minute, self._second, self._microsecond,
                    self._tzinfo, fold=self._fold)

    def replace(self, year=_MISSING, month=_MISSING, day=_MISSING,
                hour=_MISSING, minute=_MISSING, second=_MISSING,
                microsecond=_MISSING, tzinfo=_MISSING, *, fold=_MISSING):
        if year is _MISSING:
            year = self._year
        if month is _MISSING:
            month = self._month
        if day is _MISSING:
            day = self._day
        if hour is _MISSING:
            hour = self._hour
        if minute is _MISSING:
            minute = self._minute
        if second is _MISSING:
            second = self._second
        if microsecond is _MISSING:
            microsecond = self._microsecond
        if tzinfo is _MISSING:
            tzinfo = self._tzinfo
        if fold is _MISSING:
            fold = self._fold
        return type(self)(year, month, day, hour, minute, second,
                          microsecond, tzinfo, fold=fold)

    def utcoffset(self):
        if self._tzinfo is None:
            return None
        return self._tzinfo.utcoffset(self)

    def dst(self):
        if self._tzinfo is None:
            return None
        return self._tzinfo.dst(self)

    def tzname(self):
        if self._tzinfo is None:
            return None
        return self._tzinfo.tzname(self)

    def isoformat(self, sep="T", timespec="auto"):
        if not isinstance(sep, str):
            raise TypeError("isoformat() argument 1 must be str")
        if len(sep) != 1:
            raise ValueError("isoformat() argument 1 must be a single character")
        text = (self.date().isoformat() + sep +
                _format_clock(self._hour, self._minute, self._second,
                              self._microsecond, timespec))
        if self._tzinfo is not None:
            offset = self.utcoffset()
            if offset is not None:
                text += _format_offset(offset)
        return text

    def __str__(self):
        return self.isoformat(" ")

    def __repr__(self):
        text = ("datetime.datetime(" + str(self._year) + ", " +
                str(self._month) + ", " + str(self._day) + ", " +
                str(self._hour) + ", " + str(self._minute))
        if self._second != 0 or self._microsecond != 0:
            text += ", " + str(self._second)
            if self._microsecond != 0:
                text += ", " + str(self._microsecond)
        if self._tzinfo is not None:
            text += ", tzinfo=" + repr(self._tzinfo)
        return text + ")"

    def _wall_us(self):
        return (self.toordinal() * _US_PER_DAY +
                (self._hour * 3600 + self._minute * 60 + self._second) *
                _US_PER_SECOND + self._microsecond)

    def _compare_key(self):
        offset = self.utcoffset()
        if offset is None:
            return self._wall_us(), False
        return self._wall_us() - offset._total_us(), True

    def _datetime_compare(self, other):
        left, left_aware = self._compare_key()
        right, right_aware = other._compare_key()
        if left_aware != right_aware:
            raise TypeError("can't compare offset-naive and offset-aware datetimes")
        if left < right:
            return -1
        if left > right:
            return 1
        return 0

    def __hash__(self):
        key, aware = self._compare_key()
        return key % 2147483647

    def __eq__(self, other):
        if not isinstance(other, date):
            return NotImplemented
        if not isinstance(other, datetime):
            return False
        left, left_aware = self._compare_key()
        right, right_aware = other._compare_key()
        if left_aware != right_aware:
            return False
        return left == right

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result

    def __lt__(self, other):
        if not isinstance(other, datetime):
            return NotImplemented
        return self._datetime_compare(other) < 0

    def __le__(self, other):
        if not isinstance(other, datetime):
            return NotImplemented
        return self._datetime_compare(other) <= 0

    def __gt__(self, other):
        if not isinstance(other, datetime):
            return NotImplemented
        return self._datetime_compare(other) > 0

    def __ge__(self, other):
        if not isinstance(other, datetime):
            return NotImplemented
        return self._datetime_compare(other) >= 0

    def __add__(self, other):
        if not isinstance(other, timedelta):
            return NotImplemented
        total = self._wall_us() + other._total_us()
        ordinal = total // _US_PER_DAY
        remainder = total % _US_PER_DAY
        if ordinal < 1 or ordinal > 3652059:
            raise OverflowError("date value out of range")
        year, month, day = _from_ordinal(ordinal)
        seconds = remainder // _US_PER_SECOND
        micro = remainder % _US_PER_SECOND
        hour = seconds // 3600
        minute = (seconds % 3600) // 60
        second = seconds % 60
        return type(self)(year, month, day, hour, minute, second, micro,
                          self._tzinfo, fold=self._fold)

    def __radd__(self, other):
        if isinstance(other, timedelta):
            return self.__add__(other)
        return NotImplemented

    def __sub__(self, other):
        if isinstance(other, timedelta):
            return self.__add__(timedelta(microseconds=-other._total_us()))
        if not isinstance(other, datetime):
            return NotImplemented
        left, left_aware = self._compare_key()
        right, right_aware = other._compare_key()
        if left_aware != right_aware:
            raise TypeError("can't subtract offset-naive and offset-aware datetimes")
        return timedelta(microseconds=left - right)


datetime.min = datetime(MINYEAR, 1, 1)
datetime.max = datetime(MAXYEAR, 12, 31, 23, 59, 59, 999999)
datetime.resolution = timedelta(microseconds=1)
time.min = time(0, 0)
time.max = time(23, 59, 59, 999999)
time.resolution = timedelta(microseconds=1)
