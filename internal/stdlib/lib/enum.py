# enum -- pinned pure-Python subset for Scute (P11.03).
#
# Supported: Enum, IntEnum, StrEnum, Flag, IntFlag, auto, unique, member and
# EnumMeta.
#
# Enum classes are created by EnumMeta.__new__, which turns member assignments
# into enum member instances, resolves auto() values (sequential integers for
# Enum/IntEnum, powers of two for Flag/IntFlag, lowercased names for StrEnum),
# builds aliases for duplicate values, and records __members__, _member_map_,
# _member_names_ and _value2member_map_. Members expose .name/.value
# properties, CPython-shaped repr/str, identity equality (numeric equality for
# IntEnum/IntFlag/StrEnum), and Cls["NAME"] lookup through __class_getitem__.
# Composite Flag operations return existing members or a cached pseudo-member.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * Scute does not invoke metaclass __call__ hooks and does not iterate or
#   measure class objects. Therefore list(Color), len(Color) and iteration
#   over an enum class are not available; use Color.__members__ or
#   Color._member_names_. Value lookup through Color(value) is rejected with an
#   explicit TypeError; use Color["NAME"] or _value2member_map_.
# * IntEnum and StrEnum are standalone classes, not subclasses of int and str
#   (Scute built-in int/str cannot be subclassed). IntEnum implements int
#   comparison/arithmetic/conversion dunders; StrEnum implements str
#   conversion, comparison, concatenation and common string-method
#   delegation. isinstance(member, int) / isinstance(member, str) is False and
#   StrEnum's hash is a deterministic polynomial rather than str's hash.
# * Enum member creation calls cls(value) once with a module construction
#   guard so custom __init__(self, value) methods run; the member name is
#   assigned after __init__, so a custom __init__ sees _name_ as None.
# * __members__ is a plain dict (not mappingproxy), __abstractmethods__-style
#   immutability is absent, _missing_ and enum value coercion hooks are not
#   implemented, and members are not usable as class attributes in the
#   CPython internal _value_/__order__ metadata sense.
# * unique raises ValueError on duplicate member values; member(value) wraps a
#   value so EnumMeta treats it as a member.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

__all__ = [
    "Enum", "IntEnum", "StrEnum", "Flag", "IntFlag", "auto", "unique",
    "member", "EnumMeta",
]

_FUNCTION_TYPE = type(lambda: None)
_constructing = False


class _Missing:
    pass


_MISSING = _Missing()


class auto:
    @property
    def value(self):
        return None

    def __repr__(self):
        return "auto()"

    def __or__(self, other):
        return _AutoExpr("or", self, other)

    def __and__(self, other):
        return _AutoExpr("and", self, other)

    def __xor__(self, other):
        return _AutoExpr("xor", self, other)

    def __add__(self, other):
        return _AutoExpr("add", self, other)

    def __mul__(self, other):
        return _AutoExpr("mul", self, other)


class _AutoExpr:
    def __init__(self, op, left, right):
        self.op = op
        self.left = left
        self.right = right


class member:
    def __init__(self, value):
        self.value = value

    def __repr__(self):
        return "enum.member(" + repr(self.value) + ")"


class _Resolver:
    def __init__(self, is_flag, is_str):
        self.is_flag = is_flag
        self.is_str = is_str
        self.tokens = []
        self.token_values = []
        self.used = []
        self.next_int = 1

    def _token_index(self, token):
        index = 0
        while index < len(self.tokens):
            if self.tokens[index] is token:
                return index
            index += 1
        return -1

    def _is_used(self, value):
        for existing in self.used:
            if existing == value:
                return True
        return False

    def _resolve_auto(self, token, name):
        index = self._token_index(token)
        if index >= 0:
            return self.token_values[index]
        if self.is_str:
            value = name.lower()
        elif self.is_flag:
            candidate = 1
            while self._is_used(candidate):
                candidate = candidate * 2
            value = candidate
        else:
            candidate = self.next_int
            while self._is_used(candidate):
                candidate += 1
            value = candidate
            self.next_int = candidate + 1
        self.tokens.append(token)
        self.token_values.append(value)
        return value

    def _apply(self, op, left, right):
        if op == "or":
            return left | right
        if op == "and":
            return left & right
        if op == "xor":
            return left ^ right
        if op == "add":
            return left + right
        if op == "mul":
            return left * right
        raise TypeError("unsupported auto() expression")

    def resolve(self, raw, name):
        if isinstance(raw, auto):
            return self._resolve_auto(raw, name)
        if isinstance(raw, _AutoExpr):
            left = self.resolve(raw.left, name)
            right = self.resolve(raw.right, name)
            return self._apply(raw.op, left, right)
        if isinstance(raw, member):
            return self.resolve(raw.value, name)
        return raw

    def assign(self, name, raw):
        value = self.resolve(raw, name)
        if not self._is_used(value):
            self.used.append(value)
        return value


def _is_member_candidate(value):
    if isinstance(value, type):
        return False
    if isinstance(value, _FUNCTION_TYPE):
        return False
    if isinstance(value, property):
        return False
    try:
        if getattr(value, "__func__") is not None:
            return False
    except Exception:
        pass
    try:
        if getattr(value, "__isabstractmethod__", None) is not None:
            return False
    except Exception:
        pass
    return True


def _new_member(cls, value, name):
    global _constructing
    previous = _constructing
    _constructing = True
    try:
        instance = cls(value)
    finally:
        _constructing = previous
    setattr(instance, "_value_", value)
    setattr(instance, "_name_", name)
    return instance


def _values_equal(left, right):
    if isinstance(left, Enum) and isinstance(right, Enum):
        return left is right
    return left == right


class _AbstractMarker:
    pass


class EnumMeta(type):
    def __new__(mcs, name, bases, ns):
        is_flag = name == "Flag" or name == "IntFlag"
        is_int = name == "IntEnum" or name == "IntFlag"
        is_str = name == "StrEnum"
        for base in bases:
            if getattr(base, "_is_flag_", False):
                is_flag = True
            if getattr(base, "_is_int_", False):
                is_int = True
            if getattr(base, "_is_str_", False):
                is_str = True
        ignored = []
        if "_ignore_" in ns:
            raw_ignore = ns["_ignore_"]
            if isinstance(raw_ignore, str):
                ignored = raw_ignore.split()
            else:
                for item in raw_ignore:
                    ignored.append(item)
        resolver = _Resolver(is_flag, is_str)
        entries = []
        for key in ns:
            if key == "_ignore_":
                continue
            if key in ignored:
                continue
            if len(key) >= 4 and key.startswith("__") and key.endswith("__"):
                continue
            value = ns[key]
            if not _is_member_candidate(value):
                continue
            entries.append((key, resolver.assign(key, value)))
        cls = super().__new__(mcs, name, bases, ns)
        member_map = {}
        distinct = []
        aliases = []
        value_map = {}
        for key, value in entries:
            found = None
            for existing in distinct:
                if _values_equal(existing._value_, value):
                    found = existing
                    break
            if found is None:
                found = _new_member(cls, value, key)
                distinct.append(found)
                try:
                    value_map[value] = found
                except TypeError:
                    pass
            else:
                aliases.append((key, found._name_))
            setattr(cls, key, found)
            member_map[key] = found
        names = []
        for item in distinct:
            names.append(item._name_)
        setattr(cls, "__members__", member_map)
        setattr(cls, "_member_map_", member_map)
        setattr(cls, "_member_names_", names)
        setattr(cls, "_value_members_", distinct)
        setattr(cls, "_value2member_map_", value_map)
        setattr(cls, "_aliases_", aliases)
        setattr(cls, "_pseudo_members_", [])
        setattr(cls, "_is_flag_", is_flag)
        setattr(cls, "_is_int_", is_int)
        setattr(cls, "_is_str_", is_str)
        return cls


def _member_by_value(cls, value):
    for existing in getattr(cls, "_value_members_", ()):
        if _values_equal(existing._value_, value):
            return existing
    for pair in getattr(cls, "_pseudo_members_", ()):
        if _values_equal(pair[0], value):
            return pair[1]
    return None


def _flag_name(cls, value):
    if value == 0:
        return None
    parts = []
    remaining = value
    for existing in getattr(cls, "_value_members_", ()):
        item_value = existing._value_
        if item_value == 0:
            continue
        if isinstance(item_value, int) and item_value > 0:
            if (item_value & (item_value - 1)) == 0 and (remaining & item_value) == item_value:
                parts.append(existing._name_)
                remaining = remaining ^ item_value
    if remaining != 0:
        parts.append(str(remaining))
    if len(parts) == 0:
        return None
    return "|".join(parts)


class Enum(metaclass=EnumMeta):
    def __init__(self, value):
        if not _constructing:
            raise TypeError(
                "Enum value lookup via Cls(value) is not supported in Scute; "
                "use Cls['NAME'] or _value2member_map_")
        self._value_ = value
        self._name_ = None

    @property
    def name(self):
        return self._name_

    @property
    def value(self):
        return self._value_

    def __repr__(self):
        if self._name_ is None:
            return "<" + type(self).__name__ + ": " + repr(self._value_) + ">"
        return "<" + type(self).__name__ + "." + str(self._name_) + ": " + repr(self._value_) + ">"

    def __str__(self):
        if self._name_ is None:
            return type(self).__name__ + "(" + str(self._value_) + ")"
        return type(self).__name__ + "." + str(self._name_)

    def __class_getitem__(cls, key):
        mapping = getattr(cls, "_member_map_", {})
        if isinstance(key, str) and key in mapping:
            return mapping[key]
        raise KeyError(key)


class IntEnum(Enum):
    def __int__(self):
        return int(self._value_)

    def __str__(self):
        return str(self._value_)

    def __repr__(self):
        return "<" + type(self).__name__ + "." + str(self._name_) + ": " + repr(self._value_) + ">"

    def __eq__(self, other):
        if isinstance(other, IntEnum) or isinstance(other, IntFlag):
            return self._value_ == other._value_
        if isinstance(other, int):
            return self._value_ == other
        return NotImplemented

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result

    def __hash__(self):
        return int(self._value_)

    def __bool__(self):
        return bool(self._value_)

    def __lt__(self, other):
        if isinstance(other, IntEnum) or isinstance(other, IntFlag):
            return self._value_ < other._value_
        if isinstance(other, int):
            return self._value_ < other
        return NotImplemented

    def __le__(self, other):
        if isinstance(other, IntEnum) or isinstance(other, IntFlag):
            return self._value_ <= other._value_
        if isinstance(other, int):
            return self._value_ <= other
        return NotImplemented

    def __gt__(self, other):
        if isinstance(other, IntEnum) or isinstance(other, IntFlag):
            return self._value_ > other._value_
        if isinstance(other, int):
            return self._value_ > other
        return NotImplemented

    def __ge__(self, other):
        if isinstance(other, IntEnum) or isinstance(other, IntFlag):
            return self._value_ >= other._value_
        if isinstance(other, int):
            return self._value_ >= other
        return NotImplemented

    def __add__(self, other):
        return self._value_ + _int_operand(other)

    def __radd__(self, other):
        return _int_operand(other) + self._value_

    def __sub__(self, other):
        return self._value_ - _int_operand(other)

    def __rsub__(self, other):
        return _int_operand(other) - self._value_

    def __mul__(self, other):
        return self._value_ * _int_operand(other)

    def __rmul__(self, other):
        return _int_operand(other) * self._value_

    def __floordiv__(self, other):
        return self._value_ // _int_operand(other)

    def __truediv__(self, other):
        return self._value_ / _int_operand(other)

    def __mod__(self, other):
        return self._value_ % _int_operand(other)

    def __and__(self, other):
        return self._value_ & _int_operand(other)

    def __or__(self, other):
        return self._value_ | _int_operand(other)

    def __xor__(self, other):
        return self._value_ ^ _int_operand(other)

    def __lshift__(self, other):
        return self._value_ << _int_operand(other)

    def __rshift__(self, other):
        return self._value_ >> _int_operand(other)


def _int_operand(value):
    if isinstance(value, IntEnum) or isinstance(value, IntFlag):
        return value._value_
    if isinstance(value, int):
        return value
    return NotImplemented


class StrEnum(Enum):
    def __int__(self):
        return int(self._value_)

    def __str__(self):
        return str(self._value_)

    def __repr__(self):
        return "<" + type(self).__name__ + "." + str(self._name_) + ": " + repr(self._value_) + ">"

    def __eq__(self, other):
        if isinstance(other, StrEnum):
            return self._value_ == other._value_
        if isinstance(other, str):
            return self._value_ == other
        return NotImplemented

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result

    def __hash__(self):
        total = 0
        for character in self._value_:
            total = (total * 31 + ord(character)) % 2147483647
        return total

    def __bool__(self):
        return bool(self._value_)

    def __len__(self):
        return len(self._value_)

    def __getitem__(self, index):
        return self._value_[index]

    def __contains__(self, item):
        return item in self._value_

    def __iter__(self):
        for character in self._value_:
            yield character

    def __add__(self, other):
        if isinstance(other, StrEnum):
            return self._value_ + other._value_
        if isinstance(other, str):
            return self._value_ + other
        return NotImplemented

    def __radd__(self, other):
        if isinstance(other, str):
            return other + self._value_
        return NotImplemented

    def lower(self):
        return self._value_.lower()

    def upper(self):
        return self._value_.upper()

    def strip(self, chars=None):
        return self._value_.strip(chars)

    def lstrip(self, chars=None):
        return self._value_.lstrip(chars)

    def rstrip(self, chars=None):
        return self._value_.rstrip(chars)

    def startswith(self, prefix):
        return self._value_.startswith(prefix)

    def endswith(self, suffix):
        return self._value_.endswith(suffix)

    def replace(self, old, new):
        return self._value_.replace(old, new)

    def split(self, sep=None, maxsplit=-1):
        return self._value_.split(sep, maxsplit)

    def find(self, sub):
        return self._value_.find(sub)

    def index(self, sub):
        return self._value_.index(sub)

    def count(self, sub):
        return self._value_.count(sub)

    def join(self, values):
        return self._value_.join(values)


class Flag(Enum):
    def _combine(self, other, op):
        if not isinstance(other, Flag):
            return NotImplemented
        if type(self) is not type(other):
            return NotImplemented
        if op == "or":
            value = self._value_ | other._value_
        elif op == "and":
            value = self._value_ & other._value_
        else:
            value = self._value_ ^ other._value_
        return _flag_result(type(self), value)

    def __or__(self, other):
        return self._combine(other, "or")

    def __and__(self, other):
        return self._combine(other, "and")

    def __xor__(self, other):
        return self._combine(other, "xor")

    def __bool__(self):
        return bool(self._value_)


def _flag_result(cls, value):
    found = _member_by_value(cls, value)
    if found is not None:
        return found
    pseudo = _new_member(cls, value, _flag_name(cls, value))
    pseudo_list = getattr(cls, "_pseudo_members_", None)
    if pseudo_list is not None:
        pseudo_list.append((value, pseudo))
    return pseudo


class IntFlag(Flag):
    def __int__(self):
        return int(self._value_)

    def __str__(self):
        return str(self._value_)

    def __repr__(self):
        if self._name_ is None:
            return "<" + type(self).__name__ + ": " + repr(self._value_) + ">"
        return "<" + type(self).__name__ + "." + str(self._name_) + ": " + repr(self._value_) + ">"

    def _int_flag_combine(self, other, op):
        if isinstance(other, IntFlag) or isinstance(other, IntEnum):
            other_value = other._value_
        elif isinstance(other, int):
            other_value = other
        else:
            return NotImplemented
        if op == "or":
            value = self._value_ | other_value
        elif op == "and":
            value = self._value_ & other_value
        else:
            value = self._value_ ^ other_value
        return _flag_result(type(self), value)

    def __or__(self, other):
        return self._int_flag_combine(other, "or")

    def __and__(self, other):
        return self._int_flag_combine(other, "and")

    def __xor__(self, other):
        return self._int_flag_combine(other, "xor")

    def __ror__(self, other):
        return self._int_flag_combine(other, "or")

    def __rand__(self, other):
        return self._int_flag_combine(other, "and")

    def __rxor__(self, other):
        return self._int_flag_combine(other, "xor")

    def __eq__(self, other):
        if isinstance(other, IntFlag) or isinstance(other, IntEnum):
            return self._value_ == other._value_
        if isinstance(other, int):
            return self._value_ == other
        return NotImplemented

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result

    def __hash__(self):
        return int(self._value_)

    def __lt__(self, other):
        if isinstance(other, IntFlag) or isinstance(other, IntEnum):
            return self._value_ < other._value_
        if isinstance(other, int):
            return self._value_ < other
        return NotImplemented

    def __le__(self, other):
        if isinstance(other, IntFlag) or isinstance(other, IntEnum):
            return self._value_ <= other._value_
        if isinstance(other, int):
            return self._value_ <= other
        return NotImplemented

    def __gt__(self, other):
        if isinstance(other, IntFlag) or isinstance(other, IntEnum):
            return self._value_ > other._value_
        if isinstance(other, int):
            return self._value_ > other
        return NotImplemented

    def __ge__(self, other):
        if isinstance(other, IntFlag) or isinstance(other, IntEnum):
            return self._value_ >= other._value_
        if isinstance(other, int):
            return self._value_ >= other
        return NotImplemented

    def __add__(self, other):
        return int(self._value_) + _int_operand(other)

    def __radd__(self, other):
        return _int_operand(other) + int(self._value_)

    def __sub__(self, other):
        return int(self._value_) - _int_operand(other)

    def __rsub__(self, other):
        return _int_operand(other) - int(self._value_)

    def __mul__(self, other):
        return int(self._value_) * _int_operand(other)

    def __rmul__(self, other):
        return _int_operand(other) * int(self._value_)


def unique(enumeration):
    aliases = getattr(enumeration, "_aliases_", ())
    if len(aliases) > 0:
        parts = []
        for alias in aliases:
            parts.append(alias[0] + " -> " + alias[1])
        raise ValueError(
            "duplicate values found in <enum '" + enumeration.__name__ + "'>: " +
            ", ".join(parts))
    return enumeration
