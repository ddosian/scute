# abc -- pinned pure-Python subset for Scute (P11.03).
#
# Supported: ABC, ABCMeta, abstractmethod, abstractproperty,
# abstractclassmethod, abstractstaticmethod, get_cache_token and
# update_abstractmethods.
#
# ABCMeta.__new__ records the abstract methods of each class in
# __abstractmethods__ (a sorted tuple). abstractmethod and its variants are
# descriptor wrappers in this implementation because Scute function objects do
# not accept attribute assignment; the wrappers still call the underlying
# function and bind like instance, class and static methods.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * Scute does not invoke metaclass __call__ hooks, so ABCMeta cannot reject
#   instantiation itself. ABC.__init__ raises TypeError when a class still has
#   abstract methods and either inherits ABC.__init__ or calls super().__init__;
#   a subclass that defines its own __init__ without calling super bypasses the
#   check.
# * ABC.register (and ABCMeta.register) raise NotImplementedError: Scute's
#   isinstance/issubclass only follow the real MRO. __subclasshook__ and
#   __instancecheck__/__subclasscheck__ hooks are not invoked by the runtime.
#   ABC.register is a classmethod on ABC because Scute class attribute lookup
#   does not expose methods defined on a metaclass through the class object;
#   classes using metaclass=ABCMeta directly do not inherit register.
# * __abstractmethods__ is a tuple rather than a frozenset because Scute has no
#   frozenset builtin.
# * get_cache_token() returns the stable integer 0: no virtual subclass
#   registration mutates a cache token.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

__all__ = [
    "ABC",
    "ABCMeta",
    "abstractmethod",
    "abstractproperty",
    "abstractclassmethod",
    "abstractstaticmethod",
    "get_cache_token",
    "update_abstractmethods",
]


class _AbstractMethod:
    __isabstractmethod__ = True

    def __init__(self, func, kind):
        self.func = func
        self.kind = kind

    def __get__(self, obj, owner=None):
        func = self.func
        if self.kind == "class":
            def bound_class(*args, **kwargs):
                return func(owner, *args, **kwargs)
            return bound_class
        if self.kind == "static":
            return func
        if obj is None:
            return self
        if owner is None:
            owner = type(obj)
        def bound_instance(*args, **kwargs):
            return func(obj, *args, **kwargs)
        return bound_instance

    def __call__(self, *args, **kwargs):
        if self.kind == "static":
            return self.func(*args, **kwargs)
        return self.func(*args, **kwargs)


class _AbstractProperty:
    __isabstractmethod__ = True

    def __init__(self, fget):
        self.fget = fget

    def __get__(self, obj, owner=None):
        if obj is None:
            return self
        if self.fget is None:
            raise AttributeError("unreadable attribute")
        return self.fget(obj)


def abstractmethod(func):
    return _AbstractMethod(func, "instance")


def abstractclassmethod(func):
    return _AbstractMethod(func, "class")


def abstractstaticmethod(func):
    return _AbstractMethod(func, "static")


def abstractproperty(func):
    return _AbstractProperty(func)


def _is_abstract(value):
    if isinstance(value, _AbstractMethod):
        return True
    if isinstance(value, _AbstractProperty):
        return True
    if isinstance(value, property):
        fget = value.fget
        if fget is not None:
            return _is_abstract(fget)
    return False


def _collect_abstract(cls):
    names = []
    for base in reversed(cls.__mro__):
        if base is object:
            continue
        namespace = base.__dict__
        for key in namespace:
            value = namespace[key]
            if _is_abstract(value):
                if key not in names:
                    names.append(key)
            else:
                if key in names:
                    names.remove(key)
    names.sort()
    return tuple(names)


class ABCMeta(type):
    def __new__(mcs, name, bases, ns):
        cls = super().__new__(mcs, name, bases, ns)
        setattr(cls, "__abstractmethods__", _collect_abstract(cls))
        return cls

    def register(cls, subclass):
        raise NotImplementedError(
            "ABCMeta.register (virtual subclasses) is not supported by Scute; "
            "isinstance/issubclass only follow the real MRO")


class ABC(metaclass=ABCMeta):
    def __init__(self):
        abstract = getattr(type(self), "__abstractmethods__", ())
        if len(abstract) > 0:
            names = ", ".join(abstract)
            if len(abstract) == 1:
                raise TypeError(
                    "Can't instantiate abstract class " + type(self).__name__ +
                    " with abstract method " + names)
            raise TypeError(
                "Can't instantiate abstract class " + type(self).__name__ +
                " with abstract methods " + names)

    @classmethod
    def register(cls, subclass):
        raise NotImplementedError(
            "ABCMeta.register (virtual subclasses) is not supported by Scute; "
            "isinstance/issubclass only follow the real MRO")


def get_cache_token():
    return 0


def update_abstractmethods(cls):
    setattr(cls, "__abstractmethods__", _collect_abstract(cls))
    return cls
