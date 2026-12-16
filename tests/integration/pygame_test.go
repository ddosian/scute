package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func integrationSDL2Available() bool {
	candidates := []string{
		"/opt/homebrew/lib/libSDL2-2.0.0.dylib",
		"/usr/local/lib/libSDL2-2.0.0.dylib",
		"/usr/local/lib/libSDL2-2.0.dylib",
		"/usr/local/lib/libSDL2.dylib",
		"/usr/local/lib/libSDL2-2.0.so.0",
		"/usr/lib/x86_64-linux-gnu/libSDL2-2.0.so.0",
		"/usr/lib/aarch64-linux-gnu/libSDL2-2.0.so.0",
		"/usr/lib/libSDL2-2.0.so.0",
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func TestBinaryPygameHeadlessSmoke(t *testing.T) {
	if !integrationSDL2Available() {
		t.Skip("SDL2 is not present in the documented platform library roots")
	}
	dir := t.TempDir()
	main := filepath.Join(dir, "main.py")
	source := `import pygame
print(pygame.version.vernum, pygame.init())
screen = pygame.display.set_mode((40, 30))
screen.fill((10, 20, 30, 255))
pygame.draw.rect(screen, (255, 0, 0, 255), (2, 2, 10, 8))
overlay = pygame.Surface((4, 4), pygame.SRCALPHA)
overlay.fill((0, 255, 0, 128))
screen.blit(overlay, (0, 0))
pygame.event.clear()
pygame.event.post(pygame.event.Event(pygame.KEYDOWN, key=pygame.K_a, unicode="a"))
ev = pygame.event.poll()
print(ev.type, ev.key, ev.unicode)
print(screen.get_at((5, 5)), screen.get_at((0, 0)))
pygame.display.flip()
pygame.display.set_caption("smoke")
print(pygame.display.get_caption()[0], pygame.display.get_driver())
pygame.quit()
`
	if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "pgame")
	if _, stderr, exit := runCLI(t, "", "build", "-o", bin, main); exit != 0 {
		t.Fatalf("build exit = %d, stderr = %s", exit, stderr)
	}
	cmd := exec.Command(bin)
	cmd.Env = commandEnv(map[string]string{"SDL_VIDEODRIVER": ""})
	// Remove SDL_VIDEODRIVER entirely rather than setting it empty so the
	// pygame display module's dummy-driver default is exercised.
	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "SDL_VIDEODRIVER=") {
			continue
		}
		env = append(env, entry)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("built pygame binary failed: %v\n%s", err, out)
	}
	want := "(2, 6, 0) (1, 0)\n" +
		"768 97 a\n" +
		"(255, 0, 0, 255) (4, 137, 14, 255)\n" +
		"smoke dummy\n"
	if string(out) != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

func TestBinaryPygameExplicitLibraryPathFailure(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "main.py")
	source := `try:
    import pygame
    print("loaded")
except ImportError as exc:
    print("missing", "SDL2" in str(exc))
`
	if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	bin := filepath.Join(dir, "pgame_missing")
	if _, stderr, exit := runCLI(t, "", "build", "--library-path", empty, "-o", bin, main); exit != 0 {
		t.Fatalf("build exit = %d, stderr = %s", exit, stderr)
	}
	cmd := exec.Command(bin)
	cmd.Env = commandEnv(nil)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("built binary failed: %v\n%s", err, out)
	}
	if want := "missing True\n"; string(out) != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

func TestBinaryPygameLibraryPathEnvironment(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "main.py")
	source := `try:
    import _sdl2
    print("loaded")
except ImportError:
    print("missing")
`
	if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	bin := filepath.Join(dir, "ffi_env")
	if _, stderr, exit := runCLIWithEnv(t, "", map[string]string{"SCUTE_LIBRARY_PATH": empty},
		"build", "-o", bin, main); exit != 0 {
		t.Fatalf("build exit = %d, stderr = %s", exit, stderr)
	}
	cmd := exec.Command(bin)
	cmd.Env = commandEnv(nil)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("built binary failed: %v\n%s", err, out)
	}
	if want := "missing\n"; string(out) != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}
