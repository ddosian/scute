# pygame.event -- Event type and SDL2 event queue subset (P11.06).
#
# Supported: Event construction/equality/repr, get, poll, pump, peek, clear and
# post for QUIT, KEYDOWN, KEYUP, MOUSEMOTION, MOUSEBUTTONDOWN,
# MOUSEBUTTONUP, WINDOWEVENT and TEXTINPUT. Events are pushed onto and pulled
# from the real SDL2 event queue via _sdl2.sdl_push_event/sdl_push_text_event
# and sdl_poll_event, which call SDL_PushEvent and SDL_PollEvent.
#
# Divergences and boundaries:
# * Unsupported event types fail explicitly in post(); polled event types that
#   have no decoded field layout are returned as type-only Events, never with
#   uninitialized union bytes.
# * SDL2 has no unicode member in SDL_KeyboardEvent. Posted key events keep
#   their unicode value in a small Scute-side pairing table matched by
#   (key, scancode, mod) while the SDL queue holds the real event; native SDL
#   key events without a posted pairing report unicode "". SDL_TEXTINPUT
#   events carry their real text.
# * peek()/clear(type) drain via SDL_PollEvent and re-post retained events with
#   SDL_PushEvent. This is deterministic and avoids SDL_PeepEvents PEEK
#   incompatibilities on sdl2-compat builds; timestamps are not exposed.
# * Event objects are ordinary Scute classes, not CPython extension types.

import _sdl2
from ._error import error

QUIT = 0x100
APP_TERMINATING = 0x101
APP_LOWMEMORY = 0x102
APP_WILLENTERBACKGROUND = 0x103
APP_DIDENTERBACKGROUND = 0x104
APP_WILLENTERFOREGROUND = 0x105
APP_DIDENTERFOREGROUND = 0x106
WINDOWEVENT = 0x200
KEYDOWN = 0x300
KEYUP = 0x301
TEXTEDITING = 0x302
TEXTINPUT = 0x303
KEYMAPCHANGED = 0x304
MOUSEMOTION = 0x400
MOUSEBUTTONDOWN = 0x401
MOUSEBUTTONUP = 0x402
MOUSEWHEEL = 0x403
USEREVENT = 0x8000
NUMEVENTS = 0x10000

WINDOWEVENT_SHOWN = 1
WINDOWEVENT_HIDDEN = 2
WINDOWEVENT_EXPOSED = 3
WINDOWEVENT_MOVED = 4
WINDOWEVENT_RESIZED = 5
WINDOWEVENT_SIZE_CHANGED = 6
WINDOWEVENT_MINIMIZED = 7
WINDOWEVENT_MAXIMIZED = 8
WINDOWEVENT_RESTORED = 9
WINDOWEVENT_ENTER = 10
WINDOWEVENT_LEAVE = 11
WINDOWEVENT_FOCUS_GAINED = 12
WINDOWEVENT_FOCUS_LOST = 13
WINDOWEVENT_CLOSE = 14

_EVENT_NAMES = {
    QUIT: "Quit",
    WINDOWEVENT: "WindowEvent",
    KEYDOWN: "KeyDown",
    KEYUP: "KeyUp",
    TEXTINPUT: "TextInput",
    MOUSEMOTION: "MouseMotion",
    MOUSEBUTTONDOWN: "MouseButtonDown",
    MOUSEBUTTONUP: "MouseButtonUp",
    MOUSEWHEEL: "MouseWheel",
    USEREVENT: "UserEvent",
}

# Pairing table for unicode values of posted key events. Each entry is
# (key, scancode, mod, unicode). Entries are consumed FIFO by decoded key
# events with matching fields.
_posted_key_unicode = []


def _default_fields(event_type):
    fields = {}
    if event_type == KEYDOWN or event_type == KEYUP:
        fields["key"] = 0
        fields["scancode"] = 0
        fields["mod"] = 0
        fields["unicode"] = ""
    elif event_type == MOUSEMOTION:
        fields["pos"] = (0, 0)
        fields["rel"] = (0, 0)
        fields["buttons"] = (0, 0, 0)
    elif event_type == MOUSEBUTTONDOWN or event_type == MOUSEBUTTONUP:
        fields["pos"] = (0, 0)
        fields["button"] = 0
    elif event_type == WINDOWEVENT:
        fields["event"] = 0
        fields["data1"] = 0
        fields["data2"] = 0
    elif event_type == TEXTINPUT:
        fields["text"] = ""
    return fields


class Event:
    def __init__(self, event_type, attributes=None, **kwargs):
        if not isinstance(event_type, int):
            raise TypeError("Event type must be an integer")
        fields = _default_fields(event_type)
        if attributes is not None:
            if not isinstance(attributes, dict):
                raise TypeError("Event attributes must be a dict")
            for name in attributes:
                fields[name] = attributes[name]
        for name in kwargs:
            fields[name] = kwargs[name]
        self.type = event_type
        self._field_names = []
        for name in fields:
            self._field_names.append(name)
            setattr(self, name, fields[name])

    def __eq__(self, other):
        if not isinstance(other, Event):
            return False
        if self.type != other.type:
            return False
        if len(self._field_names) != len(other._field_names):
            return False
        for name in self._field_names:
            found = False
            for other_name in other._field_names:
                if other_name == name:
                    found = True
            if not found:
                return False
            if getattr(self, name) != getattr(other, name):
                return False
        return True

    def __ne__(self, other):
        return not self.__eq__(other)

    def __repr__(self):
        label = str(self.type)
        for name in _EVENT_NAMES:
            if name == self.type:
                label = str(self.type) + "-" + _EVENT_NAMES[name]
        names = []
        for name in self._field_names:
            names.append(name)
        names.sort()
        parts = ""
        for index in range(len(names)):
            if index > 0:
                parts += ", "
            name = names[index]
            parts += name + "=" + repr(getattr(self, name))
        return "<Event(" + label + " {" + parts + "})>"

    def __str__(self):
        return self.__repr__()


def _type_matches(event_type, spec):
    if spec is None:
        return True
    if isinstance(spec, int):
        return event_type == spec
    if isinstance(spec, (tuple, list)):
        for item in spec:
            if event_type == item:
                return True
        return False
    raise TypeError("event type filter must be an int, None or a sequence of ints")


def _check_point(value, what):
    if not isinstance(value, (tuple, list)) or len(value) != 2:
        raise TypeError(what + " must be a tuple of two integers")
    if not isinstance(value[0], (int, float)) or not isinstance(value[1], (int, float)):
        raise TypeError(what + " must be a tuple of two integers")
    return (int(value[0]), int(value[1]))


def _push_event_obj(event):
    event_type = event.type
    if event_type == QUIT:
        result = _sdl2.sdl_push_event(QUIT)
        return result
    if event_type == KEYDOWN or event_type == KEYUP:
        key = int(event.key)
        scancode = int(event.scancode)
        mod = int(event.mod)
        unicode_text = event.unicode
        if not isinstance(unicode_text, str):
            raise TypeError("Event unicode must be str")
        codepoint = _sdl2.sdl_char_code(unicode_text)
        result = _sdl2.sdl_push_event(event_type, key, scancode, mod, 0, codepoint)
        if result == 1:
            _posted_key_unicode.append((key, scancode, mod, unicode_text))
        return result
    if event_type == MOUSEBUTTONDOWN or event_type == MOUSEBUTTONUP:
        pos = _check_point(event.pos, "mouse event pos")
        button = int(event.button)
        state = 0
        if event_type == MOUSEBUTTONDOWN:
            state = 1
        return _sdl2.sdl_push_event(event_type, pos[0], pos[1], button, state, 1)
    if event_type == MOUSEMOTION:
        pos = _check_point(event.pos, "mouse motion pos")
        rel = _check_point(event.rel, "mouse motion rel")
        buttons = event.buttons
        state = 0
        if isinstance(buttons, (tuple, list)):
            if len(buttons) > 0 and buttons[0]:
                state = state | 1
            if len(buttons) > 1 and buttons[1]:
                state = state | 2
            if len(buttons) > 2 and buttons[2]:
                state = state | 4
        return _sdl2.sdl_push_event(event_type, pos[0], pos[1], rel[0], rel[1], state)
    if event_type == WINDOWEVENT:
        return _sdl2.sdl_push_event(event_type, int(event.event), int(event.data1), int(event.data2))
    if event_type == TEXTINPUT:
        raise error(
            "pygame.event.post does not support TEXTINPUT events on the SDL2 compatibility "
            "layer (polling TEXTINPUT events from native input still decodes their text)"
        )
    raise error("pygame.event.post does not support event type " + str(event_type))


def post(event):
    if not isinstance(event, Event):
        raise TypeError("event.post expects an Event")
    result = _push_event_obj(event)
    if result != 1:
        text = _sdl2.SDL_GetError()
        if text == "":
            text = "event was rejected by SDL"
        raise error(text)


def pump():
    _sdl2.SDL_PumpEvents()


def _take_posted_unicode(key, scancode, mod):
    index = 0
    while index < len(_posted_key_unicode):
        record = _posted_key_unicode[index]
        if record[0] == key and record[1] == scancode and record[2] == mod:
            value = record[3]
            _posted_key_unicode.pop(index)
            return value
        index += 1
    return None


def _decode(raw):
    if raw is None:
        return None
    event_type = raw[0]
    if event_type == QUIT:
        return Event(QUIT)
    if event_type == KEYDOWN or event_type == KEYUP:
        scancode = raw[1]
        key = raw[2]
        mod = raw[3]
        unicode_text = _take_posted_unicode(key, scancode, mod)
        if unicode_text is None:
            unicode_text = ""
        return Event(event_type, key=key, scancode=scancode, mod=mod, unicode=unicode_text)
    if event_type == TEXTINPUT:
        return Event(TEXTINPUT, text=raw[1])
    if event_type == MOUSEMOTION:
        x = raw[1]
        y = raw[2]
        xrel = raw[3]
        yrel = raw[4]
        state = raw[5]
        left = 0
        if (state & 1) != 0:
            left = 1
        middle = 0
        if (state & 2) != 0:
            middle = 1
        right = 0
        if (state & 4) != 0:
            right = 1
        return Event(
            MOUSEMOTION,
            pos=(x, y),
            rel=(xrel, yrel),
            buttons=(left, middle, right),
        )
    if event_type == MOUSEBUTTONDOWN or event_type == MOUSEBUTTONUP:
        x = raw[1]
        y = raw[2]
        button = raw[3]
        return Event(event_type, pos=(x, y), button=button)
    if event_type == WINDOWEVENT:
        return Event(WINDOWEVENT, event=raw[1], data1=raw[2], data2=raw[3])
    return Event(event_type)


def poll():
    return _decode(_sdl2.sdl_poll_event())


def _drain():
    events = []
    while True:
        event = poll()
        if event is None:
            return events
        events.append(event)


def get(eventtype=None, pump=True, exclude=None):
    if pump:
        _sdl2.SDL_PumpEvents()
    selected = []
    while True:
        event = poll()
        if event is None:
            break
        if not _type_matches(event.type, eventtype):
            continue
        if exclude is not None and _type_matches(event.type, exclude):
            continue
        selected.append(event)
    return selected


def peek(eventtype=None, pump=True):
    if pump:
        _sdl2.SDL_PumpEvents()
    events = _drain()
    found = False
    for event in events:
        if _type_matches(event.type, eventtype):
            found = True
    for event in events:
        result = _push_event_obj(event)
        if result != 1:
            text = _sdl2.SDL_GetError()
            if text == "":
                text = "event was rejected by SDL while peeking"
            raise error(text)
    return found


def clear(eventtype=None, pump=True):
    if pump:
        _sdl2.SDL_PumpEvents()
    events = _drain()
    keep = []
    removed = 0
    for event in events:
        if _type_matches(event.type, eventtype):
            removed = removed + 1
        else:
            keep.append(event)
    for event in keep:
        result = _push_event_obj(event)
        if result != 1:
            text = _sdl2.SDL_GetError()
            if text == "":
                text = "event was rejected by SDL while clearing"
            raise error(text)
    return removed
