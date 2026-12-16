# pygame.key -- key constants and deterministic headless state (P11.06).
#
# Supported: the common pygame/SDL2 keycode constants (K_*), modifier
# constants (KMOD_*), scancode constants (KSCAN_*), get_pressed(), get_mods()
# and get_focused(). Headless input state is a deterministic all-zero
# 512-entry tuple; no real keyboard device state is claimed. Key names and
# per-event key mapping are not implemented.

K_ESCAPE = 27
K_RETURN = 13
K_BACKSPACE = 8
K_TAB = 9
K_SPACE = 32
K_DELETE = 127

K_0 = 48
K_1 = 49
K_2 = 50
K_3 = 51
K_4 = 52
K_5 = 53
K_6 = 54
K_7 = 55
K_8 = 56
K_9 = 57

K_a = 97
K_b = 98
K_c = 99
K_d = 100
K_e = 101
K_f = 102
K_g = 103
K_h = 104
K_i = 105
K_j = 106
K_k = 107
K_l = 108
K_m = 109
K_n = 110
K_o = 111
K_p = 112
K_q = 113
K_r = 114
K_s = 115
K_t = 116
K_u = 117
K_v = 118
K_w = 119
K_x = 120
K_y = 121
K_z = 122

K_UP = 1073741906
K_DOWN = 1073741905
K_LEFT = 1073741904
K_RIGHT = 1073741903

K_F1 = 1073741882
K_F2 = 1073741883
K_F3 = 1073741884
K_F4 = 1073741885
K_F5 = 1073741886
K_F6 = 1073741887
K_F7 = 1073741888
K_F8 = 1073741889
K_F9 = 1073741890
K_F10 = 1073741891
K_F11 = 1073741892
K_F12 = 1073741893

K_INSERT = 1073741897
K_HOME = 1073741898
K_PAGEUP = 1073741899
K_END = 1073741901
K_PAGEDOWN = 1073741902
K_CAPSLOCK = 1073741881
K_KP_ENTER = 1073741912

K_LCTRL = 1073742048
K_LSHIFT = 1073742049
K_LALT = 1073742050
K_RCTRL = 1073742052
K_RSHIFT = 1073742053
K_RALT = 1073742054

KMOD_NONE = 0
KMOD_LSHIFT = 1
KMOD_RSHIFT = 2
KMOD_SHIFT = 3
KMOD_LCTRL = 64
KMOD_RCTRL = 128
KMOD_CTRL = 192
KMOD_LALT = 256
KMOD_RALT = 512
KMOD_ALT = 768
KMOD_LGUI = 1024
KMOD_RGUI = 2048
KMOD_GUI = 3072
KMOD_NUM = 4096
KMOD_CAPS = 8192
KMOD_MODE = 16384
KMOD_SCROLL = 32768

KSCAN_A = 4
KSCAN_RETURN = 40
KSCAN_ESCAPE = 41
KSCAN_SPACE = 44
KSCAN_F1 = 58
KSCAN_RIGHT = 79
KSCAN_LEFT = 80
KSCAN_DOWN = 81
KSCAN_UP = 82
KSCAN_LCTRL = 224
KSCAN_LSHIFT = 225
KSCAN_LALT = 226
KSCAN_RCTRL = 228
KSCAN_RSHIFT = 229
KSCAN_RALT = 230


class _KeyState:
    # Empty key state with pygame's 512-entry scancode/pressed view. Indexing
    # any keycode/scancode returns 0 so large K_* constants (arrows, F-keys)
    # also probe deterministically without a sparse giant tuple.

    def __len__(self):
        return 512

    def __getitem__(self, index):
        if isinstance(index, int):
            return False
        raise TypeError("key state indices must be integers")

    def __iter__(self):
        index = 0
        while index < 512:
            yield False
            index = index + 1

    def __eq__(self, other):
        if isinstance(other, _KeyState):
            return True
        if isinstance(other, (tuple, list)):
            if len(other) != 512:
                return False
            for value in other:
                if value:
                    return False
            return True
        return False

    def __ne__(self, other):
        return not self.__eq__(other)

    def __repr__(self):
        return "<KeyState all-released>"


def get_pressed():
    return _KeyState()


def get_mods():
    return 0


def get_focused():
    return True
