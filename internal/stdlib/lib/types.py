# types -- pinned pure-Python subset for Scute (P11.03).
#
# Supported: SimpleNamespace, ModuleType, NoneType, FunctionType and
# LambdaType.
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * GeneratorType, CoroutineType, AsyncGeneratorType, MethodType,
#   BuiltinFunctionType, MappingProxyType, TracebackType, EllipsisType,
#   NotImplementedType and UnionType are absent. Scute's runtime type()
#   rejects generator, coroutine, bound-method, Ellipsis and NotImplemented
#   values, and has no PEP 604 union objects, so there is no real type object
#   to re-export. Importing those names fails explicitly instead of exposing a
#   fake class.
# * SimpleNamespace is a plain user class with an instance dictionary, not a
#   native C type. Attribute setting, vars(), equality and namespace(...) repr
#   match CPython; repr preserves keyword/attribute insertion order.
# * ModuleType is a minimal module object class: __name__, __doc__, arbitrary
#   attributes and a CPython-shaped repr. There is no import machinery tied to
#   instances created from it, and __dict__ is the ordinary instance mapping.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

__all__ = ["SimpleNamespace", "ModuleType", "NoneType", "FunctionType", "LambdaType"]


class SimpleNamespace:
    __hash__ = None

    def __init__(self, **kwargs):
        for key in kwargs:
            setattr(self, key, kwargs[key])

    def __repr__(self):
        parts = []
        for key in self.__dict__:
            parts.append(key + "=" + repr(getattr(self, key)))
        return "namespace(" + ", ".join(parts) + ")"

    def __eq__(self, other):
        if not isinstance(other, SimpleNamespace):
            return NotImplemented
        return self.__dict__ == other.__dict__

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result


class ModuleType:
    def __init__(self, name, doc=None):
        if not isinstance(name, str):
            raise TypeError("module name must be str")
        self.__name__ = name
        self.__doc__ = doc

    def __repr__(self):
        return "<module '" + self.__name__ + "'>"


NoneType = type(None)
FunctionType = type(lambda: None)
LambdaType = FunctionType
