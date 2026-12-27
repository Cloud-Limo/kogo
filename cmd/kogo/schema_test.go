package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Cloud-Limo/kogo/check"
	"github.com/Cloud-Limo/kogo/schema"
)

// schemaOf runs kogo schema for package app.schema into file, and
// gives its text and what it said on stderr.
func schemaOf(t *testing.T, file string) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"schema", "app", file}, &stdout, &stderr); code != 0 || stdout.Len() > 0 {
		t.Fatalf("exit %d, %s%s", code, &stdout, &stderr)
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(text), stderr.String()
}

// kogo schema over the test schema writes a file that kogo check
// passes with a select * read into each class, and a run again
// writes the same bytes. It says on stderr, exiting 0, the one table
// and the two domains it leaves out, and why; the other domains are
// aliases, which a select * reads through.
func TestSchemaReads(t *testing.T) {
	testDB(t)
	file := filepath.Join(t.TempDir(), "schema.kg")
	text, said := schemaOf(t, file)
	for range 5 { // a map's order, read in a run, differs often enough to show
		if again, _ := schemaOf(t, file); again != text {
			t.Fatalf("a run again wrote\n%s\nthe first\n%s", again, text)
		}
	}
	want := ""
	for _, left := range []string{
		"The domain Rate is left out: its name is not snake_case, so no alias is named for it.",
		"The domain d_amount is left out: its base is the composite type amount, whose class is the author's to write.",
		"The domain d_tags is left out: its base is the array List<String>, which no alias is written for.",
		"The table quote is left out: its column total has the composite type amount, whose class is the author's to write.",
	} {
		line := 1 + strings.Count(text[:strings.Index(text, "// "+left)], "\n")
		want += fmt.Sprintf(`{"file":%q,"line":%d,"column":1,"code":"left-out","message":%q}`+"\n", file, line, left)
	}
	if said != want {
		t.Fatalf("said\n%s\nwant\n%s", said, want)
	}
	if !strings.HasPrefix(schema.Header, check.SchemaHeader) {
		t.Fatalf("kogo check knows a written file by %q, and kogo schema begins one with %q", check.SchemaHeader, schema.Header)
	}
	classes := regexp.MustCompile(`(?m)^data class (\w+)\(`).FindAllStringSubmatch(text, -1)
	if len(classes) < 20 {
		t.Fatalf("%d classes\n%s", len(classes), text)
	}
	reads := "package app.reads\n\n"
	for _, c := range classes {
		reads += fmt.Sprintf("import app.schema.%s\n", c[1])
	}
	for _, c := range classes {
		reads += fmt.Sprintf("\nfun read%s(tx: Tx): List<%s> = tx.query<%s>(sql\"select * from %s\")\n", c[1], c[1], c[1], check.Snake(c[1]))
	}
	if code, out := kogo(t, map[string]string{"schema.kg": text, "reads.kg": reads}); code != 0 || out != "" {
		t.Fatalf("exit %d, want 0\n%s\n%s", code, out, reads)
	}
}

// An operation whose input or answer reaches a data class of a file
// kogo schema wrote is refused, wire-row, by the file's header alone;
// one that reaches its enum is not.
func TestSchemaRowOffTheWire(t *testing.T) {
	text := schema.Header + `
package app.schema

enum class InvoiceStatus { draft, sent, paid }

data class Invoice(val number: String, val status: InvoiceStatus)

// An author's own, below the header.
data class Edited(val n: Int)
`
	ops := func(input, answer string) string {
		return `package app.ops

import app.schema.Invoice
import app.schema.InvoiceStatus
import app.schema.Edited
import kogo.rpc.Request

api ops unchecked { op ungated }

data class Page(val invoices: List<Invoice?>)

data class Env(val n: Int)

fun op(db: Db, env: Env, request: Request, input: ` + input + `): Either<String, ` + answer + `> = either { raise("no") }
`
	}
	for _, c := range []struct{ input, answer, want string }{
		{"Unit", "Invoice", `op's answer is an Invoice, the whole row of table invoice`},
		{"Edited", "Unit", `op's input is an Edited, the whole row of table edited`},
		{"Unit", "Page", `op's answer holds Page.invoices: Invoice?, the whole row of table invoice`},
		{"InvoiceStatus", "List<InvoiceStatus>", ""},
	} {
		code, out := kogo(t, map[string]string{"schema.kg": text, "ops.kg": ops(c.input, c.answer)})
		if c.want == "" && (code != 0 || out != "") {
			t.Errorf("%s -> %s: exit %d, want 0\n%s", c.input, c.answer, code, out)
		}
		if c.want != "" && (code != 1 || !strings.Contains(out, `"code":"wire-row"`) || !strings.Contains(out, c.want) || strings.Count(out, "\n") != 1) {
			t.Errorf("%s -> %s: exit %d, want 1 and one wire-row saying %q\n%s", c.input, c.answer, code, c.want, out)
		}
	}
	// The same file without its header is an author's own.
	if code, out := kogo(t, map[string]string{"schema.kg": strings.TrimPrefix(text, schema.Header), "ops.kg": ops("Edited", "Invoice")}); code != 0 || out != "" {
		t.Errorf("without the header: exit %d, want 0\n%s", code, out)
	}
}

// kogo schema does not write over a file it did not write.
func TestSchemaKeepsAHandWrittenFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "schema.kg")
	os.WriteFile(file, []byte("package app.schema\n"), 0o644)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"schema", "app", file}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), `"code":"not-written"`) {
		t.Fatalf("exit %d, %s%s", code, &stdout, &stderr)
	}
}
