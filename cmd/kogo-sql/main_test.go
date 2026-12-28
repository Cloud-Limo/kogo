package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// kogoSQL runs the command against the test database and gives its
// output, one line an element, and its exit code.
func kogoSQL(t *testing.T, args ...string) (lines []string, code int) {
	url := os.Getenv("KOGO_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://kogo:kogo@127.0.0.1/kogo_test"
	}
	t.Setenv("DATABASE_URL", url)
	var out, errs bytes.Buffer
	code = run(args, &out, &errs)
	if code == 2 {
		t.Fatalf("kogo-sql could not run (create the test database with `mise run testdb`): %s", errs.String())
	}
	return strings.Split(strings.TrimSpace(out.String()+errs.String()), "\n"), code
}

func TestCheckExamples(t *testing.T) {
	want := []string{
		"10_sql_list.kg:7:27 (operatorId: Uuid) -> id: Uuid, legal_name: String, driver_share_percent: Int",
		"11_sql_one_scalar.kg:12:23 (slug: String) -> id: Uuid",
		"11_sql_one_scalar.kg:15:22 (businessId: Uuid) -> abn: String?",
		"11_sql_one_scalar.kg:18:29 (businessId: Uuid) -> abn: String?",
		"11_sql_one_scalar.kg:21:28 (businessId: Uuid) -> legal_name: String",
		"11_sql_one_scalar.kg:24:15 (personId: Uuid, businessId: Uuid) -> ",
		"12_sql_table_row.kg:19:27 (slug: String) -> id: Uuid, slug: String, legal_name: String, created_at: Instant, " +
			"abn: String?, abn_checked_at: Instant?, payid: String?, payid_name: String?",
		"13_sql_upsert_returning.kg:20:35 (id: Uuid, businessId: Uuid, kind: InviteKind, personId: Uuid, invitedBy: Uuid, share: Int) -> " +
			"id: Uuid, business_id: Uuid, kind: InviteKind, person_id: Uuid, invited_by: Uuid, created_at: Instant, driver_share_percent: Int?",
		"14_sql_outer_join.kg:9:28 (personId: Uuid) -> id: Uuid, legal_name: String, storefront_id: Uuid?, storefront_slug: String?",
		"15_sql_optional_filter.kg:7:28 (active: Boolean) -> name: String, email: String, active: Boolean",
		"16_sql_update_any.kg:8:20 (at: Instant, reference: String, invoiceIds: List<Uuid>) -> ",
		"17_sql_two_statements.kg:8:30 (id: Uuid) -> id: Uuid, number: String, total_cents: Long?",
		"17_sql_two_statements.kg:10:30 (id: Uuid) -> id: Uuid, number: String, total_cents: Long?",
		"17_sql_two_statements.kg:14:26 () -> n: Long",
		"18_tx.kg:14:40 (inviteId: Uuid) -> business_id: Uuid, driver_share_percent: Int?",
		"18_tx.kg:18:20 (share: Int, invite.businessId: Uuid, supplierId: Uuid) -> ",
		"18_tx.kg:22:20 (inviteId: Uuid) -> ",
		"19_markers.kg:15:27 (id: Uuid) -> id: Uuid, legal_name: String",
		"21_sql_void.kg:6:16 (key: Long) -> ",
		"22_api.kg:30:27 () -> number: String, status: InvoiceStatus, total_cents: Long?",
		"22_api.kg:37:44 (input.status: InvoiceStatus, input.number: String) -> number: String, status: InvoiceStatus, total_cents: Long?",
		"22_api.kg:52:26 (request.clientAddress: String) -> count: Int",
		"22_api.kg:56:46 (input.number: String) -> number: String, status: InvoiceStatus, total_cents: Long?",
		"22_api.kg:60:24 (request.clientAddress: String) -> ",
		"22_api.kg:77:28 (input.day: LocalDate, input.at: LocalTime) -> day: LocalDate, at: LocalTime",
		"22_api.kg:88:31 (photo: ByteArray) -> rest: ByteArray",
		"23_test.kg:16:16 (newId(): Uuid, number: String, totalCents: Long) -> ",
		"23_test.kg:24:39 () -> number: String, status: InvoiceStatus, total_cents: Long?",
		"23_test.kg:36:36 () -> number: String",
		"23_test.kg:43:27 (newId(): Uuid) -> ",
		"23_test.kg:44:30 (newId(): Uuid) -> ",
		"23_test.kg:47:71 () -> status: InvoiceStatus",
		"23_test.kg:51:30 (newId(): Uuid) -> ",
		"23_test.kg:60:23 (prefix: String) -> count: Long",
		"23_test.kg:75:16 () -> ",
		"23_test.kg:76:16 () -> ",
		"23_test.kg:77:40 (id: Uuid) -> ",
		"23_test.kg:78:40 (id: Uuid) -> ",
		"23_test.kg:79:16 () -> ",
		"23_test.kg:80:40 (id: Uuid) -> ",
		"23_test.kg:81:30 (newId(): Uuid) -> ",
		"24_gates.kg:50:35 (request.clientAddress: String) -> count: Int",
		"24_gates.kg:66:16 (paid: Boolean, invoice.number: String) -> ",
		"24_gates.kg:73:25 (number: String) -> status: String",
		"24_gates.kg:76:22 () -> number: String",
		"24_gates.kg:81:40 (number: String) -> total_cents: Long",
		"24_gates.kg:130:22 (request.clientAddress: String) -> count: Int",
		"24_gates.kg:134:16 (request.clientAddress: String) -> ",
		"26_action.kg:31:22 (address: String) -> count: Int",
		"28_session.kg:21:62 (it: Uuid) -> id: Uuid, csrf_token: String, expires_at: Instant",
		"28_session.kg:26:26 (id: Uuid) -> id: Uuid, csrf_token: String, expires_at: Instant",
		"28_session.kg:33:42 (it: Uuid) -> ",
		"30_mail.kg:26:16 (id: Uuid, eml(mail): ByteArray) -> ",
		"30_mail.kg:29:28 (id: Uuid) -> eml: ByteArray",
		"32_commands.kg:37:34 (input.totalCents: Long, input.status: InvoiceStatus, input.number: String) -> ",
		"32_commands.kg:54:31 (input.number: String) -> total_cents: Long?",
		"34_work.kg:42:28 () -> id: Uuid, address: String",
		"34_work.kg:50:16 (parcel.id: Uuid) -> ",
		"34_work.kg:52:16 (parcel.id: Uuid, env.clock.now(): Instant, parcel.id: Uuid) -> ",
		"34_work.kg:59:16 (parcel.id: Uuid) -> ",
		"34_work.kg:82:39 (row.parcelId: Uuid) -> address: String, grams: Int",
		"34_work.kg:112:41 (row.parcelId: Uuid) -> status: String",
		"34_work.kg:114:16 (tracking: String, row.id: Uuid) -> ",
		"34_work.kg:115:16 (row.parcelId: Uuid) -> ",
		"34_work.kg:123:16 (message: String, row.id: Uuid) -> ",
		"34_work.kg:151:22 () -> name: String",
		"34_work.kg:154:16 (depot: String) -> ",
		"34_work.kg:160:25 () -> id: Uuid, depot: String",
		"34_work.kg:167:16 (pallet.id: Uuid) -> ",
		"34_work.kg:171:16 (pallet.id: Uuid) -> ",
		"36_hello.kg:28:24 (sha256(token): String) -> name: String, manager: Boolean",
		"38_checkin.kg:6:27 (input.room: Int) -> ",
		"38_checkin.kg:8:16 (input.room: Int, input.guest: String) -> ",
	}
	lines, code := kogoSQL(t, "check", "../../examples")
	if code != 0 || len(lines) != len(want) {
		t.Fatalf("exit %d with %d lines, want 0 with %d:\n%s", code, len(lines), len(want), strings.Join(lines, "\n"))
	}
	if !strings.Contains(lines[10], `"List<Uuid>"`) {
		t.Errorf("a type is not written as Kogo writes it: %s", lines[10])
	}
	for i, line := range lines {
		var sig signature
		if err := json.Unmarshal([]byte(line), &sig); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		var params, columns []string
		for _, p := range sig.Params {
			params = append(params, p.Name+": "+p.Type)
		}
		for _, c := range sig.Columns {
			columns = append(columns, c.Name+": "+c.Type)
		}
		got := fmt.Sprintf("%s:%d:%d (%s) -> %s", filepath.Base(sig.File), sig.Line, sig.Column,
			strings.Join(params, ", "), strings.Join(columns, ", "))
		if got != want[i] {
			t.Errorf("\n got %s\nwant %s", got, want[i])
		}
	}
}

func TestWrongStatements(t *testing.T) {
	want := []string{
		`5:36 sql-rejected column "legal_nam" does not exist`,
		`10:26 sql-rejected operator does not exist: text = integer`,
		`14:81 sql-rejected invalid input value for enum invoice_status: "payed"`,
		`20:73 sql-rejected operator does not exist: uuid = citext`,
		`24:65 sql-rejected operator does not exist: text < integer`,
	}
	lines, code := kogoSQL(t, "check", "testdata")
	unclosed := `{"file":"testdata/unclosed.kg","line":4,"column":40,"code":"sql-unterminated","message":"this sql literal has no closing quote"}`
	if lines[0] != unclosed {
		t.Errorf("\n got %s\nwant %s", lines[0], unclosed)
	}
	lines = lines[1:]
	if !strings.Contains(lines[4], "text < integer") {
		t.Errorf("a message is escaped: %s", lines[4])
	}
	if code != 1 || len(lines) != len(want) {
		t.Fatalf("exit %d with %d lines, want 1 with %d:\n%s", code, len(lines), len(want), strings.Join(lines, "\n"))
	}
	for i, line := range lines {
		var d diagnostic
		if err := json.Unmarshal([]byte(line), &d); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		got := fmt.Sprintf("%d:%d %s %s", d.Line, d.Column, d.Code, d.Message)
		if d.File != "testdata/wrong.kg" || !strings.HasPrefix(got, want[i]) {
			t.Errorf("\n got %s %s\nwant testdata/wrong.kg %s", d.File, got, want[i])
		}
	}
}

// A null written and a column left out are refused as kogo check refuses
// them, but where a test waits for Postgres's own refusal.
func TestNulls(t *testing.T) {
	short := `3:47 sql-column-left-out this insert gives no value for invoice.number, NOT NULL with no default, so Postgres refuses every row: name each such column and give it a value;`
	for call, want := range map[string]string{
		`execute(sql"update invoice set number = null")`:       `3:75 sql-null-written null is written to invoice.number, which is NOT NULL: write a value, or leave the column out;`,
		`execute(sql"insert into invoice (id) values ($id)")`:  short,
		`execute(sql"insert into invoice (id) values (null)")`: `3:80 sql-null-written null is written to invoice.id, which is NOT NULL: write a value;` + short,
		`refusal(sql"insert into invoice (id) values ($id)")`:  "",
		`attempt(sql"insert into invoice (id) values ($id)")`:  "",
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "a.kg"), []byte("package a\n\nfun f(tx: Tx, id: Uuid): Int = tx."+call+"\n"), 0o644)
		lines, code := kogoSQL(t, "check", dir)
		got := ""
		for _, line := range lines {
			var d diagnostic
			json.Unmarshal([]byte(line), &d)
			if d.Code != "" { // not a signature
				got += fmt.Sprintf("%d:%d %s %s;", d.Line, d.Column, d.Code, d.Message)
			}
		}
		if got != want || (code == 1) != (want != "") {
			t.Errorf("%s: exit %d\n got %s\nwant %s", call, code, got, want)
		}
	}
}
