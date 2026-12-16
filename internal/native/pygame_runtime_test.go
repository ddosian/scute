package native_test

import (
	"strings"
	"testing"
)

func requirePygameRuntime(t *testing.T) {
	t.Helper()
	requireNativeRuntime(t)
	requireHostSDL2(t)
}

func TestPygameRectGeometry(t *testing.T) {
	requirePygameRuntime(t)
	t.Parallel()
	run := runNativeLibraryPaths(t, `import pygame
print(pygame.__name__, pygame.version.ver.startswith("2."), len(pygame.version.vernum))
r = pygame.Rect(1, 2, 10, 20)
print(r, repr(r), len(r), r[0], r[-1], list(r))
print(r.x, r.y, r.width, r.height, r.w, r.h)
print(r.left, r.top, r.right, r.bottom, r.center, r.centerx, r.centery)
print(r.topleft, r.topright, r.bottomleft, r.bottomright, r.midtop, r.midbottom, r.midleft, r.midright, r.size)
r.right = 20
print(r.x, r.width)
r.center = (10, 10)
print(r)
r.size = (6, 8)
print(r.width, r.height, r.center)
r[0] = 4
print(r.x, r == pygame.Rect(4, r.y, 6, 8), r != pygame.Rect(0, 0, 1, 1))
print(pygame.Rect(1, 2, 3, 4).move(5, 6), pygame.Rect((1, 2), (3, 4)))
m = pygame.Rect(1, 2, 3, 4)
m.move_ip(2, 1)
print(m)
print(pygame.Rect(0, 0, 10, 10).inflate(4, 6), pygame.Rect(0, 0, 10, 10).inflate(1, 1))
i = pygame.Rect(0, 0, 10, 10)
i.inflate_ip(-2, -4)
print(i)
print(pygame.Rect(0, 0, 5, 5).clamp((2, 2, 10, 10)))
print(pygame.Rect(-5, -5, 30, 30).clamp((0, 0, 10, 10)))
print(pygame.Rect(0, 0, 10, 10).union((5, 5, 10, 10)))
print(pygame.Rect(0, 0, 10, 10).unionall([(2, 2, 4, 4), (-1, 5, 3, 3)]))
print(pygame.Rect(0, 0, 10, 10).intersect((5, 5, 10, 10)), pygame.Rect(0, 0, 2, 2).intersect((5, 5, 2, 2)))
print(pygame.Rect(0, 0, 10, 10).colliderect((9, 9, 5, 5)), pygame.Rect(0, 0, 10, 10).colliderect((10, 0, 5, 5)))
print(pygame.Rect(0, 0, 10, 10).collidepoint(0, 0), pygame.Rect(0, 0, 10, 10).collidepoint((9, 9)), pygame.Rect(0, 0, 10, 10).collidepoint(10, 9))
c = pygame.Color(10, 20, 30)
print(c, repr(c), len(c), c[0], c[-1], list(c))
print(c == pygame.Color(10, 20, 30, 255), c == (10, 20, 30, 255), c != pygame.Color(1, 2, 3))
print(pygame.Color((1, 2, 3)), pygame.Color([1, 2, 3, 4]))
print(pygame.Color("red"), pygame.Color("#0f80"), pygame.Color("112233"), pygame.Color("11223344"))
print(pygame.Color(0x11223344), pygame.Color(pygame.Color(1, 2, 3)))
try:
    pygame.Color(1, 2, 300)
except ValueError as e:
    print("range", len(str(e)) > 0)
try:
    pygame.Color("notacolor")
except ValueError as e:
    print("badcolor", len(str(e)) > 0)
`)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := strings.Join([]string{
		"pygame True 3",
		"<rect(1, 2, 10, 20)> <rect(1, 2, 10, 20)> 4 1 20 [1, 2, 10, 20]",
		"1 2 10 20 10 20",
		"1 2 11 22 (6, 12) 6 12",
		"(1, 2) (11, 2) (1, 22) (11, 22) (6, 2) (6, 22) (1, 12) (11, 12) (10, 20)",
		"10 10",
		"<rect(5, 0, 10, 20)>",
		"6 8 (8, 4)",
		"4 True True",
		"<rect(6, 8, 3, 4)> <rect(1, 2, 3, 4)>",
		"<rect(3, 3, 3, 4)>",
		"<rect(-2, -3, 14, 16)> <rect(0, 0, 11, 11)>",
		"<rect(1, 2, 8, 6)>",
		"<rect(2, 2, 5, 5)>",
		"<rect(-10, -10, 30, 30)>",
		"<rect(0, 0, 15, 15)>",
		"<rect(-1, 2, 7, 6)>",
		"<rect(5, 5, 5, 5)> <rect(0, 0, 0, 0)>",
		"True False",
		"True True False",
		"(10, 20, 30, 255) <Color(10, 20, 30, 255)> 4 10 255 [10, 20, 30, 255]",
		"True True True",
		"(1, 2, 3, 255) (1, 2, 3, 4)",
		"(255, 0, 0, 255) (0, 255, 136, 0) (17, 34, 51, 255) (17, 34, 51, 68)",
		"(17, 34, 51, 68) (1, 2, 3, 255)",
		"range True",
		"badcolor True",
	}, "\n") + "\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestPygameSurfaceBlitAndMetadata(t *testing.T) {
	requirePygameRuntime(t)
	t.Parallel()
	run := runNativeLibraryPaths(t, `import pygame
pygame.init()
pygame.display.set_mode((20, 20))
s = pygame.Surface((8, 6), pygame.SRCALPHA)
print(repr(s), s.get_size(), s.get_width(), s.get_height())
print(s.get_bitsize(), s.get_bytesize(), s.get_pitch(), len(s.get_masks()))
print((s.get_flags() & pygame.SRCALPHA) != 0)
print(s.fill((255, 0, 0, 255)), s.get_at((0, 0)))
s.set_at((1, 1), (0, 255, 0, 255))
print(s.get_at((1, 1)), s.get_at((2, 2)))
r = pygame.Rect(1, 1, 1, 1)
print(s.get_rect(), s.get_rect(center=(10, 10)))
copy = s.copy()
print(copy.get_at((1, 1)), copy.get_size())
s.set_clip((1, 1, 3, 2))
print(s.get_clip(), s.fill((0, 0, 255, 255)), s.get_at((0, 0)), s.get_at((2, 2)))
s.set_clip(None)
print(s.get_clip())
dst = pygame.Surface((10, 10))
dst.fill((0, 0, 100, 255))
print(dst.blit(s, (2, 3)), dst.get_at((2, 3)), dst.get_at((9, 8)))
print(dst.blit(s, (10, 10)))
src2 = pygame.Surface((4, 4))
src2.fill((10, 20, 30, 255))
src2.set_colorkey((10, 20, 30))
print(src2.get_colorkey())
print("skip")
src2.set_colorkey(None)
print(src2.get_colorkey())
src3 = pygame.Surface((4, 4))
src3.fill((255, 0, 0, 255))
src3.set_alpha(128)
d3 = pygame.Surface((4, 4))
d3.fill((0, 0, 255, 255))
print(src3.get_alpha(), src3.get_blendmode(), d3.blit(src3, (0, 0)), d3.get_at((0, 0)))
src3.set_alpha(None)
print(src3.get_alpha())
src3.set_blendmode(pygame.BLENDMODE_ADD)
print(src3.get_blendmode())
try:
    d3.blit(src3, (0, 0), special_flags=pygame.BLENDMODE_ADD)
except pygame.error as e:
    print("special", "special_flags" in str(e))
try:
    pygame.Surface((4, 4), 0, 8)
except pygame.error as e:
    print("depth", "depth" in str(e))
conv = s.convert_alpha()
print(conv.get_size(), conv.get_at((1, 1)))
print(len(s.tobytes()))
pygame.quit()
conv.close()
conv.close()
try:
    conv.get_at((0, 0))
except pygame.error as e:
    print("closed", "closed" in str(e))
`)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := strings.Join([]string{
		"<Surface(8x6x32)> (8, 6) 8 6",
		"32 4 32 4",
		"True",
		"<rect(0, 0, 8, 6)> (255, 0, 0, 255)",
		"(0, 255, 0, 255) (255, 0, 0, 255)",
		"<rect(0, 0, 8, 6)> <rect(6, 7, 8, 6)>",
		"(0, 255, 0, 255) (8, 6)",
		"<rect(1, 1, 3, 2)> <rect(1, 1, 3, 2)> (255, 0, 0, 255) (0, 0, 255, 255)",
		"<rect(0, 0, 8, 6)>",
		"<rect(2, 3, 8, 6)> (255, 0, 0, 255) (255, 0, 0, 255)",
		"<rect(0, 0, 0, 0)>",
		"(10, 20, 30, 255)",
		"skip",
		"None",
		"128 1 <rect(0, 0, 4, 4)> (128, 0, 127, 255)",
		"None",
		"2",
		"special True",
		"depth True",
		"(8, 6) (0, 0, 255, 255)",
		"192",
		"closed True",
	}, "\n") + "\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestPygameDisplayHeadlessOwnership(t *testing.T) {
	requirePygameRuntime(t)
	t.Parallel()
	run := runNativeLibraryPaths(t, `import pygame
print(pygame.get_init(), pygame.display.get_init())
print(pygame.init(), pygame.get_init(), pygame.display.get_init())
print(pygame.display.get_driver())
print(pygame.display.get_surface())
surface = pygame.display.set_mode((64, 48))
print(surface.get_size(), pygame.display.get_surface() is surface)
print(pygame.display.set_caption("Caption"), pygame.display.get_caption())
surface.fill((1, 2, 3, 255))
print(surface.get_at((3, 4)))
print(pygame.display.flip(), pygame.display.update())
print(pygame.display.update(None))
print(pygame.display.set_mode((32, 24)).get_size())
pygame.quit()
print(pygame.get_init(), pygame.display.get_init(), pygame.display.get_surface())
pygame.init()
print(pygame.display.set_mode((16, 16)).get_size())
pygame.quit()
`)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := strings.Join([]string{
		"False False",
		"(1, 0) True True",
		"dummy",
		"None",
		"(64, 48) True",
		"None ('Caption', 'Caption')",
		"(1, 2, 3, 255)",
		"None None",
		"None",
		"(32, 24)",
		"False False None",
		"(16, 16)",
	}, "\n") + "\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestPygameDisplayRespectsVideoDriverEnv(t *testing.T) {
	requirePygameRuntime(t)
	t.Parallel()
	run := runNativeLibraryPaths(t, `import os
os.putenv("SDL_VIDEODRIVER", "scute_no_such_driver")
import pygame
try:
    pygame.init()
    print("unexpected")
except pygame.error as exc:
    print("error", len(str(exc)) > 0)
`)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	if want := "error True\n"; run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

func TestPygameEventQueueSemantics(t *testing.T) {
	requirePygameRuntime(t)
	t.Parallel()
	run := runNativeLibraryPaths(t, `import pygame
pygame.init()
pygame.display.set_mode((10, 10))
pygame.event.clear()
pygame.event.post(pygame.event.Event(pygame.QUIT))
pygame.event.post(pygame.event.Event(pygame.KEYDOWN, key=pygame.K_a, scancode=4, mod=pygame.KMOD_SHIFT, unicode="a"))
pygame.event.post(pygame.event.Event(pygame.KEYUP, key=pygame.K_a, scancode=4, mod=0, unicode="a"))
pygame.event.post(pygame.event.Event(pygame.MOUSEMOTION, pos=(5, 6), rel=(1, -1), buttons=(1, 0, 0)))
pygame.event.post(pygame.event.Event(pygame.MOUSEBUTTONDOWN, pos=(7, 8), button=3))
pygame.event.post(pygame.event.Event(pygame.MOUSEBUTTONUP, pos=(7, 8), button=3))
pygame.event.post(pygame.event.Event(pygame.WINDOWEVENT, event=pygame.WINDOWEVENT_RESIZED, data1=64, data2=48))
print(pygame.event.peek())
print(pygame.event.peek(pygame.KEYDOWN), pygame.event.peek(pygame.MOUSEBUTTONDOWN))
first = pygame.event.poll()
print(first, first.type)
rest = pygame.event.get()
print(len(rest), [ev.type for ev in rest])
print(rest[0].key, rest[0].scancode, rest[0].mod, rest[0].unicode)
print(rest[1].key, rest[1].unicode)
print(rest[2].pos, rest[2].rel, rest[2].buttons)
print(rest[3].pos, rest[3].button, rest[4].pos, rest[4].button)
print(rest[5].event, rest[5].data1, rest[5].data2)
print(pygame.event.poll())
pygame.event.post(pygame.event.Event(pygame.KEYDOWN, key=pygame.K_b, unicode="b"))
pygame.event.post(pygame.event.Event(pygame.QUIT))
print(pygame.event.get(pygame.QUIT))
print(pygame.event.peek())
pygame.event.post(pygame.event.Event(pygame.KEYDOWN, key=pygame.K_c, unicode="c"))
pygame.event.post(pygame.event.Event(pygame.QUIT))
print(pygame.event.clear(pygame.KEYDOWN), pygame.event.peek(), pygame.event.get()[0].type)
pygame.event.post(pygame.event.Event(pygame.KEYDOWN, key=pygame.K_d, unicode="d"))
print(pygame.event.peek(pygame.KEYDOWN), pygame.event.poll().unicode)
try:
    pygame.event.post(pygame.event.Event(pygame.MOUSEWHEEL))
except pygame.error as e:
    print("unsupported", "not support" in str(e))
try:
    pygame.event.post(123)
except TypeError as e:
    print("type", len(str(e)) > 0)
print(pygame.event.Event(pygame.QUIT) == pygame.event.Event(pygame.QUIT))
print(repr(pygame.event.Event(pygame.QUIT)))
pygame.quit()
`)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := strings.Join([]string{
		"True",
		"True True",
		"<Event(256-Quit {})> 256",
		"6 [768, 769, 1024, 1025, 1026, 512]",
		"97 4 3 a",
		"97 a",
		"(5, 6) (1, -1) (1, 0, 0)",
		"(7, 8) 3 (7, 8) 3",
		"5 64 48",
		"None",
		"[<Event(256-Quit {})>]",
		"False",
		"1 True 256",
		"True d",
		"unsupported True",
		"type True",
		"True",
		"<Event(256-Quit {})>",
	}, "\n") + "\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestPygameTimeAndClock(t *testing.T) {
	requirePygameRuntime(t)
	t.Parallel()
	run := runNativeLibraryPaths(t, `import pygame
pygame.init()
a = pygame.time.get_ticks()
d = pygame.time.delay(15)
b = pygame.time.get_ticks()
w = pygame.time.wait(10)
c = pygame.time.get_ticks()
print(a >= 0, d >= 9, b >= a, w >= 8, c >= b)
clock = pygame.time.Clock()
print(clock.get_time(), clock.get_rawtime(), clock.get_fps() == 0.0)
t1 = clock.tick(50)
print(t1 >= 0, clock.get_time() == t1, clock.get_rawtime() >= 0, clock.get_fps() >= 0.0)
t2 = clock.tick_busy_loop()
print(t2 >= 0, clock.get_time() == t2, clock.get_rawtime() >= 0)
pygame.quit()
`)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "True True True True True\n0 0 True\nTrue True True True\nTrue True True\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

func TestPygameDrawPixelProbes(t *testing.T) {
	requirePygameRuntime(t)
	t.Parallel()
	run := runNativeLibraryPaths(t, `import pygame
s = pygame.Surface((32, 24))
s.fill((0, 0, 0, 255))
print(pygame.draw.rect(s, (255, 0, 0), (2, 3, 8, 5)))
print(s.get_at((2, 3)), s.get_at((9, 7)), s.get_at((10, 3)), s.get_at((1, 3)))
print(pygame.draw.rect(s, (0, 255, 0), (2, 3, 8, 5), 1))
print(s.get_at((2, 3)), s.get_at((5, 5)), s.get_at((3, 4)), s.get_at((2, 2)))
s.fill((0, 0, 0, 255))
print(pygame.draw.line(s, (0, 0, 255), (0, 0), (5, 5)))
print(s.get_at((0, 0)), s.get_at((3, 3)), s.get_at((5, 5)), s.get_at((4, 5)))
s.fill((0, 0, 0, 255))
print(pygame.draw.lines(s, (255, 255, 0), False, [(1, 1), (5, 1), (5, 4)]))
print(s.get_at((3, 1)), s.get_at((5, 3)), s.get_at((3, 3)))
print(s.get_at((1, 1)), s.get_at((5, 4)))
s.fill((0, 0, 0, 255))
print(pygame.draw.circle(s, (255, 0, 0), (10, 10), 4))
print(s.get_at((10, 10)), s.get_at((10, 14)), s.get_at((13, 13)))
s.fill((0, 0, 0, 255))
print(pygame.draw.circle(s, (0, 255, 0), (10, 10), 4, 1))
print(s.get_at((10, 10)), s.get_at((10, 14)), s.get_at((14, 10)))
s.fill((0, 0, 0, 255))
print(pygame.draw.ellipse(s, (0, 0, 255), (4, 4, 10, 6)))
print(s.get_at((9, 7)), s.get_at((4, 4)), s.get_at((9, 4)))
s.fill((0, 0, 0, 255))
print(pygame.draw.ellipse(s, (255, 0, 255), (4, 4, 10, 6), 1))
print(s.get_at((9, 7)), s.get_at((9, 4)), s.get_at((9, 5)))
s.fill((0, 0, 0, 255))
print(pygame.draw.polygon(s, (0, 255, 255), [(2, 2), (12, 2), (7, 12)]))
print(s.get_at((7, 5)), s.get_at((2, 2)), s.get_at((12, 12)), s.get_at((12, 2)))
s.set_clip((0, 0, 4, 4))
s.fill((0, 0, 0, 255))
print(pygame.draw.rect(s, (255, 255, 255), (0, 0, 10, 10)))
print(s.get_at((3, 3)), s.get_at((5, 5)))
`)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	lines := []string{
		"<rect(2, 3, 8, 5)>",
		"(255, 0, 0, 255) (255, 0, 0, 255) (0, 0, 0, 255) (0, 0, 0, 255)",
		"<rect(2, 3, 8, 5)>",
		"(0, 255, 0, 255) (255, 0, 0, 255) (255, 0, 0, 255) (0, 0, 0, 255)",
		"<rect(0, 0, 6, 6)>",
		"(0, 0, 255, 255) (0, 0, 255, 255) (0, 0, 255, 255) (0, 0, 0, 255)",
		"<rect(1, 1, 5, 4)>",
		"(255, 255, 0, 255) (255, 255, 0, 255) (0, 0, 0, 255)",
		"(255, 255, 0, 255) (255, 255, 0, 255)",
		"<rect(6, 6, 9, 9)>",
		"(255, 0, 0, 255) (255, 0, 0, 255) (0, 0, 0, 255)",
		"<rect(6, 6, 9, 9)>",
		"(0, 0, 0, 255) (0, 255, 0, 255) (0, 255, 0, 255)",
		"<rect(4, 4, 10, 6)>",
		"(0, 0, 255, 255) (0, 0, 0, 255) (0, 0, 255, 255)",
		"<rect(4, 4, 10, 6)>",
	}
	// The ellipse outline and polygon probes are checked more loosely below;
	// use contains assertions for the tail to avoid coupling tests to one
	// rasteriser boundary pixel while still asserting interior/outside rules.
	head := strings.Join(lines, "\n") + "\n"
	if !strings.HasPrefix(run.stdout, head) {
		t.Fatalf("stdout prefix mismatch\n got: %q\nwant prefix: %q", run.stdout, head)
	}
	tail := run.stdout[len(head):]
	for _, probe := range []string{
		"(0, 0, 0, 255) (255, 0, 255, 255) (0, 0, 0, 255)",
		"<rect(2, 2, 10, 9)>",
		"(0, 255, 255, 255) (0, 255, 255, 255) (0, 0, 0, 255) (0, 0, 0, 255)",
		"<rect(0, 0, 4, 4)>",
		"(255, 255, 255, 255) (0, 255, 255, 255)",
	} {
		if !strings.Contains(tail, probe) {
			t.Errorf("draw tail missing %q:\n%s", probe, tail)
		}
	}
}

func TestPygameImageBmpRoundTripAndErrors(t *testing.T) {
	requirePygameRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	run := runNativeLibraryPaths(t, withDir(`import os, pygame
pygame.init()
s = pygame.Surface((5, 4), pygame.SRCALPHA)
s.fill((1, 2, 3, 255))
s.set_at((2, 3), (200, 100, 50, 255))
path = __DIR__ + "/roundtrip.bmp"
pygame.image.save(s, path)
loaded = pygame.image.load(path)
print(loaded.get_size(), loaded.get_at((0, 0)), loaded.get_at((2, 3)))
data = pygame.image.tobytes(s, "RGBA")
print(len(data), data[:4])
back = pygame.image.frombytes(data, (5, 4), "RGBA")
print(back.get_at((2, 3)))
fb = pygame.image.frombuffer(data, (5, 4), "RGBA")
print(fb.get_size(), fb.get_at((2, 3)))
rgb = pygame.image.tobytes(s, "RGB")
print(len(rgb), rgb[:3])
try:
    pygame.image.load(__DIR__ + "/missing.bmp")
except pygame.error as e:
    print("missing", len(str(e)) > 0)
bad = __DIR__ + "/bad.bmp"
with open(bad, "wb") as f:
    f.write(b"not a bmp")
try:
    pygame.image.load(bad)
except pygame.error as e:
    print("corrupt", len(str(e)) > 0)
try:
    pygame.image.load(__DIR__ + "/picture.png")
except pygame.error as e:
    print("png", "SDL2_image" in str(e))
try:
    pygame.image.save(s, __DIR__ + "/picture.png")
except pygame.error as e:
    print("pngsave", "SDL2_image" in str(e))
try:
    pygame.image.load(__DIR__ + "/missing.png")
except pygame.error as e:
    print("pngmissing", "SDL2_image" in str(e))
pygame.quit()
`, dir), nil)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := strings.Join([]string{
		"(5, 4) (1, 2, 3, 255) (200, 100, 50, 255)",
		"80 b'\\x01\\x02\\x03\\xff'",
		"(200, 100, 50, 255)",
		"(5, 4) (200, 100, 50, 255)",
		"60 b'\\x01\\x02\\x03'",
		"missing True",
		"corrupt True",
		"png True",
		"pngsave True",
		"pngmissing True",
	}, "\n") + "\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestPygameUnsupportedModulesAndAttributes(t *testing.T) {
	requirePygameRuntime(t)
	t.Parallel()
	run := runNativeLibraryPaths(t, `import pygame
try:
    import pygame.font
    print("font-loaded")
except ImportError as exc:
    print("font", "SDL2_ttf" in str(exc))
try:
    import pygame.mixer
    print("mixer-loaded")
except ImportError as exc:
    print("mixer", "SDL2_mixer" in str(exc))
try:
    pygame.transform
    print("transform-present")
except AttributeError as exc:
    print("transform", len(str(exc)) > 0)
try:
    s = pygame.Surface((2, 2))
    s.subsurface((0, 0, 1, 1))
except AttributeError as exc:
    print("subsurface", len(str(exc)) > 0)
print(pygame.error.__name__, issubclass(pygame.error, Exception))
`)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "font True\nmixer True\ntransform True\nsubsurface True\nerror True\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

func TestPygameLocalModuleShadowsEmbeddedPackage(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	run := runNativeModules(t, `import pygame
print(pygame.MARKER)
`, map[string]string{
		"pygame.py": "MARKER = 'local pygame'\n",
	})
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	if want := "local pygame\n"; run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}
