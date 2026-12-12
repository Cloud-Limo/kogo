package prelude

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/Cloud-Limo/kogo/prelude/kogo/http"
	"github.com/Cloud-Limo/kogo/prelude/kogo/mail"
	"github.com/Cloud-Limo/kogo/prelude/kogo/rpc"
	ktest "github.com/Cloud-Limo/kogo/prelude/kogo/test"
	"github.com/Cloud-Limo/kogo/prelude/kogo/work"
	"github.com/Cloud-Limo/kogo/syntax"
)

// Each data class the prelude declares and Go writes by hand is the
// struct the emitter would write (decisions.md, DEV-988): its name
// tag, then each property's field and tag in order, so that a property
// dropped, renamed or moved on one side alone fails here, and its text
// stays Kotlin's. A nested class is found by its Go name, Outer_Name:
// HttpFailure, SmtpFailure and Called each have a Refused, beside kogo.rpc's own.
func TestHandWritten(t *testing.T) {
	goes := map[string]reflect.Type{}
	for _, v := range []any{mail.Address{}, mail.Attachment{}, mail.Mail{},
		mail.SmtpFailure_NotSent{}, mail.SmtpFailure_Unknown{}, mail.SmtpFailure_Refused{}, rpc.Cookie{}, rpc.Reply[int]{}, rpc.Refused{},
		http.HttpFailure_NotSent{}, http.HttpFailure_Unknown{}, http.HttpFailure_Refused{}, http.HttpFailure_Unreadable{},
		ktest.Called_Ok[int]{}, ktest.Called_Refused{}, ktest.Called_Forbidden{},
		work.Act_Success[int]{}, work.Act_More[int]{}, work.Act_Declined{}, work.Act_NotMade{}, work.Act_NotYet{}, work.Act_Unknown{},
		work.Failure_Declined{}, work.Failure_NotMade{}, work.Failure_Exhausted{}, work.Failure_Unrecorded{}, work.Alert{}, work.Served{}} {
		name, _, _ := strings.Cut(reflect.TypeOf(v).Name(), "[") // Reply[int] is Reply
		if tag := reflect.TypeOf(v).Field(0).Tag.Get("kogo"); name != tag && !strings.HasSuffix(name, "_"+tag) {
			t.Errorf("%s is tagged %s", name, tag)
		}
		goes[name] = reflect.TypeOf(v)
	}
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	// A nested class's Go is its outer's name, "_", then its own, as
	// HttpFailure_NotSent and SmtpFailure_NotSent.
	var walk func(outer string, decls []syntax.Decl)
	walk = func(outer string, decls []syntax.Decl) {
		for _, d := range decls {
			c, ok := d.(*syntax.ClassDecl)
			if !ok {
				continue
			}
			name := outer + c.Name
			walk(name+"_", c.Body)
			if c.Kind != "data class" {
				continue
			}
			g, ok := goes[name]
			if !ok {
				t.Errorf("data class %s has no Go here", name)
				continue
			}
			delete(goes, name)
			if tag := g.Field(0).Tag.Get("kogo"); tag != c.Name {
				t.Errorf("%s: Go's name tag is %q, the prelude's name %q", name, tag, c.Name)
			}
			var want, got []string
			for _, p := range c.Params {
				want = append(want, fmt.Sprintf("%c%s %s", unicode.ToUpper(rune(p.Name[0])), p.Name[1:], p.Name))
			}
			for i := 1; i < g.NumField(); i++ {
				got = append(got, g.Field(i).Name+" "+g.Field(i).Tag.Get("kogo"))
			}
			if strings.Join(got, ", ") != strings.Join(want, ", ") {
				t.Errorf("%s: Go has %v, the prelude %v", c.Name, got, want)
			}
		}
	}
	for _, f := range files {
		walk("", f.Decls)
	}
	for name := range goes {
		t.Errorf("%s is in no prelude file", name)
	}
}

// README.md lists every package, a line for each file: a file with no
// line, a line with no file, a file with two lines, a line whose package
// is not the one its file declares, and any other line with a | that is
// not a `package` and `file` row each fail here.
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
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		file := strings.TrimPrefix(f.Name, "prelude/")
		pkg, ok := listed[file]
		switch {
		case !ok:
			t.Errorf("package %s, file %s, has no line in README.md", f.Package.Name, file)
		case pkg != f.Package.Name:
			t.Errorf("README.md lists %s as package %s; the file declares %s", file, pkg, f.Package.Name)
		}
		delete(listed, file)
	}
	for file, pkg := range listed {
		t.Errorf("README.md lists package %s as %s, and there is no such file", pkg, file)
	}
}
