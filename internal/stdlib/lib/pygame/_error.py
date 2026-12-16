# pygame._error -- shared exception type for the Scute pygame subset.
#
# pygame.error is an ordinary Exception subclass in the Scute package; it is
# not a CPython extension exception type.

class error(Exception):
    pass
