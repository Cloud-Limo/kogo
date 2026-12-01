package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReview runs the tests of the desk's counter (DEV-1427;
// research): kinds of test that cusoon2's Kotlin has and the desk's
// fifteen did not meet, written in the shape under review and run on
// the sketch's savepoints (doc/research/dev-1427-call-review.md).
func TestReview(t *testing.T) {
	testDB(t)
	dir, err := os.MkdirTemp(".", "emitted")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	read := func(name string) string {
		text, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	main := strings.ReplaceAll(read("work/main.go"), "ROOT", "github.com/Cloud-Limo/kogo/cmd/kogo/"+filepath.Base(dir))
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	files := examples(t, "34_work.kg")
	for _, name := range []string{"calls/desk.kg", "calls/desk_test.kg", "review/counter.kg", "review/counter_test.kg"} {
		files[filepath.Base(name)] = read(name)
	}
	if code, out := kogo(t, files, dir, dir); code != 0 || out != "" {
		t.Errorf("exit %d, want 0 and no output\n%s", code, out)
	}
	files["wrong_test.kg"] = read("review/wrong_test.kg")
	code, out := kogo(t, files, dir, dir)
	want := read("review/wrong.txt")
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
}
