# pygame.mixer -- explicit unsupported boundary for the Scute pygame subset.
#
# SDL2_mixer is not part of the Scute SDL2 FFI binding set in this phase and
# is not a silent empty stub. Importing pygame.mixer or pygame.mixer.music
# fails explicitly.

raise ImportError(
    "pygame.mixer is not available: SDL2_mixer is not installed or bound in "
    "this Scute build (Scute pygame supports no audio/mixer module)"
)
