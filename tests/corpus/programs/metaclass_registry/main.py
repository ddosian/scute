"""A plugin registry implemented with a metaclass and class hooks.

The metaclass records creation, registers tagged plugin classes and exposes a
lookup helper. The program also exercises dynamic type(), isinstance and
monkey-patching introspection on the resulting classes.
"""


class PluginMeta(type):
    registry = {}
    creation_log = []

    def __new__(mcs, name, bases, namespace, **kwargs):
        cls = super().__new__(mcs, name, bases, namespace)
        PluginMeta.creation_log.append(name)
        kind = kwargs.get("kind")
        if kind is not None:
            if kind in PluginMeta.registry:
                raise ValueError("duplicate plugin kind: " + kind)
            PluginMeta.registry[kind] = cls
        cls.kind = kind
        return cls


class Plugin(metaclass=PluginMeta):
    label = "plugin"

    def __init__(self, name):
        self.name = name

    def transform(self, value):
        return value

    def describe(self):
        return f"{self.kind}:{self.name}:{self.label}"


class UpperPlugin(Plugin, kind="upper"):
    def transform(self, value):
        return value.upper()


class BracketPlugin(Plugin, kind="bracket"):
    def __init__(self, name, left="[", right="]"):
        super().__init__(name)
        self.left = left
        self.right = right

    def transform(self, value):
        return self.left + value + self.right


class RepeatPlugin(Plugin, kind="repeat"):
    def __init__(self, name, times=2):
        super().__init__(name)
        self.times = times

    def transform(self, value):
        result = ""
        for _ in range(self.times):
            result += value
        return result


print("creation log:", PluginMeta.creation_log)
print("registered kinds:", sorted(PluginMeta.registry))

samples = []
for kind in sorted(PluginMeta.registry):
    cls = PluginMeta.registry[kind]
    instance = cls("demo")
    samples.append(instance)
    print(cls.__name__, "kind:", cls.kind, "isinstance:", isinstance(instance, Plugin))
    print("  transformed:", instance.transform("scute"))
    print("  description:", instance.describe())

print("all plugin subclasses:", issubclass(RepeatPlugin, Plugin), issubclass(Plugin, type))
print("mro:", [cls.__name__ for cls in RepeatPlugin.__mro__])

bracket = PluginMeta.registry["bracket"]("tag", "(", ")")
print("custom init:", bracket.transform("inside"))
print("slots attr:", RepeatPlugin("r", 3).times)

try:
    class BadPlugin(Plugin, kind="upper"):
        pass
except ValueError as error:
    print("duplicate rejected:", error)

Dynamic = type("DynamicPlugin", (Plugin,), {"label": "dynamic", "factor": 3})
dynamic = Dynamic("runtime")
print("dynamic:", Dynamic.__name__, Dynamic.kind, dynamic.describe())
print("dynamic method:", dynamic.transform("x"))

dynamic.factor = 5
print("vars keys:", sorted([key for key in vars(dynamic) if not key.startswith("_")]))
print("getattr:", getattr(dynamic, "factor"), getattr(dynamic, "missing", "default"))

original = Plugin.describe


def loud_describe(self):
    return original(self).upper()


Plugin.describe = loud_describe
print("patched:", dynamic.describe())


def custom_dir(self):
    return ["beta", "alpha", "gamma"]


Dynamic.__dir__ = custom_dir
print("custom dir:", dir(dynamic))
setattr(dynamic, "extra", 42)
print("setattr:", dynamic.extra)
delattr(dynamic, "extra")
print("delattr:", getattr(dynamic, "extra", "gone"))
print("final log:", PluginMeta.creation_log)
