@decorator
@factory(argument)
def simple(a, b=1, /, c=2, *args, d, e=3, **kwargs) -> int:
    return a


def annotated(x: int, *args: str, y: float = 1.0, **kw: object) -> list[int]:
    pass


async def asynchronous() -> None:
    await operation()
    async with lock:
        pass
    async for item in stream:
        pass


def generics[T, *Ts, **P](value: T) -> T:
    return value


class Base:
    pass


@register
class Child(Base, metaclass=Meta, **options):
    field: int = 1

    def method(self):
        return super().method()


type Alias[T] = list[T] | None
