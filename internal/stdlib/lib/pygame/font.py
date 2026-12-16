# pygame.font -- explicit unsupported boundary for the Scute pygame subset.
#
# SDL2_ttf is not part of the Scute SDL2 FFI binding set in this phase and is
# not a fake font implementation. Importing this module fails explicitly.

raise ImportError(
    "pygame.font is not available: SDL2_ttf is not installed or bound in this "
    "Scute build (Scute pygame supports no font rendering)"
)
