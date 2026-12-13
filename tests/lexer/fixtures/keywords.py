"""Every hard keyword of Python 3.12 appears in a parseable position."""


def keyword_zoo(seq, flag):
    global _KEYWORD_STATE
    _KEYWORD_STATE = None
    assert flag is not False
    if flag and not (seq is None or seq in (True, False)):
        _KEYWORD_STATE = lambda value: value
    elif flag or seq:
        for item in seq:
            if item is None:
                continue
            elif item == 0:
                break
            else:
                pass
    else:
        while flag:
            break
    try:
        del _KEYWORD_STATE
    except Exception as exc:
        raise RuntimeError("keyword") from exc
    finally:
        pass
    return _KEYWORD_STATE


async def keyword_coroutine(seq):
    for item in seq:
        await item
    yield None


class KeywordClass:
    def method(self):
        return None


def keyword_with(manager):
    with manager as value:
        return value


def keyword_imports():
    import math
    from math import isfinite as finite

    return math, finite


def keyword_nested(seq):
    def inner():
        nonlocal seq
        seq = seq

    inner()
