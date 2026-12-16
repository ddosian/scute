# typing -- pinned pure-Python subset for Scute (P11.03).
#
# Supported names: Any, Union, Optional, List, Dict, Tuple, Set, FrozenSet,
# Callable, Iterable, Iterator, Generator, Sequence, MutableSequence,
# Mapping, MutableMapping, MutableSet, Collection, Reversible, Container,
# Sized, Hashable, Awaitable, Coroutine, AsyncIterable, AsyncIterator,
# AsyncGenerator, ByteString, Type, TypeVar, Generic, Protocol,
# runtime_checkable, Final, ClassVar, Literal, NoReturn, AnyStr, cast,
# get_origin, get_args, overload, NewType and TYPE_CHECKING.
#
# Runtime type hints are lightweight descriptor values:
# `List[int]`, `Dict[str, int]`, `Optional[int]`, `Union[int, str]`,
# `Callable[[int], str]`, `Literal["a"]` and similar forms return a
# _GenericAlias object exposing __origin__, __args__, get_origin() and
# get_args(), with a CPython-shaped repr. They are metadata for annotations and
# runtime introspection only; Scute does not type-check annotations.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * NamedTuple and TypedDict are absent. Scute does not execute class-body
#   annotations or allow subclassing built-in tuple/dict, so the real
#   annotation-driven type construction cannot be reproduced without faking
#   it. Importing them is an explicit diagnostic.
# * `class C(Generic[T])` and `class C(Protocol)` work as class definitions,
#   but subscription in a base list returns the base class itself rather than
#   recording type parameters, and Protocol classes are nominal classes:
#   runtime_checkable returns the class unchanged and isinstance only follows
#   the real MRO (structural checks are not performed).
# * Optional and Union aliases share get_origin() == typing.Union; Optional[T]
#   stores (T, NoneType) in __args__ and displays typing.Optional[T].
# * FrozenSet uses an internal origin marker because Scute has no builtin
#   frozenset type object; get_origin(FrozenSet[int]) is that marker class.
# * AnyStr is an unconstrained TypeVar (Scute's bytes support is provided by
#   the runtime, not by typing's constraints), and Final/ClassVar/Literal are
#   simple subscriptable special forms with __origin__ equal to the exported
#   form class.
# * GenericAlias equality compares origin and args; hash() is constant 0 for
#   all aliases (equal aliases hash equally; collisions are allowed).
# * cast(typ, value) returns value, overload(func) returns func, and
#   TYPE_CHECKING is False. NewType returns an identity function (Scute user
#   instances do not dispatch __call__ and function attributes are not
#   writable, so CPython's _NewType wrapper with __name__/__supertype__ cannot
#   be reproduced).
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

import collections.abc

__all__ = [
    "Any", "Union", "Optional", "List", "Dict", "Tuple", "Set", "FrozenSet",
    "Callable", "Iterable", "Iterator", "Generator", "Sequence",
    "MutableSequence", "Mapping", "MutableMapping", "MutableSet",
    "Collection", "Reversible", "Container", "Sized", "Hashable",
    "Awaitable", "Coroutine", "AsyncIterable", "AsyncIterator",
    "AsyncGenerator", "ByteString", "Type", "TypeVar", "Generic", "Protocol",
    "runtime_checkable", "Final", "ClassVar", "Literal", "NoReturn",
    "AnyStr", "cast", "get_origin", "get_args", "overload", "NewType",
    "TYPE_CHECKING",
]

TYPE_CHECKING = False


class _Singleton:
    def __init__(self, name):
        self._name = name

    def __repr__(self):
        return self._name

    def __str__(self):
        return self._name


Any = _Singleton("typing.Any")
NoReturn = _Singleton("typing.NoReturn")


def _value_repr(value):
    if isinstance(value, _GenericAlias):
        return value.__repr__()
    if isinstance(value, TypeVar):
        return value.__repr__()
    if isinstance(value, type):
        return value.__name__
    if isinstance(value, str):
        return repr(value)
    if isinstance(value, list):
        parts = []
        for item in value:
            parts.append(_value_repr(item))
        return "[" + ", ".join(parts) + "]"
    if isinstance(value, tuple):
        parts = []
        for item in value:
            parts.append(_value_repr(item))
        return "(" + ", ".join(parts) + ")"
    return repr(value)


class _GenericAlias:
    def __init__(self, origin, args, name, display_args=None):
        self.__origin__ = origin
        self.__args__ = args
        self._name = name
        if display_args is None:
            self._display_args = args
        else:
            self._display_args = display_args

    def __repr__(self):
        parts = []
        for item in self._display_args:
            parts.append(_value_repr(item))
        return self._name + "[" + ", ".join(parts) + "]"

    def __str__(self):
        return self.__repr__()

    def __eq__(self, other):
        if not isinstance(other, _GenericAlias):
            return NotImplemented
        return self.__origin__ == other.__origin__ and self.__args__ == other.__args__

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result

    def __hash__(self):
        return 0


def _normalise_args(item):
    if isinstance(item, tuple):
        return item
    return (item,)


class _Special:
    _origin = None

    def __class_getitem__(cls, item):
        params = _normalise_args(item)
        return _GenericAlias(cls._origin, params, "typing." + cls.__name__)


class _UnionSpecial(_Special):
    _origin = None

    def __class_getitem__(cls, item):
        params = _normalise_args(item)
        if len(params) == 1:
            return params[0]
        return _GenericAlias(cls, params, "typing.Union")


class Union(_UnionSpecial):
    _origin = None


class Optional(_Special):
    _origin = Union

    def __class_getitem__(cls, item):
        params = _normalise_args(item)
        if len(params) != 1:
            raise TypeError("Optional requires exactly one type argument")
        arg = params[0]
        return _GenericAlias(Union, (arg, type(None)), "typing.Optional", (arg,))


class List(_Special):
    _origin = list


class Dict(_Special):
    _origin = dict


class Tuple(_Special):
    _origin = tuple


class Set(_Special):
    _origin = set


class _FrozenSetOrigin:
    pass


class FrozenSet(_Special):
    _origin = _FrozenSetOrigin


class Type(_Special):
    _origin = type


class Final(_Special):
    _origin = None


Final._origin = Final


class ClassVar(_Special):
    _origin = None


ClassVar._origin = ClassVar


class Literal(_Special):
    _origin = None


Literal._origin = Literal


class Callable(_Special):
    _origin = collections.abc.Callable

    def __class_getitem__(cls, item):
        params = _normalise_args(item)
        return _GenericAlias(cls._origin, params, "typing.Callable")


class Iterable(_Special):
    _origin = collections.abc.Iterable


class Iterator(_Special):
    _origin = collections.abc.Iterator


class Generator(_Special):
    _origin = collections.abc.Generator


class Sequence(_Special):
    _origin = collections.abc.Sequence


class MutableSequence(_Special):
    _origin = collections.abc.MutableSequence


class Mapping(_Special):
    _origin = collections.abc.Mapping


class MutableMapping(_Special):
    _origin = collections.abc.MutableMapping


class MutableSet(_Special):
    _origin = collections.abc.MutableSet


class Collection(_Special):
    _origin = collections.abc.Collection


class Reversible(_Special):
    _origin = collections.abc.Reversible


class Container(_Special):
    _origin = collections.abc.Container


class Sized(_Special):
    _origin = collections.abc.Sized


class Hashable(_Special):
    _origin = collections.abc.Hashable


class Awaitable(_Special):
    _origin = collections.abc.Awaitable


class Coroutine(_Special):
    _origin = collections.abc.Coroutine


class AsyncIterable(_Special):
    _origin = collections.abc.AsyncIterable


class AsyncIterator(_Special):
    _origin = collections.abc.AsyncIterator


class AsyncGenerator(_Special):
    _origin = collections.abc.AsyncGenerator


class ByteString(_Special):
    _origin = collections.abc.ByteString


class TypeVar:
    def __init__(self, name, *constraints, bound=None, covariant=False,
                 contravariant=False):
        if not isinstance(name, str):
            raise TypeError("TypeVar name must be a string")
        self.__name__ = name
        self.__constraints__ = constraints
        self.__bound__ = bound
        self.__covariant__ = bool(covariant)
        self.__contravariant__ = bool(contravariant)

    def __repr__(self):
        return "~" + self.__name__

    def __str__(self):
        return self.__name__


AnyStr = TypeVar("AnyStr")


class Generic:
    def __class_getitem__(cls, item):
        return cls


class Protocol:
    def __class_getitem__(cls, item):
        return cls


def runtime_checkable(cls):
    return cls


def cast(typ, val):
    return val


def overload(func):
    return func


def get_origin(tp):
    if isinstance(tp, _GenericAlias):
        return tp.__origin__
    return None


def get_args(tp):
    if isinstance(tp, _GenericAlias):
        return tp.__args__
    return ()


def NewType(name, tp):
    def new_type(value):
        return value
    return new_type
