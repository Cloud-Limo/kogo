// Package mergecheck tests mise-tasks/merge-check, the poller's check
// before a merge and on main after it (DEV-1855, DEV-2355): its order, the conditions that skip a
// check, and that the first check to fail stops it, named. A stub mise
// stands in for every check, so none of them runs here.
package mergecheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stub is mise as merge-check calls it: it logs the check and its
// KOGO, fails the check $FAIL names, and prints the check's passing
// end, or what $dir/<check>.out holds.
const stub = `#!/usr/bin/env bash
case "$*" in
"run testdb") n=testdb ;;
"exec -- go test -count=1 ./...") n=gotest ;;
"run x") n=x ;;
"run leaks") n=leaks ;;
"run kotlin") n=kotlin ;;
"-C $CUSOON2 run test-kogo") n=test-kogo ;;
"-C $CUSOON2 tasks info test-kogo") exit 0 ;;
*) echo "stub mise: unknown call: $*"; exit 99 ;;
esac
echo "$n${KOGO:+ KOGO=$KOGO}" >> "$STUB/log"
[ "${FAIL:-}" = "$n" ] && { echo "$n failed"; exit 3; }
[ -f "$STUB/$n.out" ] && { cat "$STUB/$n.out"; exit 0; }
case $n in
leaks) printf 'no leaks found\nno leaks found\nno leaks found\n' ;;
kotlin) printf '412 cases of 97 names, 0 differ\ndeviations: kotlinc refuses all 31\nrefused: kotlinc and kogo check refuse all 12\n' ;;
test-kogo) echo "test-kogo: 2120 tests, emit, wall, builds pass" ;;
esac
`

type run struct {
	tree, stub string
	env        []string
}

// setup makes a Kogo tree whose main holds go.mod and, when x, x/go.mod,
// and whose HEAD changes paths on top of it.
func setup(t *testing.T, x bool, paths ...string) *run {
	t.Helper()
	dir := t.TempDir()
	r := &run{tree: filepath.Join(dir, "kogo"), stub: filepath.Join(dir, "stub")}
	cusoon2 := filepath.Join(dir, "cusoon2")
	for _, d := range []string{r.tree, r.stub, cusoon2} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(r.stub, "mise"), stub, 0o755)
	for _, task := range []string{"merge-check", "merge-base", "leaks"} {
		script, err := os.ReadFile("../../mise-tasks/" + task)
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(r.tree, "mise-tasks", task), string(script), 0o755)
	}
	write(t, filepath.Join(r.tree, "go.mod"), "module k\n", 0o644)
	if x {
		write(t, filepath.Join(r.tree, "x", "go.mod"), "module x\n", 0o644)
	}
	r.env = append(os.Environ(), "PATH="+r.stub+string(os.PathListSeparator)+os.Getenv("PATH"),
		"STUB="+r.stub, "CUSOON2="+cusoon2, "KOGO=", "FAIL=",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	r.git(t, "init", "-q", "-b", "main")
	r.git(t, "add", ".")
	r.git(t, "commit", "-qm", "main")
	r.git(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	r.git(t, "checkout", "-qb", "pr")
	for _, p := range paths {
		write(t, filepath.Join(r.tree, p), "changed\n", 0o644)
	}
	r.git(t, "add", ".")
	r.git(t, "commit", "-qm", "pr", "--allow-empty")
	return r
}

func write(t *testing.T, path, s string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), mode); err != nil {
		t.Fatal(err)
	}
}

func (r *run) git(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = r.tree, r.env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// check runs merge-check with env added, giving its exit code, its
// output and the checks the stub saw, in order.
func (r *run) check(t *testing.T, env ...string) (int, string, []string) {
	t.Helper()
	cmd := exec.Command(filepath.Join(r.tree, "mise-tasks", "merge-check"))
	cmd.Dir, cmd.Env = t.TempDir(), append(r.env, env...)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		e, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = e.ExitCode()
	}
	log, _ := os.ReadFile(filepath.Join(r.stub, "log"))
	ran := strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(log)), " KOGO=", "@"))
	t.Logf("output:\n%s", out)
	return code, string(out), ran
}

// last is out's last line.
func last(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return lines[len(lines)-1]
}

func same(a, b []string) bool { return strings.Join(a, " ") == strings.Join(b, " ") }

// Each condition the check has: kotlin and test-kogo need more than .md
// files changed; x needs x/go.mod and a diff touching what kogox is built from.
func TestOrderAndConditions(t *testing.T) {
	all := []string{"testdb", "gotest", "x", "leaks", "kotlin", "test-kogo@"}
	for _, c := range []struct {
		name  string
		x     bool
		paths []string
		ran   []string
		said  string
	}{
		{"code in emit", true, []string{"emit/a.go"}, all, "test-kogo: 2120 tests, emit, wall, builds pass"},
		{"go.mod", true, []string{"go.mod"}, all, ""},
		{"no x/go.mod", false, []string{"emit/a.go"}, []string{"testdb", "gotest", "leaks", "kotlin", "test-kogo@"}, ""},
		{"code outside kogox", true, []string{"sqlpass/a.go"}, []string{"testdb", "gotest", "leaks", "kotlin", "test-kogo@"}, ""},
		{"md only", true, []string{"doc/a.md", "spec.md"}, []string{"testdb", "gotest", "leaks"},
			"checks skipped: the PR changes only .md files"},
		{"md only in x", true, []string{"x/README.md"}, []string{"testdb", "gotest", "x", "leaks"}, ""},
		{"no change", true, nil, []string{"testdb", "gotest", "leaks"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := setup(t, c.x, c.paths...)
			want := append([]string{}, c.ran...)
			if n := len(want); n > 0 && want[n-1] == "test-kogo@" {
				want[n-1] += r.tree
			}
			code, out, ran := r.check(t)
			if code != 0 || last(out) != "merge-check: pass" || !same(ran, want) {
				t.Fatalf("exit %d, last %q, ran %v; want 0, merge-check: pass, %v", code, last(out), ran, want)
			}
			if !strings.Contains(out, c.said+"\n") {
				t.Fatalf("output lacks %q", c.said)
			}
		})
	}
}

// The first check to fail, by its exit or by how its output ends, stops
// the rest and is named on the last line.
func TestStopsAtFirstFailure(t *testing.T) {
	order := []string{"testdb", "gotest", "x", "leaks", "kotlin", "test-kogo"}
	for i, c := range []struct{ stub, name, out, why string }{
		{"gotest", "go test", "", "exit 3"},
		{"leaks", "mise run leaks", "no leaks found\nno leaks found\n", "did not end `no leaks found` three times"},
		{"kotlin", "mise run kotlin", "0 cases of 97 names, 0 differ\ndeviations: kotlinc refuses all 31\nrefused: kotlinc and kogo check refuse all 12\n",
			"`0 cases of 97 names, 0 differ`: no case ran"},
		{"kotlin", "mise run kotlin", "412 cases of 97 names, 2 differ\ndeviations: kotlinc refuses all 31\nrefused: kotlinc and kogo check refuse all 12\n",
			"ends `412 cases of 97 names, 2 differ`"},
		{"kotlin", "mise run kotlin", "deviations: kotlinc refuses all 31\n", "stopped before its last lines"},
		{"kotlin", "mise run kotlin", "412 cases of 97 names, 0 differ\n\ndeviations: kotlinc refuses all 31\nrefused: kotlinc and kogo check refuse all 12\n",
			"ends ``"},
		{"test-kogo", "test-kogo", "test-kogo: 3 fail\n", "ends `test-kogo: 3 fail`"},
	} {
		t.Run(c.stub+"/"+c.why, func(t *testing.T) {
			r := setup(t, true, "emit/a.go")
			env := []string{"FAIL=" + c.stub}
			if c.out != "" {
				write(t, filepath.Join(r.stub, c.stub+".out"), c.out, 0o644)
				env = nil
			}
			code, out, ran := r.check(t, env...)
			want := "merge-check: fail: " + c.name + ": " + c.why
			n := 0
			for n < len(order) && order[n] != c.stub {
				n++
			}
			if code == 0 || last(out) != want || len(ran) != n+1 || strings.Split(ran[n], "@")[0] != c.stub {
				t.Fatalf("case %d: exit %d, last %q, ran %v; want non-zero, %q, %v", i, code, last(out), ran, want, order[:n+1])
			}
		})
	}
}

// Without a cusoon2 checkout, a PR that needs test-kogo fails before
// any check runs; one changing only .md files does not need it.
func TestNeedsCusoon2(t *testing.T) {
	r := setup(t, true, "emit/a.go")
	code, out, ran := r.check(t, "CUSOON2=")
	if code == 0 || !strings.HasPrefix(last(out), "merge-check: fail: test-kogo: set CUSOON2") || len(ran) != 0 {
		t.Fatalf("exit %d, last %q, ran %v", code, last(out), ran)
	}
	r = setup(t, true, "doc/a.md")
	if code, out, _ := r.check(t, "CUSOON2="); code != 0 || last(out) != "merge-check: pass" {
		t.Fatalf("md only without CUSOON2: exit %d, last %q", code, last(out))
	}
}

// On main's own commit both the diff and leaks start at its first parent;
// a branch with nothing ahead is refused by leaks, at the same commit too.
func TestMainLine(t *testing.T) {
	for _, c := range []struct {
		name string
		at   []string // the checkout after the merge
		main bool
	}{
		{"the poller's, detached", []string{"--detach", "main"}, true},
		{"main", []string{"main"}, true},
		{"main has moved on", []string{"--detach", "main~1"}, true},
		{"a branch at main's commit", []string{"-b", "empty", "main"}, false},
		{"a branch's commit, merged", []string{"--detach", "pr"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := setup(t, true, "emit/a.go", ".gitleaks.toml")
			r.git(t, "checkout", "-q", "main")
			r.git(t, "merge", "-q", "--no-ff", "-m", "merge", "pr")
			if c.at[len(c.at)-1] == "main~1" {
				r.git(t, "commit", "-qm", "next", "--allow-empty")
			}
			r.git(t, "update-ref", "refs/remotes/origin/main", "main")
			r.git(t, append([]string{"checkout", "-q"}, c.at...)...)
			want := []string{"testdb", "gotest", "leaks"}
			if c.main {
				want = []string{"testdb", "gotest", "x", "leaks", "kotlin", "test-kogo@" + r.tree}
			}
			if code, out, ran := r.check(t); code != 0 || !same(ran, want) {
				t.Fatalf("exit %d, last %q, ran %v; want 0, %v", code, last(out), ran, want)
			}
			// A gitleaks that counts the commits and messages it is given,
			// and says when its configuration is the merge's own.
			write(t, filepath.Join(r.stub, "gitleaks"), `#!/usr/bin/env bash
grep -q changed "$5" && echo "the merge's configuration"
case $1 in
git) echo "commits $(git rev-list --count "$(grep -o '[^ ]*\.\.HEAD' <<<"$*")")" ;;
stdin) echo "messages $(grep -c .)" ;;
esac
`, 0o755)
			cmd := exec.Command(filepath.Join(r.tree, "mise-tasks", "leaks"))
			cmd.Env = r.env
			out, err := cmd.CombinedOutput()
			if c.main && (err != nil || string(out) != "commits 2\nmessages 2\n") || !c.main && (err == nil || !strings.Contains(string(out), "leaks: no commits in origin/main..HEAD")) {
				t.Fatalf("leaks: %v, %q", err, out)
			}
		})
	}
}
