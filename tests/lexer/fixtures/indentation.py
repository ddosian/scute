"""Spaces, tabs, one-line suites and deeply nested blocks."""


def spaces(depth):
    if depth:
        if depth > 1:
            if depth > 2:
                if depth > 3:
                    return depth
    return 0


def tabs(depth):
	if depth:
		if depth > 1:
			if depth > 2:
				return depth
	return 0


def one_line(value): return value if value else 0

if True: module_value = 1
while False: pass
for _item in (): pass

try:
    if module_value:
        for _item in ():
            while False:
                pass
except Exception:
    pass
finally:
    pass
