# pygame.mixer.music -- explicit unsupported boundary for the Scute pygame subset.
#
# pygame.mixer already fails on import; this module carries its own explicit
# message in case it is resolved directly.

raise ImportError(
    "pygame.mixer.music is not available: SDL2_mixer is not installed or bound "
    "in this Scute build"
)
