package flips

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const limit = `package example.limit

fun adult(age: Int): Boolean = AGE
`

const tests = `package example.limit

import kogo.test.assertTrue
import kogo.test.assertFalse

environment Unit

test "takes thirty for an adult" { tx, env ->
    assertTrue(adult(30))
}
`

// TestFlips runs flips.py on an application of its own, a git
// repository whose branch adds a comparison: the flip of it is listed
// while no test stands on its limit, and is not once one does.
func TestFlips(t *testing.T) {
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	kogoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "kogo")
	run(t, kogoRoot, nil, "go", "build", "-o", bin, "./cmd/kogo")
	// The test's own Go cache, warm with rt, the prelude and pgx, and not
	// the empty one of a run's own, which would build them afresh.
	cache := strings.TrimSpace(run(t, kogoRoot, nil, "go", "env", "GOCACHE"))

	app := t.TempDir()
	mod, err := os.ReadFile(filepath.Join(kogoRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	_, requires, _ := strings.Cut(string(mod), "\nrequire")
	goLine := regexp.MustCompile(`(?m)^go .*$`).FindString(string(mod))
	write(t, app, "go.mod", "module flipapp\n\n"+goLine+"\n\nrequire github.com/Cloud-Limo/kogo v0.0.0\n\n"+
		"replace github.com/Cloud-Limo/kogo => "+kogoRoot+"\n\nrequire"+requires)
	copyFile(t, filepath.Join(kogoRoot, "go.sum"), filepath.Join(app, "go.sum"))
	copyFile(t, "testdata/main.go", filepath.Join(app, "main/main.go"))
	write(t, app, "src/limit.kg", strings.Replace(limit, "AGE", "true", 1))
	write(t, app, "src/limit_test.kg", tests)
	git := func(args ...string) string {
		return run(t, app, nil, "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "base")
	base := strings.TrimSpace(git("rev-parse", "HEAD"))

	flips := func() string {
		return run(t, app, []string{"DATABASE_URL=" + url, "KOGO_FLIPS_GOCACHE=" + cache}, "python3", filepath.Join(kogoRoot, "flips/flips.py"),
			"--src", "src", "--base", base, "--", bin, "test", "src", "out", "main")
	}
	write(t, app, "src/limit.kg", strings.Replace(limit, "AGE", "age >= 18", 1))
	git("commit", "-qam", "a limit")
	out := flips()
	if !strings.Contains(out, "1 no test failed for:\n  src/limit.kg:3 >= to >  fun adult(age: Int): Boolean = age >= 18\n") {
		t.Errorf("with no test on the limit, want its flip listed\n%s", out)
	}
	write(t, app, "src/limit_test.kg", tests+`
test "takes eighteen for an adult, and not seventeen" { tx, env ->
    assertTrue(adult(18))
    assertFalse(adult(17))
}
`)
	git("commit", "-qam", "a test on the limit")
	out = flips()
	if !strings.Contains(out, "[1/1] src/limit.kg:3 >= to >: 1 tests fail") || !strings.Contains(out, "0 no test failed for:\n") {
		t.Errorf("with a test on the limit, want no flip listed\n%s", out)
	}
}

func run(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	text, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Dir(to), filepath.Base(to), string(text))
}
