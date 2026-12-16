package conformance_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestPygameSubsetMatchesCPython compares the Scute-native pygame subset with
// an installed CPython pygame when one is available. The test skips cleanly on
// machines without CPython pygame; Scute's own deterministic pygame runtime
// tests cover the subset unconditionally on hosts with SDL2.
func TestPygameSubsetMatchesCPython(t *testing.T) {
	python := requirePython(t)
	if err := exec.Command(python, "-c", "import pygame").Run(); err != nil {
		t.Skipf("CPython pygame is not installed: %v", err)
	}
	scute := buildScute(t)

	dir := t.TempDir()
	script := `import pygame

r = pygame.Rect(1, 2, 10, 20).move(5, -2)
print(r.x, r.y, r.width, r.height)
i = pygame.Rect(0, 0, 10, 10).inflate(4, 6)
print(i.x, i.y, i.width, i.height)
c = pygame.Color(10, 20, 30)
print(c.r, c.g, c.b, c.a)
red = pygame.Color("red")
print(red.r, red.g, red.b, red.a)

s = pygame.Surface((8, 6))
s.fill((10, 20, 30, 255))
p = s.get_at((0, 0))
print(s.get_size(), p.r, p.g, p.b, p.a)
pygame.draw.rect(s, (255, 0, 0, 255), (1, 1, 3, 2))
p = s.get_at((1, 1))
print(p.r, p.g, p.b, p.a)
p = s.get_at((4, 2))
print(p.r, p.g, p.b, p.a)
src = pygame.Surface((2, 2))
src.fill((1, 2, 3, 255))
d = s.blit(src, (0, 0))
print(d.x, d.y, d.width, d.height)
p = s.get_at((0, 0))
print(p.r, p.g, p.b, p.a)

pygame.init()
screen = pygame.display.set_mode((12, 8))
print(screen.get_size(), pygame.display.get_driver())
pygame.display.set_caption("diff")
print(pygame.display.get_caption()[0])
pygame.quit()
`
	path := filepath.Join(dir, "pygame_diff.py")
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(),
		"PYGAME_HIDE_SUPPORT_PROMPT=1",
		"SDL_VIDEODRIVER=dummy",
		"SDL_AUDIODRIVER=dummy",
		"PYTHONHASHSEED=0",
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONIOENCODING=utf-8",
	)
	wantOut, wantErr, wantExit := runDifferentialCommand(t, env, python, path)
	gotOut, gotErr, gotExit := runDifferentialCommand(t, env, scute, "run", path)
	if gotExit != wantExit || gotOut != wantOut || gotErr != wantErr {
		t.Fatalf("pygame subset differs from CPython\n--- scute (exit %d) ---\n%s%s\n--- CPython (exit %d) ---\n%s%s",
			gotExit, gotOut, gotErr, wantExit, wantOut, wantErr)
	}
}

func runDifferentialCommand(t *testing.T, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return normalizeNewlines(stdout.String()), normalizeNewlines(stderr.String()), 0
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("running %s: %v", name, err)
	}
	return normalizeNewlines(stdout.String()), normalizeNewlines(stderr.String()), exitErr.ExitCode()
}
