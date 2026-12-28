// Package mergecheck tests mise-tasks/merge-check, the poller's check
// before a merge and on main after it (DEV-1855, DEV-2355): which checks run side by side, the conditions
// that skip a check, and what it prints of those that fail. A stub mise
// stands in for every check, so none of them runs here.
package mergecheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// stub is mise as merge-check calls it: it logs the check and its
// KOGO, fails the checks $FAIL names, $SLOW after the others, kills the part of
// merge-check that runs $KILL, and prints the check's passing end, or what $STUB/<check>.out holds. Every check
// but go test first waits until all those $MEET names have started, and
// testdb logs only then.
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
log() { echo "$n${KOGO:+ KOGO=$KOGO}" >> "$STUB/log"; }
[ $n = testdb ] || log
[ $n = gotest ] || for other in $MEET; do
    for ((i = 0; i < 500; i++)); do grep -q "^$other" "$STUB/log" && continue 2; sleep 0.02; done
    echo "$n ran without $other"; exit 98
done
[ $n = testdb ] && log
[ "$SLOW" = $n ] && sleep 0.5
[[ " $FAIL " == *" $n "* ]] && { echo "$n failed"; sleep 0.05; echo "$n failed, line 2" >&2; exit 3; }
[ "$KILL" = $n ] && kill -9 $PPID
[ -f "$STUB/$n.out" ] && { cat "$STUB/$n.out"; exit 0; }
case $n in
leaks) printf 'no leaks found\nno leaks found\nno leaks found\n' ;;
kotlin) printf '412 cases of 97 names, 0 differ\ndeviations: kotlinc refuses all 31\nrefused: kotlinc and kogo check refuse all 12\n' ;;
test-kogo) echo "test-kogo: 2120 tests, emit, wall, builds pass" ;;
esac
`

// order is the checks in the script's order.
var order = []string{"testdb", "gotest", "x", "leaks", "kotlin", "test-kogo"}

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
		"STUB="+r.stub, "CUSOON2="+cusoon2, "KOGO=", "FAIL=", "MEET=", "SLOW=", "KILL=",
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
// output and the checks the stub saw: go test in its place if testdb
// was before it, and the others, whose order is chance, in the script's.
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
	place := func(s string) int { return slices.Index(order, strings.Split(s, "@")[0]) }
	if slices.Index(ran, "testdb") < slices.Index(ran, "gotest") {
		slices.SortFunc(ran, func(a, b string) int { return place(a) - place(b) })
	}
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

// Every check but go test runs at once: each waits here for the others.
func TestSideBySide(t *testing.T) {
	r := setup(t, true, "emit/a.go")
	want := append(slices.Clone(order[:5]), "test-kogo@"+r.tree)
	if code, out, ran := r.check(t, "MEET=x leaks kotlin test-kogo"); code != 0 || !same(ran, want) {
		t.Fatalf("exit %d, last %q, ran %v; want 0, %v", code, last(out), ran, want)
	}
}

// A check fails by its exit or by how its output ends. The others still
// run, but go test after a failed testdb; the output of each that failed
// is printed whole and no other's, and the last line names the first of
// them in the script's order, whichever ended first.
func TestFailures(t *testing.T) {
	kotlin := "deviations: kotlinc refuses all 31\nrefused: kotlinc and kogo check refuse all 12\n"
	for _, c := range []struct{ stub, name, out, why string }{
		{"testdb", "mise run testdb", "", "exit 3"},
		{"gotest", "go test", "", "exit 3"},
		{"x", "mise run x", "", "exit 3"},
		{"leaks", "mise run leaks", "", "exit 3"},
		{"kotlin", "mise run kotlin", "", "exit 3"},
		{"test-kogo", "test-kogo", "", "exit 3"},
		{"leaks kotlin test-kogo", "mise run leaks", "", "exit 3"},
		{"leaks", "mise run leaks", "no leaks found\nno leaks found\n", "did not end `no leaks found` three times"},
		{"kotlin", "mise run kotlin", "0 cases of 97 names, 0 differ\n" + kotlin, "`0 cases of 97 names, 0 differ`: no case ran"},
		{"kotlin", "mise run kotlin", "412 cases of 97 names, 2 differ\n" + kotlin, "ends `412 cases of 97 names, 2 differ`"},
		{"kotlin", "mise run kotlin", "deviations: kotlinc refuses all 31\n", "stopped before its last lines"},
		{"kotlin", "mise run kotlin", "412 cases of 97 names, 0 differ\n\n" + kotlin, "ends ``"},
		{"test-kogo", "test-kogo", "test-kogo: 3 fail\n", "ends `test-kogo: 3 fail`"},
	} {
		t.Run(c.stub+"/"+c.why, func(t *testing.T) {
			r := setup(t, true, "emit/a.go")
			failed := strings.Fields(c.stub)
			env := []string{"FAIL=" + c.stub, "SLOW=" + failed[0]}
			if c.out != "" {
				write(t, filepath.Join(r.stub, c.stub+".out"), c.out, 0o644)
				env = []string{"SLOW=test-kogo"}
			}
			code, out, ran := r.check(t, env...)
			want := "merge-check: fail: " + c.name + ": " + c.why
			checks := 6
			if c.stub == "testdb" {
				checks = 5
			}
			if code == 0 || last(out) != want || len(ran) != checks {
				t.Fatalf("exit %d, last %q, ran %v; want non-zero, %q, %d checks", code, last(out), ran, want, checks)
			}
			for _, n := range failed {
				text := c.out
				if text == "" {
					text = n + " failed\n" + n + " failed, line 2\n"
				}
				if strings.Count(out, text) != 1 {
					t.Errorf("the output of %s is not there once and whole", n)
				}
			}
			if strings.Count(out, "\n=== ") != len(failed) || strings.Contains(out, "merge-check: pass") {
				t.Errorf("want the output of %v and no other's, and no pass", failed)
			}
			if _, printed, _ := strings.Cut(out, "\n=== "); strings.Contains(printed, ": ended in ") {
				t.Error("a check ended after the first output was printed")
			}
		})
	}
}

// A part that is killed, and so says nothing, is no pass.
func TestKilled(t *testing.T) {
	r := setup(t, true, "emit/a.go")
	if code, out, _ := r.check(t, "KILL=leaks"); code == 0 || last(out) != "merge-check: fail: leaks: killed" {
		t.Fatalf("exit %d, last %q", code, last(out))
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
// There every check runs, though the merge changed only .md files.
func TestMainLine(t *testing.T) {
	code := []string{"emit/a.go", ".gitleaks.toml"}
	for _, c := range []struct {
		name  string
		at    []string // the checkout after the merge
		main  bool
		paths []string // what the merge changed
	}{
		{"the poller's, detached", []string{"--detach", "main"}, true, code},
		{"main", []string{"main"}, true, code},
		{"main has moved on", []string{"--detach", "main~1"}, true, code},
		{"words alone", []string{"--detach", "main"}, true, []string{"doc/a.md"}},
		{"a branch at main's commit", []string{"-b", "empty", "main"}, false, code},
		{"a branch's commit, merged", []string{"--detach", "pr"}, false, code},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := setup(t, true, c.paths...)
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
