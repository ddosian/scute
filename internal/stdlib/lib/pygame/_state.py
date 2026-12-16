# pygame._state -- shared runtime state for the Scute pygame subset.
#
# A single mutable dictionary is shared by the pygame package modules so
# display, surface and top-level lifecycle functions agree without circular
# imports.

STATE = {
    "initialized": False,
    "display_initialized": False,
    "sdl_initialized": False,
    "display_surface": None,
    "display_format": 0,
    "window": None,
    "caption": "",
    "icontitle": "",
}
