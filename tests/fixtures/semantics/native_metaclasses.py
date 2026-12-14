log = []


class Meta(type):
    @classmethod
    def __prepare__(mcs, name, bases, **kwargs):
        log.append(("prepare", name, kwargs.get("tag", "none")))
        return {}

    def __new__(mcs, name, bases, ns, **kwargs):
        names = sorted([key for key in ns if not key.startswith("__")])
        log.append(("new", name, names))
        return super().__new__(mcs, name, bases, ns)

    def __init__(cls, name, bases, ns, **kwargs):
        log.append(("init", name))
        super().__init__(name, bases, ns)


class Widget(metaclass=Meta, tag="first"):
    size = 3

    def area(self):
        return self.size * self.size


class Gadget(Widget):
    size = 4


print(type(Widget).__name__, type(Gadget).__name__)
print(Widget().area(), Gadget().area())
print(Widget.__name__, Widget.__qualname__, Gadget.__name__)

for event in log:
    print(event)

log.clear()

Dynamic = type("Dynamic", (Widget,), {"size": 5})
print(Dynamic.__name__, Dynamic.__qualname__, type(Dynamic).__name__)
print(Dynamic().area())
for event in log:
    print(event)

log.clear()


class Hooked:
    def __init_subclass__(cls, label="default", **kwargs):
        log.append(("hook", cls.__name__, label))
        super().__init_subclass__(**kwargs)


class First(Hooked, label="one"):
    pass


class Second(First):
    pass


print([event for event in log if event[0] == "hook"])
for event in log:
    print(event)

log.clear()


class SubMeta(Meta):
    pass


class Deep(Widget, metaclass=SubMeta):
    pass


print(type(Deep).__name__, [event[0] for event in log])
print([cls.__name__ for cls in Deep.__mro__])


class OtherMeta(type):
    pass


try:
    class Broken(Widget, metaclass=OtherMeta):
        pass
except TypeError as error:
    print(str(error)[:18])


class Proxy:
    def __init__(self, target):
        self.target = target


class WrappingMeta(type):
    def __new__(mcs, name, bases, ns, **kwargs):
        created = super().__new__(mcs, name, bases, ns)
        return Proxy(created)


class Wrapped(metaclass=WrappingMeta):
    value = 9


print(type(Wrapped).__name__, Wrapped.target.__name__, Wrapped.target.value)
print(isinstance(Wrapped, WrappingMeta), isinstance(Wrapped.target, WrappingMeta))


class Box:
    def __class_getitem__(cls, item):
        return (cls.__name__, item)


class CmBox:
    @classmethod
    def __class_getitem__(cls, item):
        return ("cm", cls.__name__, item)


print(Box[7], Box["text"], CmBox[8])

try:
    class Plain:
        pass

    Plain[1]
except TypeError as error:
    print("plain type is not subscriptable")
