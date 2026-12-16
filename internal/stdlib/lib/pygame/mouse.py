# pygame.mouse -- mouse constants and deterministic headless state (P11.06).
#
# Supported: button constants and get_pressed(num_buttons=3), get_pos(),
# get_rel() and get_focused(). Headless state is empty/deterministic and does
# not claim real pointer device capture; cursor visibility and grab APIs are
# not implemented.

BUTTON_LEFT = 1
BUTTON_MIDDLE = 2
BUTTON_RIGHT = 3
BUTTON_WHEELUP = 4
BUTTON_WHEELDOWN = 5
BUTTON_X1 = 6
BUTTON_X2 = 7


def get_pressed(num_buttons=3):
    if num_buttons != 3 and num_buttons != 5:
        raise ValueError("mouse.get_pressed num_buttons must be 3 or 5")
    values = []
    index = 0
    while index < num_buttons:
        values.append(False)
        index = index + 1
    return tuple(values)


def get_pos():
    return (0, 0)


def get_rel():
    return (0, 0)


def get_focused():
    return True
