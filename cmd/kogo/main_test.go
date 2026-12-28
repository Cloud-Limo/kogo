package main

import (
	"archive/zip"
	"bytes"
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5"
)

// kogo runs kogo check over a directory holding the files given, by
// name and text, or with an out directory kogo emit.
func kogo(t *testing.T, files map[string]string, out ...string) (code int, stdout string) {
	t.Helper()
	return kogoExt(t, "", files, out...)
}

// kogoExt runs kogo as kogo does, with ext the directory of an
// application's binding files when it is not "".
func kogoExt(t *testing.T, ext string, files map[string]string, out ...string) (code int, stdout string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"check", dir}
	if len(out) == 1 {
		args = []string{"emit", dir, out[0]}
	} else if len(out) >= 2 { // out, the test main and the test files named
		args = append([]string{"test", dir}, out...)
	}
	if ext != "" {
		args = append([]string{args[0], "-ext", ext}, args[1:]...)
	}
	var stdoutText, fatal bytes.Buffer
	code = run(args, &stdoutText, &fatal)
	if fatal.Len() > 0 {
		t.Fatalf("stderr: %s", &fatal)
	}
	return code, strings.ReplaceAll(stdoutText.String(), dir+string(filepath.Separator), "")
}

// testURL is the database the tests check sql literals against.
func testURL() string {
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	return url
}

// TestMain names the test database for the whole run, so that a test
// that builds and runs emitted Go may run beside the others: t.Setenv
// panics in a parallel test. A test that names another database still
// does so with t.Setenv, and stays serial.
func TestMain(m *testing.M) {
	os.Setenv("DATABASE_URL", testURL())
	os.Exit(m.Run())
}

// testDB names the database the tests check sql literals against.
func testDB(t *testing.T) {
	t.Setenv("DATABASE_URL", testURL())
}

// examples gives the examples whose names match the patterns.
func examples(t *testing.T, patterns ...string) map[string]string {
	files := map[string]string{}
	for _, pattern := range patterns {
		names, _ := filepath.Glob("../../examples/" + pattern)
		for _, name := range names {
			src, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			files[filepath.Base(name)] = string(src)
		}
	}
	return files
}

// kogo check passes every example, with the two files that hold what
// 01 refers to, as one program against the real prelude and, through
// the SQL pass, the test database.
func TestExamples(t *testing.T) {
	testDB(t)
	files := examples(t, "*.kg")
	if len(files) != 39 {
		t.Fatalf("%d examples, want 39", len(files))
	}
	if code, out := kogoExt(t, "../../examples/geometry", files); code != 0 || out != "" {
		t.Errorf("exit %d, want 0\n%s", code, out)
	}
}

// Each example the README prints is a kotlin block there, whole or
// after its package line, so the page shows Kogo TestExamples checks.
func TestReadmeExamples(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	var blocks []string
	for _, part := range strings.Split(string(readme), "```kotlin\n")[1:] {
		block, _, _ := strings.Cut(part, "```")
		blocks = append(blocks, block)
	}
	files := examples(t, "36_hello.kg", "37_order.kg", "38_checkin.kg")
	if len(files) != 3 {
		t.Fatalf("%d of the README's examples, want 3", len(files))
	}
	for name, text := range files {
		var wants []string
		if pkg, rest, ok := strings.Cut(text, "\n\n"); ok && strings.HasPrefix(pkg, "package ") && !strings.Contains(pkg, "\n") {
			wants = append(wants, rest)
		}
		wants = append(wants, text)
		// The block most alike at its start and end, and where it parts.
		matched, best, at, want, got := false, -1, 0, "", ""
		for _, block := range blocks {
			for _, w := range wants {
				bl, wl := strings.Split(block, "\n"), strings.Split(w, "\n")
				i := 0
				for i < len(bl) && i < len(wl) && bl[i] == wl[i] {
					i++
				}
				j := 0
				for i+j < len(bl) && i+j < len(wl) && bl[len(bl)-1-j] == wl[len(wl)-1-j] {
					j++
				}
				if i == len(bl) && i == len(wl) {
					matched = true
				} else if i+j > best {
					best = i + j
					at, want, got = i+1+len(strings.Split(text, "\n"))-len(wl), lineOr(wl, i), lineOr(bl, i)
				}
			}
		}
		if !matched {
			t.Errorf("%s: no README block matches it; at its line %d it has %q, the nearest block %q", name, at, want, got)
		}
	}
}

// lineOr gives lines[i], or "(end)" past the last.
func lineOr(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(end)"
}

// The Go that kogo emit writes for the examples is built with
// testdata/driver.go and run, 10 to 19, 21 and 22 against the test
// database, 22, 24, 25, 27 and 28 served over HTTP, 29 calling a local
// server, 30 keeping a message's bytes, 33 calling an application's Go: each result was worked out by hand
// from the Kogo and the rows the driver begins with.
func TestEmittedGoRuns(t *testing.T) {
	t.Parallel()
	// Inside the module, which holds the rt and the prelude it imports.
	dir, err := os.MkdirTemp(".", "emitted")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	files := examples(t, "*.kg")
	if code, out := kogoExt(t, "../../examples/geometry", files, dir); code != 0 || out != "" {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	driver, err := os.ReadFile("testdata/driver.go")
	if err != nil {
		t.Fatal(err)
	}
	driver = bytes.ReplaceAll(driver, []byte("ROOT"), []byte("github.com/Cloud-Limo/kogo/cmd/kogo/"+filepath.Base(dir)))
	os.Mkdir(filepath.Join(dir, "cmd"), 0o755) // inside the directory written to, so that it may name a fun
	if err := os.WriteFile(filepath.Join(dir, "cmd", "main.go"), driver, 0o644); err != nil {
		t.Fatal(err)
	}
	// Built apart from the run: what go says about the build, such as
	// the modules it downloads, is not the program's output.
	prog := filepath.Join(dir, "prog")
	if out, err := exec.Command("go", "build", "-o", prog, "./"+dir+"/cmd").CombinedOutput(); err != nil {
		t.Fatalf("the emitted Go does not build: %v\n%s", err, out)
	}
	out, err := exec.Command(prog).CombinedOutput()
	want := `worth by card: 10237
worth: 10500
worth with no price: null
share: 8189
pay of a share: 8189
pay when fixed: 5000
pay of nothing: null
booking's pay: 8189
booking's pay with no card: 8400
booking's pay with no share: null
discounted: 9750
stack: DiscountStack(discounts=[Discount(description=Card, amount=-375, struck=false)], total=14625)
stack of nothing off: DiscountStack(discounts=[], total=10000)
abn: true
abn off by one: false
abn of letters: false
formatted: 51 824 753 556
too short to format: 123
ok: ok 7
refused: refused: late
issued can pay: true
paid can pay: false
nobody: nobody
ann: Ann on 0400 111 222
blank mobile: Bob
no mobile: Cy
mobile: 0400
mobile of none panics: person Cy has no mobile
signup: Welcome, ann@example.com.
signup with a bad email: ann is not an email address.
signup too young: You must be 18.
signup with both: ann is not an email address.
checked email: Either.Right(a@b)
load: Either.Right(one)
load of a missing item: Either.Left(Missing)
title of a missing item: Either.Left(No item 2.)
title with missing items after: Either.Left(No items after 1.)
card: FlatCard(label=flat, cents=500)
fee: 500
label: flat
first free: 3
none free: null
slug: acme-3
fees: wait 900, tolls waived, airport waived, total 900
today in Sydney: 2026-11-16
today in New York: 2026-11-15
pickup: 21 November 2026 - 12:05 pm, Saturday, Nov 21
suppliers: [SupplierRow(id=00000000-0000-0000-0000-000000000002, legalName=Bolt Couriers, driverSharePercent=40)]
abn of acme: Abn(abn=51824753556)
abn of bolt: Abn(abn=null)
abn of nobody: null
known abn of bolt: null
id of acme: 00000000-0000-0000-0000-000000000001
id of no slug: null
legal name: Bolt Couriers
ann administers acme: true
nobody administers acme: false
business: Business(id=00000000-0000-0000-0000-000000000001, slug=acme, legalName=Acme Pty Ltd, createdAt=2026-01-02T03:04:05Z, abn=51824753556, abnCheckedAt=null, payid=null, payidName=null)
business of no slug: null
administered: [Administered(id=00000000-0000-0000-0000-000000000001, legalName=Acme Pty Ltd, storefront=Storefront(id=00000000-0000-0000-0000-000000000004, slug=acme-store)), Administered(id=00000000-0000-0000-0000-000000000002, legalName=Bolt Couriers, storefront=null)]
drivers: [LinkedDriver(name=Ann, email=ann@example.com, active=true)]
inactive drivers: []
invoice: Invoice(id=00000000-0000-0000-0000-000000000005, number=INV-1, totalCents=1000)
invoice for update: Invoice(id=00000000-0000-0000-0000-000000000006, number=INV-2, totalCents=null)
no invoice: null
paid invoices: 1
business by id: Business(id=00000000-0000-0000-0000-000000000001, legalName=Acme Pty Ltd)
held: Acme Pty Ltd
hold of nobody: null
locked: 1
legal name of nobody panics: querySingle read no row, and reads exactly one: select "legal_name" from (select legal_name from business where id = $1
) _
fees of a missing invoice panics: The eligible fees changed before they were recorded
fees, the first rolled back: kotlin.Unit
invite's kind: outside
invite's share: null
accept with no share: Either.Left(NoShare)
invite again: 25
the same invite: true
accept: Either.Right(kotlin.Unit)
accept again: Either.Left(NoInvite)
suppliers after: [SupplierRow(id=00000000-0000-0000-0000-000000000002, legalName=Bolt Couriers, driverSharePercent=25)]
invoices: 200 {"type":"ok","value":[{"number":"INV-1","status":"paid","totalCents":1000},{"number":"INV-2","status":"sent","totalCents":null}]}
level=INFO msg="Setting invoice INV-2 to paid." request=ID operation=setStatus by=application
paid with no total: 200 {"type":"refused","message":"Invoice INV-2 has no total, so it cannot be paid.","field":null}
invoices after the refusal: 200 {"type":"ok","value":[{"number":"INV-1","status":"paid","totalCents":1000},{"number":"INV-2","status":"sent","totalCents":null}]}
level=INFO msg="Setting invoice INV-2 to draft." request=ID operation=setStatus by=application
back to a draft: 200 {"type":"ok","value":{"number":"INV-2","status":"draft","totalCents":null}}
no status: 400 setStatus: input.status is missing
not a status: 400 setStatus: input.status is not one of draft, sent, paid
no such operation: 404
look up: 200 {"type":"ok","value":{"number":"INV-1","status":"paid","totalCents":1000}}
look up again: 200 {"type":"ok","value":{"number":"INV-1","status":"paid","totalCents":1000}}
look up a missing invoice: 200 {"type":"refused","message":"There is no invoice INV-9.","field":null}
look up another missing invoice: 200 {"type":"refused","message":"There is no invoice INV-8.","field":null}
look up after two misses: 200 {"type":"refused","message":"Too many looks. Try again later.","field":null}
a pickup on a leap day: 200 {"type":"ok","value":{"day":"2028-03-01","at":"00:30"}}
a pickup with seconds: 200 {"type":"ok","value":{"day":"2026-11-28","at":"12:00:45.500"}}
29 February of a year with none: 400 pickup: input.day is not a LocalDate, a day written YYYY-MM-DD
30 February: 400 pickup: input.day is not a LocalDate, a day written YYYY-MM-DD
a month of one digit: 400 pickup: input.day is not a LocalDate, a day written YYYY-MM-DD
24:00: 400 pickup: input.at is not a LocalTime, written HH:mm, HH:mm:ss or HH:mm:ss.SSS
minute 60: 400 pickup: input.at is not a LocalTime, written HH:mm, HH:mm:ss or HH:mm:ss.SSS
a date as a number: 400 pickup: input.day is not a string
no time: 400 pickup: input.at is null
a photo: 200 {"type":"ok","value":"//7/"}
a photo of one byte: 200 {"type":"ok","value":""}
no photo: 200 {"type":"refused","message":"Take a photo of the invoice.","field":null}
a photo a byte too big: 200 {"type":"refused","message":"That photo is 5 bytes, and 4 is the most.","field":null}
a photo that is not base64: 400 crop: input.photo is not base64, padded and on one line
refused by the check: 403 Open the desk's page first.
the check before the name: 403 Open the desk's page first.
refused by a shared gate: 200 {"type":"refused","message":"This address may not use the desk.","field":null}
ungated, after the check: 200 {"type":"ok","value":2}
unpaid: 200 {"type":"ok","value":["INV-1","INV-2"]}
refused by the work's step: 200 {"type":"refused","message":"Invoice INV-2 cannot be changed.","field":null}
refused by the work: 200 {"type":"refused","message":"There is no invoice INV-9.","field":null}
refused by work that is an action: 200 {"type":"refused","message":"No printer is set up.","field":null}
sent: 200 {"type":"ok","value":{"number":"INV-1","printer":"front"}}
mark paid: 200 {"type":"ok","value":1000}
mark paid again: 200 {"type":"refused","message":"Invoice INV-1 cannot be changed.","field":null}
status: 200 {"type":"ok","value":"paid"}
with 0 transactions open, front: a test page for 192.0.2.1
work that is an action: 200 {"type":"ok","value":"front"}
sign in: 200 ["session=<token>; Path=/; Max-Age=3600; HttpOnly; Secure; SameSite=Lax"] {"type":"ok","value":{"text":"Hello, Ann."}}
sign in as Zoë: 200 ["session=<token>; Path=/; Max-Age=3600; HttpOnly; Secure; SameSite=Lax"] {"type":"ok","value":{"text":"Hello, Zoë."}}
sign in refused: 200 [] {"type":"refused","message":"Say who you are.","field":null}
sign out: 200 ["session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax"] {"type":"ok","value":{}}
sign out refused: 200 [] {"type":"refused","message":"You are not signed in.","field":null}
no browser: 200 {"type":"ok","value":"nobody"}
a shop's page: 200 {"type":"ok","value":"nobody"}
a shop's page, typed in: 200 {"type":"ok","value":"nobody"}
an extra origin: 200 {"type":"ok","value":"nobody"}
an old browser on a shop's page: 200 {"type":"ok","value":"nobody"}
another of the site's hosts: 403 Invalid origin
another site: 403 Invalid origin
same-origin, from an origin not ours: 403 Invalid origin
an origin not ours: 403 Invalid origin
a prefix of ours: 403 Invalid origin
a host that only begins with ours: 403 Invalid origin
another shop's page: 403 Invalid origin
null: 403 Invalid origin
null, same-origin: 403 Invalid origin
null, none: 403 Invalid origin
no Host, its Origin the scheme alone: 403 Invalid origin
a session with its token: 200 {"type":"ok","value":"session 00000000-0000-0000-0000-00000000000a"}
a session with no token: 403 Invalid CSRF token
a session with another's token: 403 Invalid CSRF token
no browser, with a session and no token: 403 Invalid CSRF token
the Origin before the token: 403 Invalid origin
an expired session with no token: 403 Invalid CSRF token
an expired session with its token: 200 {"type":"ok","value":"nobody"}
a cookie that is no UUID: 200 {"type":"ok","value":"nobody"}
a cookie of no session: 200 {"type":"ok","value":"nobody"}
sign out: 200 {"type":"ok","value":{}}
an ended session with no token: 200 {"type":"ok","value":"nobody"}
the depot is sent: GET /v1/stock?item=bolt [Bearer of main ] 
stock: Either.Right(Stock(item=bolt, count=9007199254740993))
the depot is sent: POST /v1/items/nut%2F5%3F/reservations? [Bearer of main acme] {"count":2,"for":{"name":"Ann","gift":true},"notes":["fragile","this way up"]}
reserved: Either.Right(r-1)
the depot is sent: POST /v1/items/anvil/reservations? [Bearer of main acme] {"count":1,"for":{"name":"Ann","gift":true},"notes":["fragile","this way up"]}
sold out: Either.Left(refused 409: sold out)
the depot is sent: POST /v1/items/ghost/reservations? [Bearer of main acme] {"count":1,"for":{"name":"Ann","gift":true},"notes":["fragile","this way up"]}
no id: Either.Left(unreadable: the answer has no readable reservation)
the depot is sent: GET /v1/prices?item=bolt [Bearer of main ] 
price: Either.Right(250)
the depot is sent: GET /v1/prices?item=anvil [Bearer of main ] 
level=WARN msg="kogo.http: refused in a 2xx" method=GET path=/v1/prices why=REQUEST_DENIED
price refused: Either.Left(Refused(status=REQUEST_DENIED))
nowhere: Either.Left(true)
queued: 1
read back as eml wrote it: true
  Message-ID: <receipt-7@shop.example>
  Date: Mon, 16 Nov 2026 14:30:00 +0000
  From: "Shop" <shop@shop.example>
  To: "Ann" <ann@a.example>
  Subject: Your receipt for 7
  MIME-Version: 1.0
  Content-Type: multipart/mixed; boundary="=_kogo-mixed"
  Content-Type: multipart/alternative; boundary="=_kogo-alternative"
  Content-Type: text/plain; charset=UTF-8
  Content-Type: text/html; charset=UTF-8
  Content-Type: text/plain
  Content-Disposition: attachment; filename="receipt-7.txt"
no letter: null
area of a square: 9.0
bends: left
`
	out = regexp.MustCompile(`request=[0-9a-f-]{36} `).ReplaceAll(out, []byte("request=ID ")) // each request's own
	if err != nil || string(out) != want {
		t.Errorf("%v\n got:\n%s\nwant:\n%s", err, out, want)
	}

	// 32: the binary runs a command by name, and its outcome is the
	// exit code; a panic's trace is left out here.
	for _, c := range []struct {
		args           []string
		code           int
		stdout, stderr string
	}{
		{[]string{"setTotal", "--number", "INV-2", "--totalCents", "1200", "--status", "sent", "--checkedOn", "2026-11-30", "--notify", "true"}, 0,
			"ops set INV-2 to 1200 cents, sent, checked on 2026-11-30, with a notice\n", ""},
		{[]string{"setTotal", "--notify", "false", "--totalCents", "1200", "--number", "INV-2"}, 0, "ops set INV-2 to 1200 cents, with no notice\n", ""},
		{[]string{"showTotal", "--number", "INV-1"}, 0, "INV-1: 1000 cents\n", ""},
		{[]string{"setTotal", "--number", "INV-9", "--totalCents", "5", "--notify", "false"}, 1, "", "There is no invoice INV-9.\n"},
		{[]string{"setTotal", "--number", "INV-2", "--totalCents", "-5", "--notify", "false"}, 1, "", "A total is 0 or more, and -5 is not.\n"},
		{[]string{"showTotal", "--number", "INV-9"}, 2, "", "panic: querySingle read no row"},
		{[]string{"setTotal", "--number", "INV-2", "--totalCents", "5", "--notify", "false", "--colour", "red"}, 1, "", `setTotal: --colour is not a flag of the command
setTotal's flags:
  --number
  --totalCents
  --status, or left out
  --checkedOn, or left out
  --notify
`},
		{[]string{"refund", "--number", "INV-2"}, 1, "", `"refund" is no command: name one of setTotal, showTotal` + "\n"},
	} {
		var stdout, stderr bytes.Buffer
		run := exec.Command(prog, c.args...)
		run.Stdout, run.Stderr = &stdout, &stderr
		run.Run()
		if run.ProcessState.ExitCode() != c.code || stdout.String() != c.stdout || !strings.HasPrefix(stderr.String(), c.stderr) || c.code != 2 && stderr.String() != c.stderr {
			t.Errorf("%s: exit %d, want %d\nstdout: %s\nwant: %s\nstderr: %s\nwant: %s", strings.Join(c.args, " "), run.ProcessState.ExitCode(), c.code, &stdout, c.stdout, &stderr, c.stderr)
		}
	}
}

// What the emitter does not write yet is an error like any other, and
// then nothing is written; with no go.mod above the out directory,
// kogo emit cannot say how the Go's packages import each other.
func TestEmitRefuses(t *testing.T) {
	dir, err := os.MkdirTemp(".", "emitted")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	code, out := kogo(t, map[string]string{"a.kg": "package a\n\nfun f(x: Int?): Int? = x.takeIf { true }\n"}, dir)
	want := `{"file":"a.kg","line":3,"column":24,"code":"not-yet-emitted","message":"a nullable type argument for T, which is used as T? in takeIf or a fun it calls, is not emitted yet: pass takeIf a type that is not nullable, and keep the null outside, as mapNotNull { it } or ?: does"}
`
	if written, _ := os.ReadDir(dir); code != 1 || out != want || len(written) != 0 {
		t.Errorf("exit %d, want 1, with %d files written\n got %s\nwant %s", code, len(written), out, want)
	}
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "a.kg"), []byte("package a\n"), 0o644)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"emit", src, t.TempDir()}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), `"code":"no-module"`) {
		t.Errorf("no go.mod above the out directory: exit %d, stderr %s", code, &stderr)
	}
}

// A kogo.go that emit wrote for a package the program no longer has
// stops the next emit, which writes nothing and removes nothing, also
// when the out directory is reached by a link; the user's own files in
// it, a main.go, a go.mod and a kogo.go without the header, are left
// alone.
func TestEmitRefusesStale(t *testing.T) {
	dir := emitModule(t)
	// A kogo.go of the user's, without the header, is never refused.
	os.Mkdir(filepath.Join(dir, "lib"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "lib", "kogo.go"), []byte("// Package lib is the user's, longer than kogo's header.\npackage lib\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	emit := func(pkg, out string) (int, string, string) {
		os.WriteFile(filepath.Join(src, "a.kg"), []byte("package "+pkg+"\n\nfun f(x: Int): Int = x\n"), 0o644)
		var stdout, stderr bytes.Buffer
		code := run([]string{"emit", src, out}, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	if code, out, fatal := emit("app.old", dir); code != 0 || out != "" || fatal != "" {
		t.Fatalf("first emit: exit %d, want 0\n%s%s", code, out, fatal)
	}
	if code, out, fatal := emit("app.old", dir); code != 0 || out != "" || fatal != "" {
		t.Fatalf("emit again: exit %d, want 0\n%s%s", code, out, fatal)
	}
	// An out that is a link to the directory is the directory.
	link := filepath.Join(dir, "link")
	if err := os.Symlink(".", link); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{dir, link} {
		stale := filepath.Join(out, "internal", "app", "old", "kogo.go")
		want := `{"file":"` + stale + `","line":0,"column":0,"code":"stale-output","message":"` + stale + ` was written by kogo emit for a package this program no longer has, and the Go under ` + out + ` would build it beside the new: remove it, or emit into another directory"}
`
		code, got, fatal := emit("app.new", out)
		if _, err := os.Stat(filepath.Join(dir, "internal", "app", "new")); code != 2 || got != "" || fatal != want || !os.IsNotExist(err) {
			t.Errorf("after a rename, into %s: exit %d, want 2, with app/new written: %v\n got %s%s\nwant %s", out, code, err == nil, got, fatal, want)
		}
	}
	// The refusal removed nothing.
	if err := os.Remove(filepath.Join(dir, "internal", "app", "old", "kogo.go")); err != nil {
		t.Fatal(err)
	}
	if code, out, fatal := emit("app.new", dir); code != 0 || out != "" || fatal != "" {
		t.Errorf("with the stale file removed: exit %d, want 0\n%s%s", code, out, fatal)
	}
}

// What under <out> cannot be read is the user's: kogo emit passes over
// it rather than stopping.
func TestEmitPassesUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 000")
	}
	dir := emitModule(t)
	data, hidden := filepath.Join(dir, "data"), filepath.Join(dir, "x", "kogo.go")
	os.Mkdir(filepath.Join(dir, "x"), 0o755)
	if err := os.WriteFile(hidden, []byte("// Code generated by kogo emit\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(data, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(data, 0o755)
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "a.kg"), []byte("package app\n\nfun f(x: Int): Int = x\n"), 0o644)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"emit", src, dir}, &stdout, &stderr); code != 0 || stdout.Len() > 0 || stderr.Len() > 0 {
		t.Errorf("exit %d, want 0\n%s%s", code, stdout.String(), stderr.String())
	}
}

// failing is a test file of three tests: an assertion that fails
// after a row is written, a statement Postgres refuses outside
// tx.refusal, which is a bug, and one that passes only if both were
// rolled back.
const failing = `package example.ops

import kogo.test.assertEquals
import kogo.test.assertNull

environment OpsEnv

test "adds one and one" { tx, env ->
    draft(tx, "F-1", null)
    assertEquals(3L, 1L + 1L, "the sum")
}

test "writes one number twice" { tx, env ->
    draft(tx, "F-2", null)
    draft(tx, "F-2", null)
}

test "is stopped, not refused" { tx, env ->
    tx.execute(sql"select set_config('statement_timeout', '50', true)")
    assertEquals("57014", tx.refusal(sql"select pg_sleep(1)")?.sqlState)
}

test "sees no row of a test that failed" { tx, env ->
    assertNull(tx.queryOne<String>(sql"select number from invoice where number like 'F-%' limit 1"))
}
`

// Committing tests (spec/16-tests.md 16.2): a fun that takes a Db and opens two
// transactions, run on a copy of the template that commits; the second
// test sees none of the first's rows, and fails with its message.
const committing = `package example.ops

import kogo.test.assertEquals

environment OpsEnv

fun draftTwo(db: Db, prefix: String): Long {
    db.tx { tx -> draft(tx, "${prefix}1", null) }
    db.tx { tx -> draft(tx, "${prefix}2", null) }
    return db.tx(serializable = true) { tx -> drafts(tx, "$prefix%") }
}

committing "drafts two invoices, each in a transaction it commits" { db, env ->
    assertEquals(2L, draftTwo(db, "C-"))
}

committing "sees none of the drafts the test before it committed" { db, env ->
    assertEquals(4L, draftTwo(db, "C-"), "the drafts")
}
`

// kogo test runs the tests of examples/23_test.kg, which pass: among
// them one that sees no row of the test before it, and one that a
// refused statement gives a Refusal and leaves its transaction open.
// A test that fails is printed with its sentence, where it is
// declared and the line that failed, and the tests after it run; and
// kogo emit leaves the test files out. A test main written before
// committing tests, which names no template, runs them unchanged; one
// that names it runs committing tests, each on a copy that is gone
// after.
func TestKogoTest(t *testing.T) {
	t.Parallel()
	dir, err := os.MkdirTemp(".", "emitted") // inside the module, as in TestEmittedGoRuns
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	main, err := os.ReadFile("testdata/testmain.go")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(main), "ROOT", "github.com/Cloud-Limo/kogo/cmd/kogo/"+filepath.Base(dir)+"/out")
	named := "\ttest.Template = testdb.Template()\n"
	if !strings.Contains(text, named) {
		t.Fatalf("testdata/testmain.go names no template with %q", named)
	}
	before := strings.Replace(text, named, "", 1)
	test := func(files map[string]string) (int, string) {
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return kogo(t, files, filepath.Join(dir, "out"), dir)
	}
	files := examples(t, "22_api.kg", "23_test.kg")
	text, named = before, text
	if code, out := test(files); code != 0 || out != "6 tests ran, and all passed\n" {
		t.Errorf("a test main that names no template: exit %d, want 0 and 6 tests ran\n%s", code, out)
	}
	// A passing run ends with the count of its tests, and one with no
	// test file says it found none the same way.
	if code, out := test(examples(t, "22_api.kg")); code != 0 || out != "0 tests ran: none was found\n" {
		t.Errorf("a program with no test file: exit %d, want 0 and 0 tests ran\n%s", code, out)
	}
	text = named
	files["failing_test.kg"] = failing
	testNamedFiles(t, dir, text, files)
	files["committing_test.kg"] = committing
	// A test file whose environment the main gives none of, and one in
	// a package of its own, which the facade links as it does any.
	files["unit_test.kg"] = "package example.ops\n\nenvironment Unit\n\ntest \"runs\" { tx, env -> }\n"
	files["lone_test.kg"] = "package example.lone\n\nenvironment Unit\n\ntest \"runs\" { tx, env -> }\n"
	code, out := test(files)
	want := `{"file":"lone_test.kg","line":3,"column":1,"code":"no-env","test":"","message":"the test main gives test.Run no environment of the type that the tests of lone_test.kg take: pass one","at":""}
{"file":"committing_test.kg","line":17,"column":1,"code":"test-failed","test":"sees none of the drafts the test before it committed","message":"the drafts. Expected <4>, actual <2>.","at":"committing_test.kg:18"}
{"file":"failing_test.kg","line":8,"column":1,"code":"test-failed","test":"adds one and one","message":"the sum. Expected <3>, actual <2>.","at":"failing_test.kg:10"}
{"file":"failing_test.kg","line":13,"column":1,"code":"test-failed","test":"writes one number twice","message":"ERROR: duplicate key value violates unique constraint \"invoice_number_key\" (SQLSTATE 23505)","at":"23_test.kg:16"}
{"file":"failing_test.kg","line":18,"column":1,"code":"test-failed","test":"is stopped, not refused","message":"ERROR: canceling statement due to statement timeout (SQLSTATE 57014)","at":"failing_test.kg:20"}
{"file":"unit_test.kg","line":3,"column":1,"code":"no-env","test":"","message":"the test main gives test.Run no environment of the type that the tests of unit_test.kg take: pass one","at":""}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
	conn, err := pgx.Connect(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	// The test main's process is gone, and so must its copies be. A copy
	// of a live process is another package's test running beside this
	// one, and 4194305 is the prelude's test of the sweep.
	var names []string
	url := os.Getenv("DATABASE_URL")
	err = conn.QueryRow(context.Background(), "select coalesce(array_agg(datname), '{}') from pg_database where starts_with(datname, $1)",
		url[strings.LastIndex(url, "/")+1:]+"_template_").Scan(&names)
	var copies []string
	for _, n := range names {
		parts := strings.Split(n, "_")
		if pid, _ := strconv.Atoi(parts[len(parts)-2]); pid != 4194305 && syscall.Kill(pid, 0) == syscall.ESRCH {
			copies = append(copies, n)
		}
	}
	if err != nil || len(copies) > 0 {
		t.Errorf("after kogo test the copies %v stand (%v), want none", copies, err)
	}
	delete(files, "lone_test.kg") // its package's Go is stale once emit leaves it out
	os.RemoveAll(filepath.Join(dir, "out/internal/example/lone"))
	if code, out := kogo(t, files, filepath.Join(dir, "out")); code != 0 || out != "" {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	if text, err := os.ReadFile(filepath.Join(dir, "out/internal/example/ops/kogo.go")); err != nil || bytes.Contains(text, []byte("t23_test")) {
		t.Errorf("kogo emit wrote the tests of a _test.kg file, or nothing: %v", err)
	}
	// A main that does not import the facade links no test file.
	unlinked := strings.NewReplacer("\tapp \"github.com/Cloud-Limo/kogo/cmd/kogo/"+filepath.Base(dir)+"/out\"\n", "", "app.OpsEnv_().MaxLooks(2).Log(", "(").Replace(text)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(unlinked), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := kogo(t, examples(t, "22_api.kg", "23_test.kg"), filepath.Join(dir, "out"), dir); code != 1 || out != `{"file":"23_test.kg","line":13,"column":1,"code":"not-linked","test":"","message":"the test main does not link package example.ops, so the tests of 23_test.kg did not run: import the package kogo test writes at its <out>, which links every test file","at":""}
` {
		t.Errorf("a main without the facade: exit %d, want 1 and not-linked\n%s", code, out)
	}
}

// testNamedFiles holds that kogo test runs the test files it is named
// and no other, and that no partial run reads as a full one: its last
// line says partial when it passes and when it fails, the checks of a
// whole run are not asked, a name that is no test file's runs nothing,
// and a variable left in the environment makes no full run partial.
func testNamedFiles(t *testing.T, dir, main string, files map[string]string) {
	t.Helper()
	src := t.TempDir()
	write := func(file, text string) {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range files {
		write(filepath.Join(src, name), text)
	}
	write(filepath.Join(dir, "main.go"), strings.Replace(main, "\tfailed := test.Run(", "\ttest.Unread, test.Unreached = true, true\n\tfailed := test.Run(", 1))
	os.Setenv("KOGO_TEST_ONLY", filepath.Join(src, "23_test.kg"))
	defer os.Unsetenv("KOGO_TEST_ONLY")
	for _, c := range []struct {
		names []string
		code  int
		last  string // of stdout, or what stderr says
	}{
		{[]string{"23_test.kg"}, 0, "partial run, 1 of 2 test files: tests ran 6, failed 0"},
		{[]string{"failing_test.kg"}, 1, "partial run, 1 of 2 test files: tests ran 4, failed 3"},
		{[]string{"23_test.kg", "failing_test.kg"}, 1, "partial run, 2 of 2 test files: tests ran 10, failed 3"},
		{[]string{"23_test.kg", "3_test.kg"}, 2, `named \"3_test.kg\"`},
		{[]string{"22_api.kg"}, 2, `named \"22_api.kg\"`},
		{[]string{""}, 2, `named \"\"`},
		{nil, 1, `"code":"uncalled"`},
	} {
		var stdout, stderr bytes.Buffer
		code := run(append([]string{"test", src, filepath.Join(dir, "out"), dir}, c.names...), &stdout, &stderr)
		lines := strings.Split(strings.TrimSpace(stdout.String()+stderr.String()), "\n")
		if last := lines[len(lines)-1]; code != c.code || !strings.Contains(last, c.last) || code == 2 && stdout.Len() > 0 ||
			strings.Contains(stdout.String(), "partial") != (c.names != nil && code != 2) {
			t.Errorf("kogo test of %q: exit %d, want %d and a last line with %s\n%s%s", c.names, code, c.code, c.last, &stdout, &stderr)
		}
	}
}

// TestServe runs the tests of examples/34_work.kg's queues, each
// served through the runner's own code in a committing test
// (spec/16-tests.md 16.6), and the tests that must fail with their
// messages.
func TestServe(t *testing.T) {
	t.Parallel()
	dir, err := os.MkdirTemp(".", "emitted") // inside the module, as in TestEmittedGoRuns
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	read := func(name string) string {
		text, err := os.ReadFile("testdata/work/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	main := strings.ReplaceAll(read("main.go"), "ROOT", "github.com/Cloud-Limo/kogo/cmd/kogo/"+filepath.Base(dir)+"/out")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	files := examples(t, "34_work.kg")
	files["parcels_test.kg"] = read("parcels_test.kg")
	files["sessions_test.kg"] = read("sessions_test.kg")
	if code, out := kogo(t, files, filepath.Join(dir, "out"), dir); code != 0 || out != "13 tests ran, and all passed\n" {
		t.Errorf("exit %d, want 0 and 13 tests ran\n%s", code, out)
	}
	// With test.Unread, a queue whose pass of serve or serveEach wrote
	// and whose list no test read fails the run, at the first test it
	// wrote in: bookCourier's is read, and loadPallet, served by
	// serveEach alone, is held as it.
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(strings.Replace(main, "test.Unread = false", "test.Unread = true", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	unread := `{"file":"parcels_test.kg","line":200,"column":1,"code":"unread-writes","test":"loadPallet serves one pallet of each depot in a pass, each seen only from its own depot","message":"queue loadPallet wrote in 2 tests, this the first, and no test reads what a pass of it wrote: give it a test that asserts on what served.wrote() of a pass of serve or serveEach gives","at":""}
{"file":"parcels_test.kg","line":154,"column":1,"code":"unread-writes","test":"queueParcel queues a new parcel's dispatch, due at the clock's time","message":"queue queueParcel wrote in 3 tests, this the first, and no test reads what a pass of it wrote: give it a test that asserts on what served.wrote() of a pass of serve or serveEach gives","at":""}
`
	if code, out := kogo(t, files, filepath.Join(dir, "out"), dir); code != 1 || out != unread {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, unread)
	}
	// A run of one file is not asked what the others' tests read.
	if code, out := kogo(t, files, filepath.Join(dir, "out"), dir, "parcels_test.kg"); code != 0 || out != "partial run, 1 of 2 test files: tests ran 12, failed 0\n" {
		t.Errorf("exit %d, want 0 and a partial run\n%s", code, out)
	}
	// One test that reads a pass's list is enough, and for a queue
	// over values one row's: each row's list is its value's pass's,
	// and the row compares as one with no list.
	files["listed_test.kg"] = `package example.parcels

import kogo.test.assertEquals
import kogo.test.serve
import kogo.test.serveEach
import kogo.work.Outcome
import kogo.work.Served

environment DepotEnv

committing "queueParcel says what its pass wrote" { db, env ->
    db.tx { tx -> parcel(tx, "2 High St") }
    assertEquals(listOf("parcel.status = queued", "+ parcel_dispatch"), serve(db, env, queueParcel).wrote())
}

committing "loadPallet says what each depot's pass wrote" { db, env ->
    pallet(db, env, "north")
    db.tx { tx -> tx.execute(sql"insert into depot (name) values ('south')") }
    val served = serveEach(db, env, loadPallet)
    assertEquals(Served(Outcome.Done, null), served.first())
    assertEquals(listOf("pallet.status = loaded"), served.first().wrote())
    assertEquals(0, served.last().wrote().size)
}
`
	// A test of another package imports a queue by its name.
	files["apart_test.kg"] = `package example.apart

import example.parcels.DepotEnv
import example.parcels.parcel
import example.parcels.queueParcel
import kogo.test.assertEquals
import kogo.test.serve
import kogo.work.Outcome

environment DepotEnv

committing "queueParcel is served from another package" { db, env ->
    db.tx { tx -> parcel(tx, "3 High St") }
    assertEquals(Outcome.Done, serve(db, env, queueParcel).outcome)
}
`
	// The list's alert may take a Tx, and then a test calls it.
	plain := files["34_work.kg"]
	files["34_work.kg"] = strings.Replace(plain, "alertedBy tellTheDesk", "alertedBy noteForTheDesk", 1) + `
fun noteForTheDesk(tx: Tx, env: DepotEnv, alert: Alert): Either<String, Unit> = either {
    tx.execute(sql"insert into depot (name) values (${alert.cause})")
}
`
	files["noted_test.kg"] = `package example.parcels

import kogo.test.assertEquals
import kogo.test.assertNotNull
import kogo.test.serve

environment DepotEnv

committing "a failed parcel's alert is written for the desk" { db, env ->
    db.tx { tx -> parcel(tx, "nowhere") }
    val alert = assertNotNull(serve(db, env, queueParcel).alert)
    assertEquals(Unit.right(), db.tx { tx -> noteForTheDesk(tx, env, alert) })
    assertEquals("no depot serves nowhere", db.tx { tx -> tx.querySingle<String>(sql"select name from depot where name like 'no %'") })
}
`
	if code, out := kogo(t, files, filepath.Join(dir, "out"), dir); code != 0 || out != "17 tests ran, and all passed\n" {
		t.Errorf("exit %d, want 0 and 17 tests ran\n%s", code, out)
	}
	files["34_work.kg"] = plain
	delete(files, "noted_test.kg")
	delete(files, "listed_test.kg")
	delete(files, "apart_test.kg")
	os.RemoveAll(filepath.Join(dir, "out/internal/example/apart"))
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	files["wrong_test.kg"] = read("wrong_test.kg")
	code, out := kogo(t, files, filepath.Join(dir, "out"), dir)
	want := `{"file":"wrong_test.kg","line":14,"column":1,"code":"test-failed","test":"panics in the block it runs before the stand-in answers","message":"the block run before a stand-in answered POST /v1/bookings failed: querySingle read no row, and reads exactly one: select \"status\" from (select status from parcel where id = $1\n) _","at":"parcels_test.kg:57"}
{"file":"wrong_test.kg","line":20,"column":1,"code":"test-failed","test":"calls serve, not serveEach, for a queue served over two depots","message":"queue loadPallet is served over 2 values in a pass, and serve gives one row's outcome: call serveEach","at":"wrong_test.kg:23"}
{"file":"wrong_test.kg","line":26,"column":1,"code":"test-failed","test":"serves a row that was deleted while the call was out","message":"queue bookCourier could not be served: level=ERROR msg=\"work: the row is no longer this claim's, so what act came to is not recorded: another worker claimed it, or it was done, failed or deleted while act was out\" queue=bookCourier id=00000000-0000-0000-0000-0000000000d1 result=work.Act_Success[string]","at":"wrong_test.kg:34"}
{"file":"wrong_test.kg","line":38,"column":1,"code":"test-failed","test":"reads what a Served it made wrote","message":"wrote reads what a pass of serve or serveEach left in a committing test's copy, and neither gave this Served in a committing test: serve the queue in one","at":"wrong_test.kg:39"}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
}

// kogo table prints the queues of examples/34_work.kg as doc/work.md,
// "The list of work", has them: the funs each names and its work
// list's alert, what each fun that takes a Tx reads, writes and locks,
// by Postgres's answer, and act's call on its own line. Its test
// file is no part of the program.
func TestTable(t *testing.T) {
	testDB(t)
	src, file := t.TempDir(), filepath.Join(t.TempDir(), "table")
	files := examples(t, "34_work.kg")
	files["broken_test.kg"] = "package parcels\nval broken: Int = \"\"\n"
	for name, text := range files {
		os.WriteFile(filepath.Join(src, name), []byte(text), 0o644)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"table", src, file}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, &stdout, &stderr)
	}
	text, _ := os.ReadFile(file)
	want := `bookCourier   effect   parcel_dispatch   attempts 3
              soonest  express_since
              prepare  example.parcels.prepareBooking
              act      example.parcels.book
              record   example.parcels.recordBooking
              failed   example.parcels.bookingFailed
              recovery example.parcels.bookingRecovery
              alert    example.parcels.tellTheDesk
              runs     plain
              reads    parcel, parcel_dispatch
              updates  parcel, parcel_dispatch
              locks    parcel
              acts     example.parcels.book
loadPallet    job
              over     example.parcels.depots
              enter    example.parcels.enterDepot
              next     example.parcels.nextPallet
              run      example.parcels.loadPalletOn
              failed   example.parcels.palletFailed
              alert    example.parcels.tellTheDesk
              runs     plain
              reads    depot, pallet
              updates  pallet
              locks    pallet
queueParcel   job
              next     example.parcels.nextNewParcel
              run      example.parcels.queueDispatch
              failed   example.parcels.parcelFailed
              alert    example.parcels.tellTheDesk
              runs     plain
              reads    parcel
              inserts  parcel_dispatch
              updates  parcel
              locks    parcel
table pallet
   updates   under pallet_depot
             by queue loadPallet
table parcel
   updates   no row security
             by queue bookCourier
             by queue queueParcel
table parcel_dispatch
   inserts   no row security
             by queue queueParcel
   updates   no row security
             by queue bookCourier
`
	if string(text) != want {
		t.Errorf("wrote\n%s\nwant\n%s", text, want)
	}
}

// kogo table prints the operations of examples/24_gates.kg as
// doc/gates.md, "The table is printed", has them: each list's head,
// then each row with its gate, action where its work is an action fun,
// how its transaction runs, what its gate reads apart from what its
// work reads and writes, and the action's call.
func TestTableOperations(t *testing.T) {
	testDB(t)
	src, file := t.TempDir(), filepath.Join(t.TempDir(), "table")
	os.WriteFile(filepath.Join(src, "24_gates.kg"), []byte(examples(t, "24_gates.kg")["24_gates.kg"]), 0o644)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"table", src, file}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, &stdout, &stderr)
	}
	text, _ := os.ReadFile(file)
	want := `api desk   checked by example.gates.fromOurPage
example.gates.statusOf      example.gates.atDesk
                            runs         serializable
                            gate reads   look
                            reads        invoice
example.gates.unpaid        example.gates.atDesk
                            runs         serializable
                            gate reads   look
                            reads        invoice
example.gates.markPaid      example.gates.atDesk
                            runs         serializable
                            gate reads   look
                            reads        invoice
                            updates      invoice
example.gates.sendInvoice   example.gates.atDesk
                            runs         serializable
                            gate reads   look
                            reads        invoice
                            updates      invoice
example.gates.testPrinter   example.gates.mayPrint   action
                            runs         serializable
                            gate reads   look
                            acts         example.gates.testPrinter
example.gates.looks         ungated
                            runs         plain
                            reads        look
api hooks   unchecked: not served to a browser
example.gates.forgetLooks   ungated
                            runs         plain
                            reads        look
                            deletes      look
table invoice
   updates   no row security
             by example.gates.markPaid (example.gates.atDesk)
             by example.gates.sendInvoice (example.gates.atDesk)
table look
   deletes   no row security
             by example.gates.forgetLooks (ungated)
`
	if string(text) != want {
		t.Errorf("wrote\n%s\nwant\n%s", text, want)
	}
}

// TestTableAsks compares the whole of kogo table on a program whose
// check reads a table and whose gate, gated work and an ungated
// operation on a Db each ask: the Db operation's own ask, in its db.tx
// block, is not in a transaction, and its helper's, which takes a Tx,
// is (spec/15-operations.md 15.8).
func TestTableAsks(t *testing.T) {
	testDB(t)
	src, file := t.TempDir(), filepath.Join(t.TempDir(), "table")
	os.WriteFile(filepath.Join(src, "asks.kg"), []byte(`package example.asks

import kogo.http.Http
import kogo.http.Lookup
import kogo.http.lookup
import kogo.rpc.Request

data class AskEnv(val svc: Http)

val STOCK: Lookup = lookup("GET", "/v1/stock")

api p checkedBy chk {
    viaGate  gatedBy g
    viaBlock ungated
}

fun chk(tx: Tx, env: AskEnv, request: Request): Either<String, Unit> = either {
    tx.queryOne<Int>(sql"select count from look where address = ${request.clientAddress}")
}

data class Facts(val address: String)

fun gateAsks(svc: Http): Either<String, Unit> = either {
    svc.ask(STOCK, listOf()).mapLeft { "down" }.bind()
}

fun g(tx: SerializableTx, env: AskEnv, request: Request): Either<String, Facts> = either {
    gateAsks(env.svc).bind()
    Facts(request.clientAddress)
}

fun workAsks(svc: Http): Either<String, Unit> = either {
    svc.ask(STOCK, listOf()).mapLeft { "down" }.bind()
}

fun viaGate(env: AskEnv, facts: Facts, input: Unit): Either<String, Unit> = either {
    workAsks(env.svc).bind()
}

fun txAsks(tx: Tx, svc: Http): Either<String, Unit> = either {
    svc.ask(STOCK, listOf()).mapLeft { "down" }.bind()
}

fun viaBlock(db: Db, env: AskEnv, request: Request, input: Unit): Either<String, Unit> = either {
    db.tx { tx ->
        env.svc.ask(STOCK, listOf()).mapLeft { "down" }.bind()
        txAsks(tx, env.svc).bind()
    }.bind()
}
`), 0o644)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"table", src, file}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, &stdout, &stderr)
	}
	text, _ := os.ReadFile(file)
	want := `api p   checked by example.asks.chk   check reads look
example.asks.viaGate    example.asks.g
                        runs         serializable
                        gate asks    example.asks.gateAsks (in transaction)
                        asks         example.asks.workAsks (in transaction)
example.asks.viaBlock   ungated
                        asks         example.asks.txAsks (in transaction), example.asks.viaBlock
`
	if string(text) != want {
		t.Errorf("wrote\n%s\nwant\n%s", text, want)
	}
}

// A table an operation reads or writes from inside a loop is on its
// per row line: in a for or a while, in a lambda or a ::fun given to
// map, and through a call from one. One read outside a loop is not,
// nor in what a loop goes over, nor in a lambda run once, as let's or
// ifEmpty's; one read both ways is.
func TestTablePerRow(t *testing.T) {
	testDB(t)
	src, file := t.TempDir(), filepath.Join(t.TempDir(), "table")
	os.WriteFile(filepath.Join(src, "rows.kg"), []byte(`package example.rows

import kogo.rpc.Request

api p unchecked {
    inFor    ungated
    inWhile  ungated
    inMap    ungated
    byName   ungated
    byCall   ungated
    both     ungated
    outside  ungated
}

data class Env(val name: String)

fun invoices(tx: Tx): Int = tx.querySingle<Int>(sql"select count(*)::int from invoice")
fun looks(tx: Tx): List<Int> = tx.query<Int>(sql"select count from look")
fun deeper(tx: Tx): Int = invoices(tx)
fun looping(tx: Tx) { for (n in looks(tx)) invoices(tx) }

fun inFor(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either {
    for (n in looks(tx)) tx.execute(sql"delete from invoice where false and $n = 0")
}

fun inWhile(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either {
    var n = 0
    while (n < invoices(tx)) { n = n + looks(tx).size }
}

fun inMap(tx: Tx, env: Env, request: Request, input: Unit): Either<String, List<Int>> = either {
    looks(tx).map { n -> tx.querySingle<Int>(sql"select count(*)::int from invoice where $n = 0") }
}

fun byName(tx: Tx, env: Env, request: Request, input: Unit): Either<String, List<Int>> = either {
    fun plus(n: Int): Int = n + invoices(tx)
    looks(tx).map(::plus)
}

fun byCall(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either {
    for (n in looks(tx)) deeper(tx)
}

fun both(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either {
    deeper(tx)
    looping(tx)
}

fun outside(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Int> = either {
    val most = looks(tx).map { it + 1 }.maxOrNull()
    env.name.ifEmpty { "${invoices(tx)}" }
    most?.let { it + invoices(tx) } ?: 0
}
`), 0o644)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"table", src, file}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, &stdout, &stderr)
	}
	text, _ := os.ReadFile(file)
	got := map[string]string{}
	var op string
	for _, l := range strings.Split(string(text), "\n") {
		if name, _, ok := strings.Cut(l, " "); ok && name != "" {
			op = name[strings.LastIndexByte(name, '.')+1:]
		} else if _, tables, ok := strings.Cut(l, " per row "); ok {
			got[op] = strings.TrimSpace(tables)
		}
	}
	want := map[string]string{"inFor": "invoice", "inWhile": "invoice, look", "inMap": "invoice", "byName": "invoice", "byCall": "invoice", "both": "invoice"}
	if !maps.Equal(got, want) {
		t.Errorf("per row %v, want %v, in\n%s", got, want, text)
	}
}

// kogo table prints the commands of examples/32_commands.kg after the
// queues of examples/34_work.kg, whose lines do not move: the list's
// head, then each command with what it reads and writes, and no line
// of how it runs, since it opens its own transactions on its Db.
func TestTableCommands(t *testing.T) {
	testDB(t)
	src, file := t.TempDir(), filepath.Join(t.TempDir(), "table")
	for name, text := range examples(t, "34_work.kg", "32_commands.kg") {
		os.WriteFile(filepath.Join(src, name), []byte(text), 0o644)
	}
	// An action fun's command, and a command whose own ask, in its
	// db.tx block, is not in a transaction while its helper's is.
	os.WriteFile(filepath.Join(src, "ops.kg"), []byte(`package example.ops

import kogo.http.Http
import kogo.http.Lookup
import kogo.http.action
import kogo.http.lookup

commands ops {
    ping
    poll
}

data class OpsEnv(val svc: Http)

val STOCK: Lookup = lookup("GET", "/v1/stock")

action fun ping(db: Db, env: OpsEnv, input: Unit): Either<String, String> = either {
    env.svc.perform(action("POST", "/v1/ping"), listOf()).mapLeft { "down" }.bind()
    "pinged"
}

fun txAsks(tx: Tx, svc: Http): Either<String, Unit> = either {
    svc.ask(STOCK, listOf()).mapLeft { "down" }.bind()
}

fun poll(db: Db, env: OpsEnv, input: Unit): Either<String, String> = either {
    db.tx { tx ->
        env.svc.ask(STOCK, listOf()).mapLeft { "down" }.bind()
        txAsks(tx, env.svc).bind()
    }.bind()
    "polled"
}
`), 0o644)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"table", src, file}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, &stdout, &stderr)
	}
	text, _ := os.ReadFile(file)
	want := `bookCourier   effect   parcel_dispatch   attempts 3
              soonest  express_since
              prepare  example.parcels.prepareBooking
              act      example.parcels.book
              record   example.parcels.recordBooking
              failed   example.parcels.bookingFailed
              recovery example.parcels.bookingRecovery
              alert    example.parcels.tellTheDesk
              runs     plain
              reads    parcel, parcel_dispatch
              updates  parcel, parcel_dispatch
              locks    parcel
              acts     example.parcels.book
loadPallet    job
              over     example.parcels.depots
              enter    example.parcels.enterDepot
              next     example.parcels.nextPallet
              run      example.parcels.loadPalletOn
              failed   example.parcels.palletFailed
              alert    example.parcels.tellTheDesk
              runs     plain
              reads    depot, pallet
              updates  pallet
              locks    pallet
queueParcel   job
              next     example.parcels.nextNewParcel
              run      example.parcels.queueDispatch
              failed   example.parcels.parcelFailed
              alert    example.parcels.tellTheDesk
              runs     plain
              reads    parcel
              inserts  parcel_dispatch
              updates  parcel
              locks    parcel
commands admin   ungated: run on the server
example.admin.setTotal    command
                          reads        invoice
                          updates      invoice
example.admin.showTotal   command
                          reads        invoice
commands ops   ungated: run on the server
example.ops.ping   command   action
                   acts         example.ops.ping
example.ops.poll   command
                   asks         example.ops.poll, example.ops.txAsks (in transaction)
table invoice
   updates   no row security
             by example.admin.setTotal (command)
table pallet
   updates   under pallet_depot
             by queue loadPallet
table parcel
   updates   no row security
             by queue bookCourier
             by queue queueParcel
table parcel_dispatch
   inserts   no row security
             by queue queueParcel
   updates   no row security
             by queue bookCourier
`
	if string(text) != want {
		t.Errorf("wrote\n%s\nwant\n%s", text, want)
	}
}

// Two packages of one last name declare the same funs, and each name
// kogo table holds, imported from the other, changes the table: a
// list's check, a gate, either imported as another name too, an
// operation, a command, a fun a row asks or acts through, each fun of
// a job and an effect, and a work list's alert (spec/15-operations.md
// 15.8).
func TestTableSwapped(t *testing.T) {
	testDB(t)
	const funs = `
import app.base.Env
import app.base.Row
import kogo.http.Http
import kogo.http.action
import kogo.http.lookup
import kogo.rpc.Request
import kogo.work.Act
import kogo.work.Alert
import kogo.work.Failure

fun chk(tx: Tx, env: Env, request: Request): Either<String, Unit> = either { }
fun gate(tx: Tx, env: Env, request: Request): Either<String, Int> = either { 1 }
fun op(env: Env, who: Int, input: Unit): Either<String, Int> = either { who }
fun cmd(db: Db, env: Env, input: Unit): Either<String, String> = either { "" }
fun rate(svc: Http): Either<String, Unit> = either { svc.ask(lookup("GET", "/v1/rate"), listOf()).mapLeft { "down" }.bind() }
action fun ping(svc: Http): Either<String, Unit> = either { svc.perform(action("POST", "/v1/ping"), listOf()).mapLeft { "down" }.bind() }
fun values(tx: Tx, env: Env): List<Int> = listOf(1)
fun into(tx: Tx, env: Env, value: Int) { }
fun claim(tx: Tx, env: Env): Row? = null
fun work(tx: Tx, env: Env, row: Row) { }
fun broke(tx: Tx, env: Env, row: Row, why: String) { }
fun prep(tx: Tx, env: Env, row: Row): Either<String, Int> = either { 1 }
action fun send(env: Env, n: Int): Act<Int> = Act.NotYet(ping(env.svc).fold({ why -> why }, { "later" }))
fun rec(tx: Tx, env: Env, row: Row, n: Int): Either<String, Unit> = either { }
fun gone(tx: Tx, env: Env, row: Row, why: Failure) { }
fun words(tx: Tx, env: Env, row: Row, why: Failure): String? = null
fun tell(env: Env, alert: Alert): Either<String, Unit> = either { }
`
	names := strings.Fields("chk gate op cmd rate ping values into claim work broke prep send rec gone words tell")
	api := "package app.api\nimport app.base.Env\n"
	for _, name := range names {
		api += "import app.strict.desk." + name + "\n"
	}
	api += `
fun asks(env: Env, who: Int, input: Unit): Either<String, Unit> = either { rate(env.svc).bind() }
action fun acts(env: Env, who: Int, input: Unit): Either<String, Unit> = either { ping(env.svc).bind() }
api desk checkedBy chk {
    op   gatedBy gate
    asks gatedBy gate
    acts gatedBy gate
}
commands admin { cmd }
job j {
    over     values
    enter    into
    next     claim
    run      work
    failed   broke
}
effect e on parcel_dispatch {
    attempts 1
    prepare  prep
    act      send
    record   rec
    failed   gone
    recovery words
}
work depot alertedBy tell { j, e }
`
	table := func(api string) string {
		src, file := t.TempDir(), filepath.Join(t.TempDir(), "table")
		for name, text := range map[string]string{
			"base.kg":   "package app.base\nimport kogo.http.Http\nimport kogo.time.Clock\ndata class Env(val svc: Http, val clock: Clock)\ndata class Row(val id: Uuid)\n",
			"strict.kg": "package app.strict.desk\n" + funs, "loose.kg": "package app.loose.desk\n" + funs, "api.kg": api,
		} {
			os.WriteFile(filepath.Join(src, name), []byte(text), 0o644)
		}
		var stdout, stderr bytes.Buffer
		if code := run([]string{"table", src, file}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d\n%s%s\n%s", code, &stdout, &stderr, api)
		}
		text, _ := os.ReadFile(file)
		return string(text)
	}
	strict := table(api)
	for _, name := range names {
		line := "import app.strict.desk." + name + "\n"
		loose := table(strings.Replace(api, line, "import app.loose.desk."+name+"\n", 1))
		if loose == strict || !strings.Contains(loose, "app.loose.desk."+name) {
			t.Errorf("%s of app.loose.desk in place of app.strict.desk's printed\n%s", name, loose)
		}
		if name == "chk" || name == "gate" {
			as := strings.Replace(api, line, "import app.loose.desk."+name+" as other\n", 1)
			for _, by := range []string{"checkedBy ", "gatedBy "} {
				as = strings.ReplaceAll(as, by+name, by+"other")
			}
			if got := table(as); got != loose {
				t.Errorf("%s imported as other printed\n%s\nwant\n%s", name, got, loose)
			}
		}
	}
}

// TestCall runs the tests of the desk's operations, each called
// through its list's row on a committing test's database, and all pass;
// a row is a value in a test file alone, and of the list's own
// operations; with test.Unread, the operations that wrote and whose
// list no test read fail the run; and the tests of wrong_test.kg each
// fail where their call does, the table that leaves a row out and the
// refusals that wrote among them.
func TestCall(t *testing.T) {
	t.Parallel()
	dir, err := os.MkdirTemp(".", "emitted") // inside the module, as in TestEmittedGoRuns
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
	main := strings.ReplaceAll(read("callmain.go"), "ROOT", "github.com/Cloud-Limo/kogo/cmd/kogo/"+filepath.Base(dir)+"/out")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"desk.kg": read("calls/desk.kg"), "desk_test.kg": read("calls/desk_test.kg"), "front_test.kg": read("calls/front_test.kg")}
	if code, out := kogo(t, files, filepath.Join(dir, "out"), dir); code != 0 || out != "19 tests ran, and all passed\n" {
		t.Errorf("exit %d, want 0 and 19 tests ran\n%s", code, out)
	}
	// With test.Unread, each operation that wrote and whose list no
	// test read fails the run, at the first test it wrote in: withdraw's
	// is read, and rebook's refusals neither count as read nor are counted.
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(strings.Replace(main, "test.Unread = false", "test.Unread = true", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	unread := `{"file":"desk_test.kg","line":156,"column":1,"code":"unread-writes","test":"asks the courier for a parcel's price and keeps it, or keeps nothing","message":"example.parcels.desk.price wrote in 3 tests, this the first, and no test reads what a call of it wrote: give it a test that asserts on what .wrote() gives","at":""}
{"file":"desk_test.kg","line":182,"column":1,"code":"unread-writes","test":"books a failed parcel again: counts the try, calls the courier, records the booking","message":"example.parcels.desk.rebook wrote in 2 tests, this the first, and no test reads what a call of it wrote: give it a test that asserts on what .wrote() gives","at":""}
{"file":"desk_test.kg","line":132,"column":1,"code":"unread-writes","test":"signs a clerk in, whose cookie then passes the gate in the place of another's","message":"example.parcels.desk.signIn wrote in 3 tests, this the first, and no test reads what a call of it wrote: give it a test that asserts on what .wrote() gives","at":""}
`
	if code, out := kogo(t, files, filepath.Join(dir, "out"), dir); code != 1 || out != unread {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, unread)
	}
	// With test.Unreached, every row is called by some test and the
	// run passes; with two tests that each call one row, the run fails
	// for each other row, and the calls of both are counted.
	reached := strings.Replace(main, "test.Unreached = false", "test.Unreached = true", 1)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(reached), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := kogo(t, files, filepath.Join(dir, "out"), dir); code != 0 || out != "19 tests ran, and all passed\n" {
		t.Errorf("exit %d, want 0 and 19 tests ran\n%s", code, out)
	}
	two := map[string]string{"desk.kg": files["desk.kg"], "front_test.kg": "package example.front\n\nimport example.parcels.DepotEnv\nimport example.parcels.ParcelRef\nimport example.parcels.desk\nimport kogo.id.newId\nimport kogo.test.call\nimport kogo.test.request\n\nenvironment DepotEnv\n\ncommitting \"calls one row\" { db, env ->\n    call(db, env, request(), desk.pallets, Unit)\n}\n\ncommitting \"calls another\" { db, env ->\n    call(db, env, request(), desk.withdraw, ParcelRef(newId()))\n}\n"}
	var uncalled string
	for i, op := range []string{"price", "recall", "signIn", "rebook"} {
		uncalled += `{"file":"desk.kg","line":` + strconv.Itoa(38+i) + `,"column":5,"code":"uncalled","test":"","message":"no test calls example.parcels.desk.` + op + ` through its row: call it in a test","at":""}` + "\n"
	}
	if code, out := kogo(t, two, filepath.Join(dir, "out"), dir); code != 1 || out != uncalled {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, uncalled)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	files["desk.kg"] += "\nfun stray(): Int {\n    val row = desk.pallets\n    val list = desk\n    return 1\n}\n"
	files["rows_test.kg"] = "package example.parcels\n\nimport kogo.test.call\n\nenvironment DepotEnv\n\ncommitting \"calls a row the list has not\" { db, env ->\n    call(db, env, page(), desk.unload, Unit)\n}\n"
	code, out := kogo(t, files, filepath.Join(dir, "out"), dir)
	if want := `{"file":"desk.kg","line":182,"column":20,"code":"test-only","message":"desk.pallets names a row of api desk and is a value in a test file alone, one named _test.kg, which hands it to call or uncalled (spec/16-tests.md 16.5)"}
{"file":"desk.kg","line":183,"column":16,"code":"test-only","message":"api desk is a value in a test file alone, one named _test.kg, which hands it to call or uncalled (spec/16-tests.md 16.5)"}
{"file":"rows_test.kg","line":8,"column":32,"code":"unknown-name","message":"api desk has no operation unload: its operations are pallets, withdraw, price, recall, signIn, rebook"}
`; code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
	files["desk.kg"] = read("calls/desk.kg")
	delete(files, "rows_test.kg")
	// A member of this or a val of the list's name is read before it.
	held := map[string]string{
		"desk.kg": files["desk.kg"] + "\ndata class Holder(val desk: String)\n\nfun Holder.len(): Int = desk.length\n",
		"held.kg": "package example.parcels\n\nval desk: String = \"x\"\n\nfun deskLength(): Int = desk.length\n",
	}
	if code, out := kogo(t, held); code != 0 || out != "" {
		t.Errorf("exit %d, want 0 and no output\n%s", code, out)
	}
	files["wrong_test.kg"] = read("calls/wrong_test.kg")
	code, out = kogo(t, files, filepath.Join(dir, "out"), dir)
	want := `{"file":"wrong_test.kg","line":14,"column":1,"code":"test-failed","test":"reads the answer of a call that was refused","message":"the call was refused: Sign in at the desk.","at":"wrong_test.kg:15"}
{"file":"wrong_test.kg","line":18,"column":1,"code":"test-failed","test":"prices a parcel that weighs nothing","message":"a parcel weighs nothing","at":"desk.kg:102"}
{"file":"wrong_test.kg","line":26,"column":1,"code":"test-failed","test":"expects a write of a call the check forbade","message":"Expected <withdrawn>, actual <new>.","at":"wrong_test.kg:29"}
{"file":"wrong_test.kg","line":33,"column":1,"code":"test-failed","test":"leaves a row of the desk out of its table","message":"Expected <[]>, actual <[signIn]>.","at":"wrong_test.kg:40"}
{"file":"wrong_test.kg","line":44,"column":1,"code":"test-failed","test":"signs in with a name that holds U+0000","message":"signIn would be answered 400 signIn: input.name holds U+0000, which no input or setting may: leave it out","at":"wrong_test.kg:45"}
{"file":"wrong_test.kg","line":49,"column":1,"code":"test-failed","test":"refuses a book-again and says nothing of the try it counted","message":"the call was refused and wrote clerk.rebooks = 1: a refusal writes nothing, and where this one must, say what it writes: .refused(wrote = listOf(\"clerk.rebooks = 1\"))","at":"wrong_test.kg:51"}
{"file":"wrong_test.kg","line":54,"column":1,"code":"test-failed","test":"refuses a book-again and names another write","message":"the call was refused and wrote [clerk.rebooks = 1], not [clerk.rebooks = 2]","at":"wrong_test.kg:56"}
{"file":"wrong_test.kg","line":60,"column":1,"code":"test-failed","test":"reads what a call wrote outside a committing test","message":"wrote reads what a call left in a committing test's copy, and no call in a committing test gave this answer: make the call in one","at":"wrong_test.kg:62"}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
}

// emitModule makes a directory to emit into, inside a Go module of its
// own that holds the user's main.go, and removes it when t ends.
func emitModule(t *testing.T) string {
	dir, err := os.MkdirTemp(".", "emitted")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for name, text := range map[string]string{"main.go": "package main\n\nfunc main() {}\n", "go.mod": "module emitted\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// kogo ts writes a file for each api list, the same bytes each time it
// runs, and nothing for a program with errors.
func TestTS(t *testing.T) {
	src := t.TempDir()
	prog := "package a\nimport kogo.rpc.Request\ndata class Env(val n: Int)\nenum class State { On }\napi ops unchecked { f ungated }\napi more unchecked { f ungated }\n" +
		"fun f(tx: Tx, env: Env, request: Request, input: Unit): Either<String, State> = either { State.On }\n"
	ts := func(prog string) (code int, written map[string]string) {
		os.WriteFile(filepath.Join(src, "a.kg"), []byte(prog), 0o644)
		out := t.TempDir()
		var stdout, stderr bytes.Buffer
		code = run([]string{"ts", src, out}, &stdout, &stderr)
		names, _ := os.ReadDir(out)
		written = map[string]string{}
		for _, name := range names {
			text, _ := os.ReadFile(filepath.Join(out, name.Name()))
			written[name.Name()] = string(text)
		}
		return code, written
	}
	code, first := ts(prog)
	if code != 0 || len(first) != 2 || !strings.Contains(first["ops.ts"], `export type State = "On"`) || !strings.Contains(first["more.ts"], "export interface More {") {
		t.Fatalf("exit %d, wrote %v", code, first)
	}
	if _, again := ts(prog); !maps.Equal(first, again) {
		t.Errorf("wrote %v, then %v", first, again)
	}
	// A Reply's answer alone crosses: the page sees no Reply or Cookie.
	reply := strings.NewReplacer("import kogo.rpc.Request\n", "import kogo.rpc.Request\nimport kogo.rpc.Reply\n",
		"Either<String, State> = either { State.On }", "Either<String, Reply<State>> = either { Reply(State.On, listOf()) }").Replace(prog)
	if code, written := ts(reply); code != 0 || written["ops.ts"] != first["ops.ts"] {
		t.Errorf("a Reply: exit %d, wrote %v", code, written)
	}
	if code, written := ts(prog + "val v: Int = \"no\"\n"); code != 1 || len(written) != 0 {
		t.Errorf("a program with errors: exit %d, wrote %v", code, written)
	}
}

// kogo ts refuses an out that holds a file it wrote for a list the
// program no longer has, and leaves the frontend's own files alone.
func TestTSStale(t *testing.T) {
	// The first run makes out.
	src, out := t.TempDir(), filepath.Join(t.TempDir(), "web")
	ts := func(list string) (int, string, string) {
		os.WriteFile(filepath.Join(src, "a.kg"), []byte("package a\nimport kogo.rpc.Request\ndata class Env(val n: Int)\napi "+list+" unchecked { f ungated }\n"+
			"fun f(tx: Tx, env: Env, request: Request, input: Unit): Either<String, Unit> = either { }\n"), 0o644)
		var stdout, stderr bytes.Buffer
		code := run([]string{"ts", src, out}, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	if code, got, fatal := ts("ops"); code != 0 || got != "" || fatal != "" {
		t.Fatalf("first ts: exit %d, want 0\n%s%s", code, got, fatal)
	}
	// The frontend's own .ts, without the header, is never refused.
	if err := os.WriteFile(filepath.Join(out, "client.ts"), []byte("// The page's fetch, longer than kogo ts's header.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, got, fatal := ts("ops"); code != 0 || got != "" || fatal != "" {
		t.Fatalf("ts again: exit %d, want 0\n%s%s", code, got, fatal)
	}
	stale := filepath.Join(out, "ops.ts")
	want := `{"file":"` + stale + `","line":0,"column":0,"code":"stale-output","message":"` + stale + ` was written by kogo ts for an api list this program no longer has, and a page that imports it would still compile: remove it, or write into another directory"}
`
	code, got, fatal := ts("orders")
	if _, err := os.Stat(filepath.Join(out, "orders.ts")); code != 2 || got != "" || fatal != want || !os.IsNotExist(err) {
		t.Errorf("after a rename: exit %d, want 2, with orders.ts written: %v\n got %s%s\nwant %s", code, err == nil, got, fatal, want)
	}
	// The refusal removed nothing.
	if err := os.Remove(stale); err != nil {
		t.Fatal(err)
	}
	if code, got, fatal := ts("orders"); code != 0 || got != "" || fatal != "" {
		t.Errorf("with the stale file removed: exit %d, want 0\n%s%s", code, got, fatal)
	}
}

// An error is one JSON object on a line, with its file and position;
// a file that does not parse is reported, and then nothing is checked,
// since the others would be checked without its declarations.
func TestErrors(t *testing.T) {
	code, out := kogo(t, map[string]string{
		"a.kg": "package a\n\nfun f(xs: List<Int>): Long = xs.sumOf { it }\n",
		"b.kg": "package a\n\nfun g( = 1\n",
	})
	want := `{"file":"b.kg","line":3,"column":8,"code":"syntax","message":"expected a name, found \"=\""}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
	code, out = kogo(t, map[string]string{
		"a.kg": "package a\n\nfun f(xs: List<Int>): Long = xs.sumOf { it }\n",
	})
	want = `{"file":"a.kg","line":3,"column":30,"code":"type-mismatch","message":"this is an Int where a Long is wanted: write .toLong()"}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
	// A literal is checked against the database, and its fault
	// reported at its place.
	testDB(t)
	code, out = kogo(t, map[string]string{
		"a.kg": "package a\n\nfun f(tx: Tx): Int = tx.execute(sql\"\"\"\n    delete from business\n    where nam = 'x'\"\"\")\n",
	})
	want = `{"file":"a.kg","line":5,"column":11,"code":"sql-rejected","message":"column \"nam\" does not exist (Postgres 42703)"}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
	// Two names that are one in Go are kogo check's to refuse.
	code, out = kogo(t, map[string]string{"a.kg": "package a\n\ndata class D(val a: Int, val A: Int)\n"})
	want = `{"file":"a.kg","line":3,"column":26,"code":"go-name","message":"two members of D are both A in Go: rename one"}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"check"}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), `"code":"usage"`) {
		t.Errorf("no directory: exit %d, stderr %s", code, &stderr)
	}
	if code := run([]string{"check", filepath.Join(t.TempDir(), "none")}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), `"code":"read"`) {
		t.Errorf("a missing directory: exit %d, stderr %s", code, &stderr)
	}
}

// In a nullable nested data class, a column that another outer join
// can null than the class's own fills only a T?: through a join of
// the statement, through one in a subquery on the nullable side,
// asserted with "name!", through a cast, and a full join's other side.
// The class is told by the column with the fewest joins, then the
// earliest, across subquery levels too; a cast over the class's one join passes; and a column
// whose joins kogo check cannot follow is refused naming none.
func TestSecondJoin(t *testing.T) {
	testDB(t)
	code, out := kogo(t, map[string]string{"a.kg": `package a

data class Shop(val id: Uuid, val driverId: Uuid)
data class Row(val legalName: String, val shop: Shop?)

fun f(tx: Tx): List<Row> = tx.query<Row>(sql"""select b.legal_name, t.id as shop_id, d.driver_id as shop_driver_id
    from business b left join tenant t on t.business_id = b.id left join tenant_driver d on d.tenant_id = t.id""")

fun g(tx: Tx): List<Row> = tx.query<Row>(sql"""select b.legal_name, s.tid as shop_id, s.did as shop_driver_id
    from business b left join (select t.business_id, t.id as tid, d.driver_id as did
        from tenant t left join tenant_driver d on d.tenant_id = t.id) s on s.business_id = b.id""")

fun h(tx: Tx): List<Row> = tx.query<Row>(sql"""select b.legal_name, t.id as shop_id, d.driver_id as "shop_driver_id!"
    from business b left join tenant t on t.business_id = b.id left join tenant_driver d on d.tenant_id = t.id""")

data class Cast(val id: Uuid, val driverId: String)
data class Casts(val legalName: String, val shop: Cast?)

fun i(tx: Tx): List<Casts> = tx.query<Casts>(sql"""select b.legal_name, t.id as shop_id, d.driver_id::text as shop_driver_id
    from business b left join tenant t on t.business_id = b.id left join tenant_driver d on d.tenant_id = t.id""")

data class Back(val driverId: String, val id: Uuid)
data class Backs(val legalName: String, val shop: Back?)

fun j(tx: Tx): List<Backs> = tx.query<Backs>(sql"""select b.legal_name, t.id as shop_id, d.driver_id::text as shop_driver_id
    from business b left join tenant t on t.business_id = b.id left join tenant_driver d on d.tenant_id = t.id""")

data class Tag(val id: String)
data class Tagged(val legalName: String, val tag: Tag?)

fun k(tx: Tx): List<Tagged> = tx.query<Tagged>(sql"""select b.legal_name, t.id::text as tag_id
    from business b left join tenant t on t.business_id = b.id""")

data class Deep(val driverId: Uuid, val id: Uuid)
data class Deeps(val legalName: String, val shop: Deep?)

fun l(tx: Tx): List<Deeps> = tx.query<Deeps>(sql"""select b.legal_name, s.tid as shop_id, s.did as shop_driver_id
    from business b left join (select t.business_id, t.id as tid, d.driver_id as did
        from tenant t left join tenant_driver d on d.tenant_id = t.id) s on s.business_id = b.id""")

data class Pair(val aId: Uuid, val bId: Uuid)
data class Paired(val p: Pair?)

fun m(tx: Tx): List<Paired> = tx.query<Paired>(sql"""select b.id as p_a_id, t.id as p_b_id from business b full join tenant t on false""")

fun n(tx: Tx): List<Row> = tx.query<Row>(sql"""select b.legal_name, t.id as shop_id, coalesce(d.driver_id, d.tenant_id) as shop_driver_id
    from business b left join tenant t on t.business_id = b.id left join tenant_driver d on d.tenant_id = t.id""")

fun o(tx: Tx): List<Row> = tx.query<Row>(sql"""select s.bid::text as legal_name, s.tid as shop_id, d.driver_id as shop_driver_id
    from (select b.id as bid, t.id as tid from business b left join tenant t on t.business_id = b.id) s left join tenant_driver d on d.tenant_id = s.tid""")
`})
	want := `{"file":"a.kg","line":6,"column":42,"code":"sql-nullable","message":"column shop_driver_id may be null through another outer join than shop_id's, where the class is there: make Shop.driverId a Uuid?"}
{"file":"a.kg","line":9,"column":42,"code":"sql-nullable","message":"column shop_driver_id may be null through another outer join than shop_id's, where the class is there: make Shop.driverId a Uuid?"}
{"file":"a.kg","line":13,"column":42,"code":"sql-nullable","message":"column shop_driver_id may be null through another outer join than shop_id's, where the class is there: make Shop.driverId a Uuid?"}
{"file":"a.kg","line":19,"column":46,"code":"sql-nullable","message":"column shop_driver_id may be null through another outer join than shop_id's, where the class is there: make Cast.driverId a String?"}
{"file":"a.kg","line":25,"column":46,"code":"sql-nullable","message":"column shop_driver_id may be null through another outer join than shop_id's, where the class is there: make Back.driverId a String?"}
{"file":"a.kg","line":37,"column":46,"code":"sql-nullable","message":"column shop_driver_id may be null through another outer join than shop_id's, where the class is there: make Deep.driverId a Uuid?"}
{"file":"a.kg","line":44,"column":48,"code":"sql-nullable","message":"column p_b_id may be null through another outer join than p_a_id's, where the class is there: make Pair.bId a Uuid?"}
{"file":"a.kg","line":46,"column":42,"code":"sql-nullable","message":"column shop_driver_id may be null through an outer join kogo check cannot follow, where the class is there by shop_id: make Shop.driverId a Uuid?"}
{"file":"a.kg","line":49,"column":42,"code":"sql-nullable","message":"column shop_driver_id may be null through another outer join than shop_id's, where the class is there: make Shop.driverId a Uuid?"}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
}

// A value that may be null written to a NOT NULL column, null itself
// and an insert that leaves a required column out are refused, each by
// its name; a value settled first is not, nor is a test's tx.refusal or
// tx.attempt, which wait for Postgres's own refusal (spec.md 10.5).
func TestNullWritten(t *testing.T) {
	testDB(t)
	code, out := kogo(t, map[string]string{"a.kg": `package a

fun rename(tx: Tx, id: Uuid, name: String?): Int =
    tx.execute(sql"update invoice set number = $name where id = $id")

fun erase(tx: Tx): Int = tx.execute(sql"update invoice set number = null")

fun short(tx: Tx, id: Uuid): Int = tx.execute(sql"insert into invoice (id) values ($id)")

fun settled(tx: Tx, id: Uuid, name: String?, cents: Long?): Int =
    if (name == null) 0 else tx.execute(sql"insert into invoice (id, number, total_cents) values ($id, $name, $cents)")
`, "a_test.kg": `package a

import kogo.id.newId

environment Unit

test "Postgres refuses each" { tx, env ->
    val none: String? = null
    require(tx.refusal(sql"insert into invoice (id) values (${newId()})")?.sqlState == "23502") { "short" }
    require(tx.attempt(sql"insert into invoice (id, number) values (${newId()}, $none)").fold({ it.sqlState }, { "" }) == "23502") { "null" }
}
`})
	want := `{"file":"a.kg","line":4,"column":48,"code":"sql-null-written","message":"$name is a String?, and invoice.number, which it is written to, is NOT NULL: settle the null in Kogo first, as with ?: or an if"}
{"file":"a.kg","line":6,"column":69,"code":"sql-null-written","message":"null is written to invoice.number, which is NOT NULL: write a value, or leave the column out"}
{"file":"a.kg","line":8,"column":51,"code":"sql-column-left-out","message":"this insert gives no value for invoice.number, NOT NULL with no default, so Postgres refuses every row: name each such column and give it a value"}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
}

// A <dir> that is a link to a program's directory is that directory:
// its errors are found and name each file under the link as given.
func TestLinkedDir(t *testing.T) {
	dir, link := t.TempDir(), filepath.Join(t.TempDir(), "link")
	os.WriteFile(filepath.Join(dir, "a.kg"), []byte("package a\n\nfun f(): Int = nope\n"), 0o644)
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", link}, &stdout, &stderr)
	if want := `{"file":"` + filepath.Join(link, "a.kg") + `","line":3,"column":16,"code":"unknown-name"`; code != 1 || !strings.HasPrefix(stdout.String(), want) {
		t.Errorf("exit %d, want 1\n got %s%s\nwant %s...", code, &stdout, &stderr, want)
	}
	// A link that names nothing is a <dir> that cannot be read.
	dangling := filepath.Join(t.TempDir(), "dangling")
	os.Symlink(filepath.Join(dir, "nowhere"), dangling)
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"check", dangling}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), `"code":"read"`) {
		t.Errorf("dangling: exit %d, want 2 and read\n got %s%s", code, &stdout, &stderr)
	}
}

// A <dir> with no .kg file under it is not a program: each command
// refuses it rather than pass it.
func TestNoSource(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("package a\n"), 0o644)
	for _, args := range [][]string{{"check", dir}, {"emit", dir, t.TempDir()}, {"ts", dir, t.TempDir()}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), `"code":"no-source"`) || !strings.Contains(stderr.String(), dir) {
			t.Errorf("%s: exit %d, want 2 and no-source naming %s\n got %s%s", args[0], code, dir, &stdout, &stderr)
		}
	}
}

// A program with no sql literal is checked without a database; one
// with a literal and no database cannot be.
func TestNoDatabase(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://nobody@127.0.0.1:1/none")
	if code, out := kogo(t, map[string]string{"a.kg": "package a\n\nfun f(): Int = 1\n"}); code != 0 || out != "" {
		t.Errorf("no literal: exit %d, want 0\n%s", code, out)
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.kg"), []byte("package a\n\nfun f(tx: Tx): Int = tx.execute(sql\"select 1\")\n"), 0o644)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"check", dir}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), `"code":"sql-connect"`) {
		t.Errorf("a literal and no database: exit %d, stderr %s", code, &stderr)
	}
}

// An application's binding file declares marked, pure functions alone,
// and a file calls one only when it opts in (spec/13-bindings.md).
func TestExtensionRefused(t *testing.T) {
	ext, err := os.MkdirTemp(".", "ext") // inside the module, which names its Go
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(ext)
	binding := `package app.ext

import kogo.time.Clock

@RequiresOptIn
annotation class Extension

data class Size(val width: Double)

@Extension external fun width(size: Size): Double
@Extension external fun now(clock: Clock): Long
@Extension external fun widths(txs: List<Tx>): Long
@Extension action external fun shout(text: String): Unit
external fun unmarked(text: String): Int
external class Pen
fun local(): Int = 1
@Extension external fun clock(n: Int): Clock
@Extension external fun <T> id(x: T): T
sealed interface Shape { fun twice(): Double }
`
	if err := os.WriteFile(filepath.Join(ext, "ext.kg"), []byte(binding), 0o644); err != nil {
		t.Fatal(err)
	}
	program := map[string]string{"app.kg": "package app\n\nimport app.ext.Size\nimport app.ext.width\n\nfun w(): Double = width(Size(1.0))\n"}
	_, out := kogoExt(t, ext, program)
	for _, code := range []string{`"line":11,"column":21,"code":"extension-handle"`, `"line":12,"column":21,"code":"extension-handle"`,
		`"line":13,"column":28,"code":"extension-action"`, `"line":14,"column":10,"code":"extension-marker"`,
		`"line":15,"column":1,"code":"extension-decl"`, `"line":16,"column":1,"code":"extension-decl"`,
		`"line":17,"column":21,"code":"extension-handle"`, `"line":18,"column":21,"code":"extension-handle"`, `"line":19,"column":26,"code":"extension-decl"`, `"file":"app.kg","line":6,"column":19,"code":"opt-in"`} {
		if !strings.Contains(out, code) {
			t.Errorf("no %s in\n%s", code, out)
		}
	}
	if n := strings.Count(out, "\n"); n != 10 {
		t.Errorf("%d errors, want 10\n%s", n, out)
	}
	for _, pkg := range []string{"kogo.time", "kogox.scan"} {
		os.WriteFile(filepath.Join(ext, "ext.kg"), []byte(strings.Replace(binding[:strings.Index(binding, "@Extension external fun now")], "package app.ext", "package "+pkg, 1)), 0o644)
		if _, out := kogoExt(t, ext, map[string]string{"app.kg": "package app\n"}); !strings.Contains(out, `"line":1,"column":9,"code":"kogo-package"`) {
			t.Errorf("an extension in %s passes\n%s", pkg, out)
		}
	}
	program["app.kg"] = "@file:OptIn(Extension::class)\n\npackage app\n\nimport app.ext.Extension\nimport app.ext.Size\nimport app.ext.width\n\nfun w(): Double = width(Size(1.0))\n"
	os.WriteFile(filepath.Join(ext, "ext.kg"), []byte(binding[:strings.Index(binding, "@Extension external fun now")]), 0o644)
	if code, out := kogoExt(t, ext, program); code != 0 || out != "" {
		t.Errorf("exit %d, want 0\n%s", code, out)
	}
}

// A program with one courier, which a fun asks, and its environment.
const courier = `package example.courier

import kogo.http.Http
import kogo.http.HttpFailure
import kogo.http.Lookup
import kogo.http.field
import kogo.http.lookup
import kogo.time.Clock

data class CourierEnv(val courier: Http, val clock: Clock)

data class Far(val http: Http)
data class FarEnv(val courier: Far?)

val QUOTE: Lookup = lookup("GET", "/v1/quotes")

// What the courier asks for a parcel, and when it was asked.
fun quote(env: CourierEnv, parcel: String): Either<HttpFailure, String> = either {
    val answer = env.courier.ask(QUOTE, listOf(field("parcel", parcel))).bind()
    val cents = answer.long("cents").bind()
    "$cents cents at ${env.clock.now().epochSecond}"
}
`

// Its tests, which pass: an answer scripted and what was sent read,
// a silent courier ended at the handle's limit, and a fixed clock.
const courierTests = `package example.courier

import kogo.http.HttpFailure
import kogo.test.answer
import kogo.test.assertEquals
import kogo.test.assertTrue
import kogo.test.fixedClock
import kogo.test.hangUp
import kogo.test.silence
import kogo.test.standIn
import kogo.time.Instant

environment CourierEnv

test "quotes what the courier answers, at the time the clock says" { tx, env ->
    val courier = standIn(env.courier, listOf(answer(200, """{"cents": 1250}""")))
    val at = env.copy(courier = courier.http, clock = fixedClock(Instant.ofEpochSecond(1795000000L, 0L)))
    assertEquals("1250 cents at 1795000000".right(), quote(at, "p-1"))
    assertEquals(listOf("GET /v1/quotes?parcel=p-1"), courier.seen().map { it.line })
    assertEquals("Bearer of main", courier.seen()[0].header("Authorization"))
}

test "gives up on a courier that never answers" { tx, env ->
    val courier = standIn(env.courier, listOf(silence()))
    val failed = quote(env.copy(courier = courier.http), "p-1").fold({ it is HttpFailure.Unknown }, { false })
    assertTrue(failed, "an Unknown")
}

test "gives up on a courier that hangs up after an answer" { tx, env ->
    val courier = standIn(env.courier, listOf(answer(200, """{"cents": 1}"""), hangUp()))
    val at = env.copy(courier = courier.http)
    assertTrue(quote(at, "p-1").fold({ false }, { it.startsWith("1 cents") }), "quoted")
    assertTrue(quote(at, "p-2").fold({ it is HttpFailure.Unknown }, { false }), "an Unknown")
    assertEquals(2, courier.seen().size)
}
`

// Tests a stand-in fails.
const courierWrong = `package example.courier

import kogo.test.answer
import kogo.test.assertEquals
import kogo.test.standIn

environment CourierEnv

fun quoted(env: CourierEnv, parcel: String): String = quote(env, parcel).fold({ "failed" }, { "quoted" })

test "asks once more than the script" { tx, env ->
    val courier = standIn(env.courier, listOf(answer(200, """{"cents": 1}""")))
    assertEquals("quoted", quoted(env.copy(courier = courier.http), "p-1"))
    assertEquals("quoted", quoted(env.copy(courier = courier.http), "p-2"))
}

test "asks once less than the script" { tx, env ->
    val courier = standIn(env.courier, listOf(answer(200, """{"cents": 1}"""), answer(200, """{"cents": 2}""")))
    assertEquals("quoted", quoted(env.copy(courier = courier.http), "p-1"))
}

test "fails in the block before an answer" { tx, env ->
    val courier = standIn(env.courier, listOf(answer(200, """{"cents": 1}""").first {
        assertEquals(1, 2)
    }))
    assertEquals("quoted", quoted(env.copy(courier = courier.http), "p-1"))
}
`

// kogo test runs a test that scripts a stand-in and reads what it was
// sent, and fails by name a test whose code asks past the script, one
// that leaves an answer unasked and one whose block before an answer
// fails, each at its Kogo line; and refuses a test file whose
// environment holds a handle past this machine.
func TestStandIn(t *testing.T) {
	t.Parallel()
	dir, err := os.MkdirTemp(".", "emitted") // inside the module, as in TestEmittedGoRuns
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	main, err := os.ReadFile("testdata/standinmain.go")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(main), "ROOT", "github.com/Cloud-Limo/kogo/cmd/kogo/"+filepath.Base(dir)+"/out")
	// FarEnv is in the facade only once far_test.kg, below, takes it.
	far := "\t\tapp.FarEnv_().Courier(new(app.Far_().Http(handle(\"https://courier.example\")))),\n"
	if !strings.Contains(text, far) {
		t.Fatalf("testdata/standinmain.go gives no %q", far)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(strings.Replace(text, far, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	files := examples(t, "30_mail.kg", "35_mail_test.kg")
	files["courier.kg"], files["courier_test.kg"] = courier, courierTests
	if code, out := kogo(t, files, filepath.Join(dir, "out"), dir); code != 0 || out != "9 tests ran, and all passed\n" {
		t.Errorf("exit %d, want 0 and 9 tests ran\n%s", code, out)
	}
	files["wrong_test.kg"] = courierWrong
	// A test file whose environment reaches past this machine.
	files["far_test.kg"] = "package example.courier\n\nenvironment FarEnv\n\ntest \"never runs\" { tx, env -> }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := kogo(t, files, filepath.Join(dir, "out"), dir)
	want := `{"file":"far_test.kg","line":3,"column":1,"code":"outside","test":"","message":"the environment of the tests of far_test.kg holds a handle to https://courier.example: a test's handles reach this machine alone, so give the test main's environment an address on localhost, and a test a stand-in","at":""}
{"file":"wrong_test.kg","line":11,"column":1,"code":"test-failed","test":"asks once more than the script","message":"Expected <quoted>, actual <failed>.; a stand-in was sent GET /v1/quotes?parcel=p-2 after its last scripted answer: script an answer for it, or find why the code asked","at":"wrong_test.kg:14"}
{"file":"wrong_test.kg","line":17,"column":1,"code":"test-failed","test":"asks once less than the script","message":"a stand-in was asked for 1 of the 2 answers scripted for it: script fewer, or find why the code did not ask","at":"wrong_test.kg:18"}
{"file":"wrong_test.kg","line":22,"column":1,"code":"test-failed","test":"fails in the block before an answer","message":"the block run before a stand-in answered GET /v1/quotes?parcel=p-1 failed: Expected <1>, actual <2>.","at":"wrong_test.kg:24"}
`
	if code != 1 || out != want {
		t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
	}
}

// kogo migrate applies a directory once to the database DATABASE_URL
// names, and prints a refusal as a JSON error, exit 1.
func TestMigrate(t *testing.T) {
	testDB(t)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	schema := "migrate_cmd_" + strconv.Itoa(os.Getpid())
	conn.Exec(ctx, "drop schema if exists "+schema+" cascade; create schema "+schema)
	defer func() {
		conn.Exec(ctx, "drop schema "+schema+" cascade")
		conn.Close(ctx)
	}()
	t.Setenv("DATABASE_URL", os.Getenv("DATABASE_URL")+"?search_path="+schema)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "001_a.sql"), []byte("create table thing (n int);"), 0o644)
	for range 2 {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"migrate", dir}, &stdout, &stderr); code != 0 || stdout.Len()+stderr.Len() > 0 {
			t.Fatalf("exit %d, %s%s", code, &stdout, &stderr)
		}
	}
	var n int
	conn.QueryRow(ctx, "select count(*) from "+schema+".kogo_migration").Scan(&n)
	if n != 1 {
		t.Fatalf("%d records", n)
	}
	os.Remove(filepath.Join(dir, "001_a.sql"))
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migrate", dir}, &stdout, &stderr); code != 1 || !strings.Contains(stdout.String(), `"code":"migrate-ahead"`) || stderr.Len() > 0 {
		t.Fatalf("exit %d, %s%s", code, &stdout, &stderr)
	}
}

// kogox's two commits in standInX, A and B.
const (
	commitA = "v0.0.0-20261217000000-aaaaaaaaaaaa"
	commitB = "v0.0.0-20261217010000-bbbbbbbbbbbb"
)

// standInX serves Kogo at commits A and B, and kogox at A, from a
// file:// GOPROXY to an empty module cache, and makes kogo run in an
// application module whose go.mod requires what require gives. kogox
// holds package kogox.scan, with a test file and a testdata file that
// do not parse, which kogo leaves out.
func standInX(t *testing.T, require string) (app string) {
	dir := t.TempDir()
	proxy := filepath.Join(dir, "proxy", "github.com", "!cloud-!limo", "kogo")
	serve := func(mod string, files map[string]string, versions ...string) {
		at := filepath.Join(proxy, strings.TrimPrefix(strings.TrimPrefix(mod, kogoModule), "/"), "@v")
		os.MkdirAll(at, 0o755)
		os.WriteFile(filepath.Join(at, "list"), []byte(strings.Join(versions, "\n")+"\n"), 0o644)
		for _, v := range versions {
			os.WriteFile(filepath.Join(at, v+".info"), []byte(`{"Version":"`+v+`","Time":"2026-12-17T00:00:00Z"}`), 0o644)
			os.WriteFile(filepath.Join(at, v+".mod"), []byte("module "+mod+"\n\ngo 1.27\n"), 0o644)
			var z bytes.Buffer
			w := zip.NewWriter(&z)
			for name, text := range maps.All(files) {
				f, _ := w.Create(mod + "@" + v + "/" + name)
				f.Write([]byte(text))
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(at, v+".zip"), z.Bytes(), 0o644)
		}
	}
	serve(kogoModule, map[string]string{"go.mod": "module " + kogoModule + "\n\ngo 1.27\n"}, commitA, commitB)
	serve(kogoxModule, map[string]string{
		"go.mod":            "module " + kogoxModule + "\n\ngo 1.27\n",
		"scan/scan.kg":      "package kogox.scan\n\nexternal fun shout(text: String): String\n",
		"scan/scan_test.kg": "not kogo",
		"testdata/a.kg":     "not kogo",
	}, commitA)
	app = filepath.Join(dir, "app")
	os.MkdirAll(app, 0o755)
	os.WriteFile(filepath.Join(app, "go.mod"), []byte("module example.com/app\n\ngo 1.27\n\nrequire (\n"+require+")\n"), 0o644)
	for k, v := range map[string]string{"GOPROXY": "file://" + filepath.Join(dir, "proxy"), "GOMODCACHE": filepath.Join(dir, "cache"), "GOFLAGS": "-modcacherw", "GOSUMDB": "off", "GOPRIVATE": "", "GONOPROXY": "", "GONOSUMDB": "", "GOWORK": "off", "GOTOOLCHAIN": "local"} {
		t.Setenv(k, v)
	}
	t.Chdir(app)
	// go.sum as an application has it, from a cache then emptied
	if said, err := exec.Command("go", "mod", "download").CombinedOutput(); err != nil {
		t.Fatalf("go mod download: %v\n%s", err, said)
	}
	os.RemoveAll(filepath.Join(dir, "cache"))
	return app
}

// A program that imports a kogox package passes when its application's
// go.mod requires kogox at Kogo's commit, which kogo downloads to an
// empty module cache, and is refused at each such import otherwise
// (spec.md 12).
func TestKogox(t *testing.T) {
	program := map[string]string{"app.kg": "package app\n\nimport kogox.scan.shout\n\nfun f(): String = shout(\"a\")\n"}
	app := standInX(t, "\t"+kogoModule+" "+commitA+"\n\t"+kogoxModule+" "+commitA+"\n")
	if code, out := kogo(t, program, filepath.Join(app, "out")); code != 0 || out != "" {
		t.Errorf("exit %d, want 0\n%s", code, out)
	}
	if emitted, err := os.ReadFile(filepath.Join(app, "out", "internal", "app", "kogo.go")); !bytes.Contains(emitted, []byte(`"github.com/Cloud-Limo/kogo/x/scan"`)) {
		t.Errorf("the emitted Go imports no x/scan: %v\n%s", err, emitted)
	}
	for _, c := range [][2]string{ // what go.mod requires, and the refusal
		{"\t" + kogoModule + " " + commitA + "\n", `{"file":"app.kg","line":3,"column":8,"code":"kogox-module","message":"package kogox.scan is kogox's, which this application's go.mod (go.mod) does not require: run go get github.com/Cloud-Limo/kogo/x@aaaaaaaaaaaa there, the commit it pins github.com/Cloud-Limo/kogo at"}`},
		{"\t" + kogoxModule + " " + commitA + "\n", `{"file":"app.kg","line":3,"column":8,"code":"kogox-module","message":"package kogox.scan is kogox's, which this application's go.mod (go.mod) does not require github.com/Cloud-Limo/kogo: run kogo as go tool kogo from the module that requires github.com/Cloud-Limo/kogo"}`},
		{"\t" + kogoModule + " " + commitB + "\n\t" + kogoxModule + " " + commitA + "\n", `{"file":"app.kg","line":3,"column":8,"code":"kogox-version","message":"package kogox.scan is kogox's, which this application's go.mod (go.mod) requires github.com/Cloud-Limo/kogo/x at aaaaaaaaaaaa and github.com/Cloud-Limo/kogo at bbbbbbbbbbbb: kogox is read by the kogo of its own commit, so run go get github.com/Cloud-Limo/kogo/x@bbbbbbbbbbbb there"}`},
	} {
		require, want := c[0], c[1]
		standInX(t, require)
		if code, out := kogo(t, program); code != 1 || out != want+"\n" {
			t.Errorf("exit %d, want 1\n got %s\nwant %s", code, out, want)
		}
		os.Remove("go.sum") // go list then leaves out what go.mod does not list
		if code, out := kogo(t, program); code != 1 || out != want+"\n" {
			t.Errorf("without go.sum: exit %d, want 1\n got %s\nwant %s", code, out, want)
		}
	}
	app = standInX(t, "\t"+kogoModule+" "+commitA+"\n\t"+kogoxModule+" "+commitA+"\n")
	os.Remove(filepath.Join(filepath.Dir(app), "proxy", "github.com", "!cloud-!limo", "kogo", "x", "@v", commitA+".zip"))
	if code, out := kogo(t, program); code != 1 || !regexp.MustCompile(`"code":"kogox-module","message":"[^"]* go mod download github.com/Cloud-Limo/kogo/x failed: [^"]*zip`).MatchString(out) {
		t.Errorf("x's zip lost: exit %d, want 1 and go's own words\n%s", code, out)
	}
	t.Chdir(t.TempDir())
	if code, out := kogo(t, program); code != 1 || !strings.Contains(out, `"code":"kogox-module","message":"kogo runs in no Go module: run it as go tool kogo`) {
		t.Errorf("outside a module: exit %d, want 1\n%s", code, out)
	}
}

// A program that imports no kogox package runs no go command.
func TestNoKogox(t *testing.T) {
	bin := t.TempDir()
	ran := filepath.Join(bin, "ran")
	os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n: >"+ran+"\nexit 1\n"), 0o755)
	t.Setenv("PATH", bin)
	if code, out := kogo(t, map[string]string{"app.kg": "package app\n\nimport kogo.time.Instant\n\nfun f(i: Instant): Instant = i\n"}); code != 0 || out != "" {
		t.Errorf("exit %d, want 0\n%s", code, out)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("kogo ran go")
	}
}
