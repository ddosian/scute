# pygame.time -- timing functions and Clock over SDL2 (P11.06).
#
# Supported: get_ticks(), delay(ms), wait(ms) and Clock with tick(framerate=0),
# tick_busy_loop(framerate=0), get_time(), get_rawtime() and get_fps().
# Implementation calls real SDL_GetTicks/SDL_Delay through the _sdl2 FFI
# binding. Clock reports elapsed time and caps frame rate with SDL_Delay; it
# never reports negative elapsed time.
#
# Divergences: delay/wait return the measured elapsed milliseconds; Clock.
# tick_busy_loop uses SDL_Delay rather than spinning; get_fps is the average
# over the frames observed since Clock creation (not pygame's rolling 10-frame
# window); tests must use tolerant bounds, never exact wall-clock values.

import _sdl2


def get_ticks():
    return _sdl2.SDL_GetTicks()


def _check_ms(ms, what):
    if not isinstance(ms, (int, float)):
        raise TypeError(what + " requires a number of milliseconds")
    value = int(ms)
    if value < 0:
        value = 0
    return value


def delay(ms):
    milliseconds = _check_ms(ms, "pygame.time.delay")
    start = _sdl2.SDL_GetTicks()
    if milliseconds > 0:
        _sdl2.SDL_Delay(milliseconds)
    end = _sdl2.SDL_GetTicks()
    elapsed = end - start
    if elapsed < 0:
        elapsed = 0
    return elapsed


def wait(ms):
    milliseconds = _check_ms(ms, "pygame.time.wait")
    start = _sdl2.SDL_GetTicks()
    while True:
        now = _sdl2.SDL_GetTicks()
        elapsed = now - start
        if elapsed < 0:
            elapsed = 0
        if elapsed >= milliseconds:
            return elapsed
        remaining = milliseconds - elapsed
        _sdl2.SDL_Delay(remaining)


class Clock:
    def __init__(self):
        self._last = _sdl2.SDL_GetTicks()
        self._start = self._last
        self._rawtime = 0
        self._time = 0
        self._frames = 0

    def tick(self, framerate=0):
        if not isinstance(framerate, (int, float)):
            raise TypeError("Clock.tick framerate must be a number")
        now = _sdl2.SDL_GetTicks()
        raw = now - self._last
        if raw < 0:
            raw = 0
        if framerate > 0:
            target = int(1000.0 / framerate)
            if target < 0:
                target = 0
            if raw < target:
                _sdl2.SDL_Delay(target - raw)
                end = _sdl2.SDL_GetTicks()
            else:
                end = now
        else:
            end = now
        elapsed = end - self._last
        if elapsed < 0:
            elapsed = 0
        self._last = end
        self._rawtime = raw
        self._time = elapsed
        self._frames = self._frames + 1
        return elapsed

    def tick_busy_loop(self, framerate=0):
        return self.tick(framerate)

    def get_time(self):
        return self._time

    def get_rawtime(self):
        return self._rawtime

    def get_fps(self):
        if self._frames <= 0:
            return 0.0
        now = _sdl2.SDL_GetTicks()
        elapsed = now - self._start
        if elapsed <= 0:
            return 0.0
        return (self._frames * 1000.0) / elapsed
