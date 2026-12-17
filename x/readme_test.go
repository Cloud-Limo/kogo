// Package x holds kogox's packages, each in a directory of its own;
// this one is only README.md's test.
package x

import (
	"os"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/x/internal/kgtest"
)

// README.md lists each package's file once, with the package the file
// declares, and no file that is not there: as the prelude's README.md
// is held to its files.
func TestReadme(t *testing.T) {
	text, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]string{} // file to package, as the table says
	for i, line := range strings.Split(string(text), "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if !strings.Contains(line, "|") || strings.Trim(line, "|- ") == "" || strings.TrimSpace(cells[0]) == "Package" {
			continue // not a row, or the table's header
		}
		if len(cells) < 2 || !strings.HasPrefix(strings.TrimSpace(cells[0]), "`") || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") {
			t.Errorf("README.md line %d is a row with no `package` and `file`", i+1)
			continue
		}
		pkg := strings.Trim(strings.TrimSpace(cells[0]), "`")
		file := strings.Trim(strings.TrimSpace(cells[1]), "`")
		if _, ok := listed[file]; ok {
			t.Errorf("README.md lists %s twice", file)
		}
		listed[file] = pkg
	}
	for _, x := range kgtest.Files(t) {
		f := x.File
		pkg, ok := listed[f.Name]
		switch {
		case !ok:
			t.Errorf("package %s, file %s, has no line in README.md", f.Package.Name, f.Name)
		case pkg != f.Package.Name:
			t.Errorf("README.md lists %s as package %s; the file declares %s", f.Name, pkg, f.Package.Name)
		}
		delete(listed, f.Name)
	}
	for file, pkg := range listed {
		t.Errorf("README.md lists package %s as %s, and there is no such file", pkg, file)
	}
}
