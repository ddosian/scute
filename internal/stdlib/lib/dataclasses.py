# dataclasses -- pinned pure-Python subset for Scute (P7.32).
#
# Supported: dataclass, field, Field, fields, asdict, astuple, replace,
# is_dataclass and MISSING.
#
# The decorator generates __init__, __repr__ and __eq__ from an explicit
# __annotations__ mapping in the class body. Scute has no STORE_ANNOTATION
# execution yet, so an annotated assignment (`x: int`) is not compiled; the
# mapping is written directly:
#
#     @dataclass
#     class Point:
#         __annotations__ = {"x": int, "y": int}
#         x = 0
#         y = 0
#
# CPython's dataclasses reads exactly the same mapping, so this program is
# valid CPython and produces the same fields, defaults and generated methods.
# A class without an explicit __annotations__ mapping is rejected with
# TypeError rather than silently treated as field-less.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * Generated __init__ uses *args/**kwargs binding rather than a real
#   signature, so inspect.signature and keyword-only dataclass fields are
#   absent. Positional and keyword binding, defaults and default_factory work.
# * Generated __repr__ returns the CPython-shaped string and is wired through
#   the native formatter, so repr(instance), print(instance) and containers of
#   dataclasses format correctly. Nested dataclasses and containers are
#   formatted by the generated method.
# * frozen=True, slots=True, order=True, unsafe_hash=True, kw_only=True and
#   weakref_slot=True are rejected with an explicit TypeError. There is no
#   FrozenInstanceError.
# * A default_factory that is a builtin type is wrapped so `list()`, `dict()`,
#   `set()`, `str()`, `int()`, `float()`, `bool()` and `tuple()` work; other
#   builtin type objects cannot be called indirectly by the runtime.
# * __hash__ is set to None for eq=True (matching CPython's unhashable default),
#   and __dataclass_params__ is not exposed.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.


class _MissingType:
    def __repr__(self):
        return "MISSING"


MISSING = _MissingType()


class Field:
    def __init__(self, default, default_factory, init, repr, hash, compare, metadata, kw_only):
        self.name = None
        self.type = None
        self.default = default
        self.default_factory = default_factory
        self.init = init
        self.repr = repr
        self.hash = hash
        self.compare = compare
        self.metadata = metadata
        self.kw_only = kw_only


def field(*, default=MISSING, default_factory=MISSING, init=True, repr=True,
          hash=None, compare=True, metadata=None, kw_only=False):
    if default is not MISSING and default_factory is not MISSING:
        raise ValueError("cannot specify both default and default_factory")
    if metadata is None:
        metadata = {}
    return Field(default, default_factory, init, repr, hash, compare, metadata, kw_only)


def _is_mutable(value):
    if isinstance(value, list):
        return True
    if isinstance(value, dict):
        return True
    if isinstance(value, set):
        return True
    return False


def _call_factory(factory):
    if factory is list:
        return list()
    if factory is dict:
        return dict()
    if factory is set:
        return set()
    if factory is str:
        return ""
    if factory is int:
        return 0
    if factory is float:
        return 0.0
    if factory is bool:
        return False
    if factory is tuple:
        return ()
    return factory()


def _repr_value(value):
    fields = getattr(type(value), "__dataclass_fields__", None)
    if fields is not None:
        return value.__repr__()
    if isinstance(value, list):
        parts = []
        for item in value:
            parts.append(_repr_value(item))
        return "[" + ", ".join(parts) + "]"
    if isinstance(value, tuple):
        parts = []
        for item in value:
            parts.append(_repr_value(item))
        if len(parts) == 1:
            return "(" + parts[0] + ",)"
        return "(" + ", ".join(parts) + ")"
    if isinstance(value, dict):
        parts = []
        for key in value:
            parts.append(_repr_value(key) + ": " + _repr_value(value[key]))
        return "{" + ", ".join(parts) + "}"
    return repr(value)


def _process_class(cls, init, use_repr, eq, order, unsafe_hash, frozen, match_args,
                   kw_only, slots, weakref_slot):
    if frozen:
        raise TypeError("dataclass frozen=True is not supported yet")
    if slots:
        raise TypeError("dataclass slots=True is not supported yet")
    if order:
        raise TypeError("dataclass order=True is not supported yet")
    if unsafe_hash:
        raise TypeError("dataclass unsafe_hash=True is not supported yet")
    if kw_only:
        raise TypeError("dataclass kw_only=True is not supported yet")
    if weakref_slot:
        raise TypeError("dataclass weakref_slot=True is not supported yet")
    annotations = cls.__dict__.get("__annotations__", None)
    if annotations is None:
        raise TypeError("dataclass requires an explicit __annotations__ mapping")
    if not isinstance(annotations, dict):
        raise TypeError("__annotations__ must be a mapping")
    all_fields = []
    for name in annotations:
        annotation = annotations[name]
        value = cls.__dict__.get(name, MISSING)
        if isinstance(value, Field):
            current = value
            current.name = name
            if current.type is None:
                current.type = annotation
            if current.default is not MISSING:
                if _is_mutable(current.default):
                    raise ValueError("mutable default for field " + name + " is not allowed")
                setattr(cls, name, current.default)
            else:
                if name in cls.__dict__:
                    delattr(cls, name)
            all_fields.append(current)
        else:
            if value is not MISSING and _is_mutable(value):
                raise ValueError("mutable default for field " + name + " is not allowed")
            current = Field(value, MISSING, True, True, None, True, {}, False)
            current.name = name
            current.type = annotation
            all_fields.append(current)
    mapping = {}
    init_fields = []
    repr_fields = []
    compare_fields = []
    for current in all_fields:
        mapping[current.name] = current
        if current.init:
            init_fields.append(current)
        if current.repr:
            repr_fields.append(current)
        if current.compare:
            compare_fields.append(current)
    setattr(cls, "__dataclass_fields__", mapping)
    if match_args:
        names = []
        for current in init_fields:
            names.append(current.name)
        setattr(cls, "__match_args__", tuple(names))
    if init:
        def __init__(self, *args, **keywords):
            if len(args) > len(init_fields):
                raise TypeError("too many positional arguments")
            index = 0
            for current in init_fields:
                if index < len(args):
                    if current.name in keywords:
                        raise TypeError("multiple values for argument " + current.name)
                    value = args[index]
                    index += 1
                elif current.name in keywords:
                    value = keywords[current.name]
                    del keywords[current.name]
                elif current.default is not MISSING:
                    value = current.default
                elif current.default_factory is not MISSING:
                    value = _call_factory(current.default_factory)
                else:
                    raise TypeError("missing required argument: " + current.name)
                setattr(self, current.name, value)
            if len(keywords) > 0:
                raise TypeError("unexpected keyword argument")
        setattr(cls, "__init__", __init__)
    if use_repr:
        def __repr__(self):
            parts = []
            for current in repr_fields:
                value = getattr(self, current.name)
                parts.append(current.name + "=" + _repr_value(value))
            return cls.__name__ + "(" + ", ".join(parts) + ")"
        setattr(cls, "__repr__", __repr__)
    if eq:
        def __eq__(self, other):
            if type(self) is not type(other):
                return NotImplemented
            for current in compare_fields:
                if getattr(self, current.name) != getattr(other, current.name):
                    return False
            return True
        setattr(cls, "__eq__", __eq__)
        setattr(cls, "__hash__", None)
    return cls


def dataclass(_cls=None, *, init=True, repr=True, eq=True, order=False,
              unsafe_hash=False, frozen=False, match_args=True, kw_only=False,
              slots=False, weakref_slot=False):
    def wrap(cls):
        return _process_class(cls, init, repr, eq, order, unsafe_hash, frozen,
                              match_args, kw_only, slots, weakref_slot)
    if _cls is None:
        return wrap
    return wrap(_cls)


def is_dataclass(obj):
    return getattr(obj, "__dataclass_fields__", None) is not None


def fields(class_or_instance):
    mapping = getattr(class_or_instance, "__dataclass_fields__", None)
    if mapping is None:
        raise TypeError("must be called with a dataclass type or instance")
    result = []
    for name in mapping:
        result.append(mapping[name])
    return tuple(result)


def _make_dict(pairs, factory):
    if factory is None or factory is dict:
        result = {}
        for pair in pairs:
            result[pair[0]] = pair[1]
        return result
    return factory(pairs)


def _make_tuple(values, factory):
    if factory is None or factory is tuple:
        return tuple(values)
    return factory(values)


def _asdict_inner(obj, dict_factory):
    mapping = getattr(type(obj), "__dataclass_fields__", None)
    if mapping is not None:
        pairs = []
        for name in mapping:
            current = mapping[name]
            pairs.append((current.name, _asdict_inner(getattr(obj, current.name), dict_factory)))
        return _make_dict(pairs, dict_factory)
    if isinstance(obj, tuple):
        values = []
        for item in obj:
            values.append(_asdict_inner(item, dict_factory))
        return tuple(values)
    if isinstance(obj, list):
        values = []
        for item in obj:
            values.append(_asdict_inner(item, dict_factory))
        return values
    if isinstance(obj, dict):
        result = {}
        for key in obj:
            result[key] = _asdict_inner(obj[key], dict_factory)
        return result
    return obj


def asdict(obj, *, dict_factory=None):
    return _asdict_inner(obj, dict_factory)


def _astuple_inner(obj, tuple_factory):
    mapping = getattr(type(obj), "__dataclass_fields__", None)
    if mapping is not None:
        values = []
        for name in mapping:
            current = mapping[name]
            values.append(_astuple_inner(getattr(obj, current.name), tuple_factory))
        return _make_tuple(values, tuple_factory)
    if isinstance(obj, tuple):
        values = []
        for item in obj:
            values.append(_astuple_inner(item, tuple_factory))
        return tuple(values)
    if isinstance(obj, list):
        values = []
        for item in obj:
            values.append(_astuple_inner(item, tuple_factory))
        return values
    if isinstance(obj, dict):
        result = {}
        for key in obj:
            result[key] = _astuple_inner(obj[key], tuple_factory)
        return result
    return obj


def astuple(obj, *, tuple_factory=None):
    return _astuple_inner(obj, tuple_factory)


def replace(obj, **changes):
    mapping = getattr(type(obj), "__dataclass_fields__", None)
    if mapping is None:
        raise TypeError("replace() should be called on dataclass instances")
    arguments = {}
    for name in mapping:
        current = mapping[name]
        if not current.init:
            continue
        if name in changes:
            arguments[name] = changes[name]
            del changes[name]
        else:
            arguments[name] = getattr(obj, name)
    if len(changes) > 0:
        raise TypeError("unexpected keyword argument")
    return type(obj)(**arguments)
