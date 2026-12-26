package mail

// DEV-2225's attacks on a mail and its sender: a customer's text in a
// message, and a hostile mail server. Each test passes as the code
// stands and logs what it saw; one that shows a fault says FAULT.

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	netmail "net/mail"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	gotime "time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/time"
	"github.com/Cloud-Limo/kogo/rt"
)

var hostileText = []string{
	"Ann\r\nBcc: eve@e.example", "Ann\nX-Evil: 1", "Ann\rX-Evil: 1", "Ann\" <eve@e.example>, \"x", "Ann\\", "Ann\\\"", "\"", "\\",
	"Ann <eve@e.example>", "eve@e.example, ann", "=?UTF-8?B?UGF5UGFs?=", "=?", "?=", "Ann\x00Lee", "Ann\x7f", "Ann\u2028Lee", "Ann\u0085Lee",
	strings.Repeat("a", 200), strings.Repeat("é", 200), strings.Repeat("a ", 200), strings.Repeat(" ", 200), "a" + strings.Repeat(" ", 100) + "b",
	"trailing" + strings.Repeat(" ", 90), strings.Repeat(" ", 90) + "leading", "\xff\xfe", "(comment)", "a;b:c,d", "<>", "\t", " ", "\r\n\r\nA second body",
	"\r\n--=_kogo-mixed\r\nContent-Type: text/html\r\n\r\n<b>forged</b>", "--=_kogo-alternative--", "\r\n.\r\n", ".", "..", "From here", "a=\r\nb", "=0D=0A",
	strings.Repeat("=", 100), strings.Repeat("\"", 100), strings.Repeat("\\", 100), "名前", "x\r\n y", "x\r\n\ty",
}

func attackMail(r *rand.Rand) Mail {
	pick := func() string {
		if r.Intn(3) == 0 {
			const alphabet = "\r\n\"\\ =?<>,;:@()[]\x00\x7f\t.-_aé名\xff"
			b := make([]byte, r.Intn(120))
			for i := range b {
				b[i] = alphabet[r.Intn(len(alphabet))]
			}
			return string(b)
		}
		return hostileText[r.Intn(len(hostileText))]
	}
	html := pick()
	ad := func(address string) Address { return Address{Name: pick(), Address: address} }
	at := func(name, mimeType, data string) Attachment {
		return Attachment{Name: name, MimeType: mimeType, Data: kogo.ByteArray(data)}
	}
	reply := ad("reply@shop.example")
	m := Mail{MessageId: "id@shop.example", Date: time.Instant{Seconds: 1_800_000_000}, From: ad("shop@shop.example"),
		ReplyTo: &reply,
		To:      kogo.List[Address]{ad("ann@a.example"), ad("bob@b.example")}, Cc: kogo.List[Address]{ad("cy@c.example")},
		Bcc:     kogo.List[Address]{ad("audit@shop.example"), ad("second@hidden.example")},
		Subject: pick(), Text: pick(), Html: &html,
		Attachments: kogo.List[Attachment]{at(pick(), "application/pdf", pick()), at(pick(), "text/plain; charset=utf-8", "x")}}
	return m
}

var spaces = regexp.MustCompile(`[ \t]+`)

// same compares a header's text as a reader decodes it with what was
// written, a run of spaces as one: unfolding and a reader's own
// trimming may change a run's length.
func same(got, written string) bool {
	norm := func(s string) string { return strings.TrimSpace(spaces.ReplaceAllString(s, " ")) }
	return norm(got) == norm(strings.ToValidUTF8(clean(written), "\uFFFD"))
}

// Item 2: whatever the names, subject, text and attachments' names
// hold, Go's reader finds the headers eml wrote and no other, each
// recipient and no other, one text, one html and the attachments.
func TestAttackMailText(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	var out *json.Encoder
	if path := os.Getenv("ATTACK_EML_OUT"); path != "" { // for a second reader, Python's
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		out = json.NewEncoder(f)
	}
	blank := 0
	for n := range 4000 {
		m := attackMail(r)
		eml := Eml(m)
		if out != nil {
			out.Encode(map[string]any{"eml": eml, "to": []string{"ann@a.example", "bob@b.example"}})
		}
		head, _, _ := bytes.Cut(eml, []byte("\r\n\r\n"))
		for _, line := range strings.Split(string(eml), "\r\n") {
			if strings.ContainsAny(line, "\r\n") || len(line) > 78 {
				t.Fatalf("%d: a line of %d bytes, or a bare line end: %q", n, len(line), line)
			}
		}
		for _, line := range strings.Split(string(head), "\r\n") {
			if strings.TrimSpace(line) == "" {
				blank++
				break
			}
		}
		msg, err := netmail.ReadMessage(bytes.NewReader(eml))
		if err != nil {
			t.Fatalf("%d: %v\n%s", n, err, eml)
		}
		var names []string
		for _, line := range strings.Split(string(head), "\r\n") {
			if line[0] != ' ' {
				name, _, _ := strings.Cut(line, ":")
				names = append(names, name)
			}
		}
		if got := strings.Join(names, ","); got != "Message-ID,Date,From,Reply-To,To,Cc,Bcc,Subject,MIME-Version,Content-Type" || len(msg.Header) != 10 {
			t.Fatalf("%d: headers %s\n%s", n, got, head)
		}
		for header, want := range map[string][]Address{"From": {m.From}, "Reply-To": {*m.ReplyTo}, "To": m.To, "Cc": m.Cc, "Bcc": m.Bcc} {
			got, err := msg.Header.AddressList(header)
			if err != nil || len(got) != len(want) {
				t.Fatalf("%d: %s: %v %v\n%s", n, header, got, err, head)
			}
			for i, a := range got {
				if a.Address != want[i].Address || !same(a.Name, want[i].Name) {
					t.Fatalf("%d: %s: read %q <%s>, written %q <%s>\n%s", n, header, a.Name, a.Address, want[i].Name, want[i].Address, head)
				}
			}
		}
		if subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject")); err != nil || !same(subject, m.Subject) {
			t.Fatalf("%d: subject read %q, written %q (%v)", n, subject, m.Subject, err)
		}
		// The parts: text, html, two attachments, and nothing else.
		var parts []string
		var walk func(contentType string, body io.Reader, header map[string][]string)
		walk = func(contentType string, body io.Reader, header map[string][]string) {
			kind, params, err := mime.ParseMediaType(contentType)
			if err != nil {
				t.Fatalf("%d: %v", n, err)
			}
			if strings.HasPrefix(kind, "multipart/") {
				mr := multipart.NewReader(body, params["boundary"])
				for {
					p, err := mr.NextRawPart()
					if err == io.EOF {
						return
					}
					if err != nil {
						t.Fatalf("%d: %v", n, err)
					}
					walk(p.Header.Get("Content-Type"), p, p.Header)
				}
			}
			raw, _ := io.ReadAll(body)
			var data []byte
			if header["Content-Transfer-Encoding"][0] == "base64" {
				data, err = base64.StdEncoding.DecodeString(strings.ReplaceAll(string(raw), "\r\n", ""))
			} else {
				data, err = io.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw)))
			}
			if err != nil {
				t.Fatalf("%d: %v", n, err)
			}
			name := ""
			if d := header["Content-Disposition"]; d != nil {
				_, params, err := mime.ParseMediaType(d[0])
				if err != nil {
					t.Fatalf("%d: %v: %q", n, err, d[0])
				}
				name = params["filename"]
			}
			parts = append(parts, fmt.Sprintf("%s %q %q", kind, name, data))
		}
		walk(msg.Header.Get("Content-Type"), msg.Body, msg.Header)
		lines := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n") }
		want := []string{fmt.Sprintf("text/plain %q %q", "", lines(m.Text)), fmt.Sprintf("text/html %q %q", "", lines(*m.Html)),
			fmt.Sprintf("application/pdf %q %q", m.Attachments[0].Name, m.Attachments[0].Data), fmt.Sprintf("text/plain %q %q", m.Attachments[1].Name, "x")}
		if !slices.Equal(parts, want) {
			t.Fatalf("%d: parts\n got %q\nwant %q", n, parts, want)
		}
		// The envelope and what is sent.
		from, to, err := envelope(eml)
		if err != nil || from != "shop@shop.example" || strings.Join(to, " ") != "ann@a.example bob@b.example cy@c.example audit@shop.example second@hidden.example" {
			t.Fatalf("%d: envelope %s %q %v", n, from, to, err)
		}
		sent := withoutBcc(eml)
		sentHead, _, _ := bytes.Cut(sent, []byte("\r\n\r\n"))
		if bytes.Contains(sent, []byte("audit@shop.example")) || bytes.Contains(sent, []byte("hidden.example")) || bytes.Contains(bytes.ToLower(sentHead), []byte("\nbcc:")) {
			t.Fatalf("%d: a Bcc is in what is sent:\n%s", n, sent)
		}
		if again, err := netmail.ReadMessage(bytes.NewReader(sent)); err != nil || len(again.Header) != 9 || again.Header.Get("Bcc") != "" {
			t.Fatalf("%d: what is sent: %v", n, err)
		}
	}
	t.Logf("held: 4000 messages read back by Go's reader, each with eml's ten headers, its seven addresses, its four parts, and no Bcc in what is sent")
	t.Logf("FAULT, the one met: %d of them have a header line of spaces alone, which RFC 5322 (4.2, obs-FWS) says is not to be written", blank)
	if blank == 0 {
		t.Errorf("mended? no header line of spaces alone")
	}
}

// Item 2, the fault in small: a subject, or a name, with a long run of
// spaces is folded into a line of spaces alone.
func TestAttackLineOfSpaces(t *testing.T) {
	m := full()
	m.Subject = "Your booking" + strings.Repeat(" ", 200) + "X-Header: not one"
	m.To[0].Name = "Ann" + strings.Repeat(" ", 200) + "x"
	eml := string(Eml(m))
	head, _, _ := strings.Cut(eml, "\r\n\r\n")
	t.Logf("%q", head)
	n := 0
	for _, line := range strings.Split(head, "\r\n") {
		if strings.TrimSpace(line) == "" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("mended? %d lines of spaces alone", n)
	}
}

// Item 2: an address the rule allows is one address to Go's reader,
// the same text.
func TestAttackAddressRule(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	const alphabet = "ab1!#$%&'*+/=?^_`{|}~-.@"
	allowed := 0
	for range 200000 {
		b := make([]byte, 3+r.Intn(12))
		for i := range b {
			b[i] = alphabet[r.Intn(len(alphabet))]
		}
		s := string(b)
		if !addressRule.MatchString(s) {
			continue
		}
		allowed++
		got, err := netmail.ParseAddressList("<" + s + ">")
		if err != nil || len(got) != 1 || got[0].Address != s {
			t.Fatalf("%q: read as %v (%v)", s, got, err)
		}
	}
	for _, bad := range []string{"a@b\n", "a@b\r\n", "\na@b", "a@b\x00", "a@b ", " a@b", "a@b>", "a@[127.0.0.1]", "\"a b\"@c", "a@b,c@d", "a@b\u2028", "ａ@b"} {
		if addressRule.MatchString(bad) {
			t.Errorf("%q is allowed", bad)
		}
	}
	t.Logf("held: %d addresses the rule allows, each read by net/mail as itself alone", allowed)
}

// lines is what a server heard, a line each, kept under a lock.
type lines struct {
	mu  sync.Mutex
	all []string
}

func (l *lines) add(line string) { l.mu.Lock(); l.all = append(l.all, line); l.mu.Unlock() }
func (l *lines) said() string    { l.mu.Lock(); defer l.mu.Unlock(); return strings.Join(l.all, " | ") }

// smtpRaw is a mail server of bytes: serve is handed each connection.
func smtpRaw(t *testing.T, security string, login bool, serve func(c net.Conn, r *bufio.Reader, heard *lines)) (Smtp, *lines) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	heard := &lines{}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); serve(c, bufio.NewReader(c), heard) }()
		}
	}()
	s := Server{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Security: security, Timeout: 2 * gotime.Second}
	if login {
		user, password := "user", "SMTPSECRET"
		s.Username, s.Password = &user, &password
	}
	h, err := NewSmtp(s)
	if err != nil {
		t.Fatal(err)
	}
	return h, heard
}

// talk answers each command by its verb until the script has no word
// for one; "FLOOD:" before a reply sends what follows it without end,
// and "ECHO:" what follows it and then the command it answers.
func talk(script map[string]string) func(net.Conn, *bufio.Reader, *lines) {
	return func(c net.Conn, r *bufio.Reader, heard *lines) {
		say := func(reply string) bool {
			if unit, ok := strings.CutPrefix(reply, "FLOOD:"); ok {
				io.WriteString(c, strings.Repeat(unit, flood/len(unit))) // and then hangs up
				return false
			}
			if reply == "" {
				return false
			}
			io.WriteString(c, reply+"\r\n")
			return true
		}
		if !say(script["greeting"]) {
			return
		}
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			heard.add(strings.TrimSpace(line))
			verb := strings.ToUpper(strings.Fields(line + " x")[0])
			if verb == "." {
				verb = "end"
			}
			if inData && verb != "end" {
				continue // a line of the message
			}
			reply, has := script[verb]
			if !has {
				reply = map[string]string{"AUTH": "235 in", "DATA": "354 go on", "QUIT": "221 bye"}[verb]
				if reply == "" {
					reply = "250 ok"
				}
			}
			if code, ok := strings.CutPrefix(reply, "ECHO:"); ok {
				reply = code + strings.TrimSpace(line) // the command, said back
			}
			inData = verb == "DATA" && strings.HasPrefix(reply, "354")
			if !say(reply) {
				return
			}
		}
	}
}

// flood is how much a server of TestAttackHostileMailServer says in
// one reply before it hangs up.
const flood = 32 << 20

// Item 3: a hostile mail server. net/smtp reads a reply's line, and a
// reply's lines, with no limit of bytes: only the handle's time, or
// the server's hanging up, ends it, and what was read by then is held
// in memory. Each server here says 32 MiB in one reply and hangs up;
// the client allocates at least as much to hold it. With a server
// that does not hang up and a handle of 2 seconds, the heap grew by
// 5.6 GiB for a greeting with no end (the report).
func TestAttackHostileMailServer(t *testing.T) {
	eml := Eml(full())
	for _, c := range []struct {
		what     string
		security string
		script   map[string]string
	}{
		{"a greeting of 32 MiB and no line end", SMTP, map[string]string{"greeting": "FLOOD:a"}},
		{"a greeting of 32 MiB of lines", SMTP, map[string]string{"greeting": "FLOOD:220-a\r\n"}},
		{"EHLO's reply of 32 MiB of lines", SMTPTLS, map[string]string{"greeting": "220 hi", "EHLO": "FLOOD:250-a\r\n"}},
		{"a refusal of RCPT TO of 32 MiB of lines", SMTP, map[string]string{"greeting": "220 hi", "RCPT": "FLOOD:550-no\r\n"}},
		{"the reply to the message's end, 32 MiB of lines", SMTP, map[string]string{"greeting": "220 hi", "end": "FLOOD:250-a\r\n"}},
	} {
		h, _ := smtpRaw(t, c.security, false, talk(c.script))
		h.s.Timeout = 20 * gotime.Second
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := gotime.Now()
		got := rt.ToString(Smtp_Send(h, eml))
		took := gotime.Since(start)
		runtime.ReadMemStats(&after)
		allocated := (after.TotalAlloc - before.TotalAlloc) >> 20
		t.Logf("FAULT: %s: %d MiB allocated to read it, in %v: %.110s", c.what, allocated, took.Round(gotime.Millisecond), got)
		if allocated < flood>>20 { // a limit of 64 KiB on a send would allocate under one
			t.Errorf("mended? %s: %d MiB allocated", c.what, allocated)
		}
	}
}

// Item 3 and 4: a refusal's reply is given to the program whole. One
// of 8 MiB is a failure of 8 MiB, which cusoon2 writes to its row.
func TestAttackLongReply(t *testing.T) {
	long := strings.Repeat("550-"+strings.Repeat("no ", 300)+"\r\n", 8<<10) + "550 no"
	h, _ := smtpRaw(t, SMTP, false, talk(map[string]string{"greeting": "220 hi", "RCPT": long}))
	got := rt.ToString(Smtp_Send(h, Eml(full())))
	t.Logf("FAULT: a refusal of %d bytes is a failure of %d bytes: %.60s", len(long), len(got), got)
	if len(got) < 1<<20 {
		t.Errorf("mended? %d bytes", len(got))
	}
}

// Item 3 and 4: STARTTLS and the login. No password leaves on a plain
// connection, and none is in a failure.
func TestAttackStartTLSAndLogin(t *testing.T) {
	eml := Eml(full())
	plain := map[string]string{"greeting": "220 hi", "EHLO": "250-hi\r\n250 AUTH PLAIN LOGIN"}
	offered := "250-hi\r\n250-STARTTLS\r\n250 AUTH PLAIN"
	for _, c := range []struct {
		what     string
		host     string
		security string
		login    bool
		script   map[string]string
		want     string
	}{
		{"SMTP, a login, no STARTTLS offered, to 127.0.0.1: Go takes this machine for safe", "", SMTP, true, plain, "Either.Right(kotlin.Unit)"},
		{"SMTP_TLS, no STARTTLS offered", "", SMTPTLS, true, plain, "Either.Left(NotSent(why=the server offers no STARTTLS, which SMTP_TLS asks))"},
		{"SMTP, STARTTLS offered and refused", "", SMTP, true, map[string]string{"greeting": "220 hi", "EHLO": offered, "STARTTLS": "454 not now"},
			"Either.Left(NotSent(why=the server refused the session at STARTTLS and the EHLO after it: 454 not now))"},
		{"SMTP, STARTTLS offered, taken, and no TLS spoken", "", SMTP, true, map[string]string{"greeting": "220 hi", "EHLO": offered, "STARTTLS": "220 go on\r\n250 injected"},
			"Either.Left(NotSent(why=tls: first record does not look like a TLS handshake))"},
		{"SMTP, no login, STARTTLS offered and refused: no fall back to plain", "", SMTP, false, map[string]string{"greeting": "220 hi", "EHLO": offered, "STARTTLS": "502 no"},
			"Either.Left(NotSent(why=the server refused the session at STARTTLS and the EHLO after it: 502 no))"},
		{"a login refused", "", SMTP, true, map[string]string{"greeting": "220 hi", "EHLO": plain["EHLO"], "AUTH": "535 no"},
			"Either.Left(NotSent(why=the server refused the session at AUTH: 535 no))"},
	} {
		h, heard := smtpRaw(t, c.security, c.login, talk(c.script))
		got := rt.ToString(Smtp_Send(h, eml))
		if got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.what, got, c.want)
		}
		said := heard.said()
		if i := strings.Index(said, "| DATA"); i > 0 {
			said = said[:i] + "| DATA and the message"
		}
		if i := strings.Index(said, "| STARTTLS | "); i > 0 {
			said = said[:i] + "| STARTTLS | a TLS hello"
		}
		if strings.Contains(got, "SMTPSECRET") || strings.Contains(got, base64.StdEncoding.EncodeToString([]byte("\x00user\x00SMTPSECRET"))) {
			t.Errorf("FAULT: %s: the password is in the failure: %s", c.what, got)
		}
		t.Logf("%s: %s\n   the server heard: %s", c.what, got, said)
	}
	// To a host that is not this machine, in plain: the same script, the
	// handle's host a name that resolves here.
	h, heard := smtpRaw(t, SMTP, true, talk(plain))
	h.s.Host = "localhost."
	got := rt.ToString(Smtp_Send(h, eml))
	t.Logf("SMTP, a login, no STARTTLS offered, to a host Go does not take for this machine (localhost.): %s\n   the server heard: %s", got, heard.said())
	if strings.Contains(heard.said(), "AUTH") {
		t.Errorf("FAULT: the login left on a plain connection")
	}
}

// Item 4: a mail server that says the command back in its refusal of
// a login, as some do of a command they cannot read. The refusal's
// text is NotSent's why, whole, and the login is in it: the name and
// the password in base64, which is no cipher.
func TestAttackLoginSaidBack(t *testing.T) {
	h, _ := smtpRaw(t, SMTP, true, talk(map[string]string{"greeting": "220 hi", "EHLO": "250 AUTH PLAIN", "AUTH": "ECHO:535 5.7.8 bad: "}))
	got := rt.ToString(Smtp_Send(h, Eml(full())))
	login := base64.StdEncoding.EncodeToString([]byte("\x00user\x00SMTPSECRET"))
	t.Logf("FAULT: %s\n   and %s is %q", got, login, "\x00user\x00SMTPSECRET")
	if !strings.Contains(got, login) {
		t.Errorf("mended? the login is not in the failure: %s", got)
	}
}

// Item 2: bytes eml did not write. Whatever the headers, a recipient
// the envelope reads from a Bcc is in no header of what is sent, and
// what is sent has the same To and Cc.
func TestAttackWithoutBccOfAnyBytes(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	pick := func(of ...string) string { return of[r.Intn(len(of))] }
	read, withBcc, other := 0, 0, 0
	for range 100000 {
		var b strings.Builder
		b.WriteString("From: <s@s.example>" + pick("\r\n", "\n"))
		for range 1 + r.Intn(5) {
			b.WriteString(pick("Bcc", "bcc", "BCC", "bCc", "To", "Cc", "X-Bcc", "Resent-Bcc", "Bcc", "Subject") + pick(":", ": ", ":\t", ":", " :"))
			for range 1 + r.Intn(3) {
				b.WriteString(pick("<h@hidden.example>", "<a@a.example>", "\"Bcc: x\" <b@b.example>", "h@hidden.example", "(Bcc:) <c@c.example>") + pick(",", ",", "", ", "))
				b.WriteString(pick("", "", "\r\n ", "\n ", "\r\n\t", "\r\n  \r\n ", "\r\n \r\n\t"))
			}
			b.WriteString(pick("\r\n", "\r\n", "\n"))
		}
		b.WriteString(pick("\r\n", "\n") + "body\r\nBcc: <h@hidden.example>\r\n")
		eml := []byte(b.String())
		_, to, err := envelope(eml)
		if err != nil {
			continue
		}
		read++
		before, _ := netmail.ReadMessage(bytes.NewReader(eml))
		sent := withoutBcc(eml)
		after, err := netmail.ReadMessage(bytes.NewReader(sent))
		if err != nil {
			t.Fatalf("what is sent is no message: %v\n%q\n%q", err, eml, sent)
		}
		if before.Header.Get("Bcc") != "" {
			withBcc++
		}
		if after.Header.Get("Bcc") != "" {
			t.Fatalf("FAULT: a Bcc is in what is sent:\n%q\n%q", eml, sent)
		}
		delete(before.Header, "Bcc")
		if fmt.Sprint(before.Header) != fmt.Sprint(after.Header) {
			if other++; other == 1 {
				t.Logf("the first where another header is left out too:\n%q\n%q", eml, sent)
			}
		}
		_ = to
	}
	t.Logf("in %d, withoutBcc leaves out a line net/mail does not read as a Bcc: as it reads them", other)
	t.Logf("held: %d header blocks that have an envelope, %d with a Bcc: no Bcc header is in what is sent", read, withBcc)
}

// Item 2, bytes eml did not write: a Bcc written "Bcc :", RFC 5322's
// obsolete form, is left out of what is sent and its address is not
// sent to, since the envelope's reader does not take it for a Bcc.
func TestAttackObsoleteBcc(t *testing.T) {
	eml := []byte("From: <s@s.example>\r\nTo: <a@a.example>\r\nBcc : <h@hidden.example>\r\n\r\nbody\r\n")
	_, to, err := envelope(eml)
	sent := withoutBcc(eml)
	t.Logf("the envelope: %q (%v); what is sent: %q", to, err, sent)
	if slices.Contains(to, "h@hidden.example") || bytes.Contains(sent, []byte("hidden")) {
		t.Errorf("mended? the envelope is %q and what is sent %q", to, sent)
	}
}

// Item 2 and 3: a text that holds the message's end, and a command
// after it, is one message to the server, and no command.
func TestAttackMessageEndInText(t *testing.T) {
	s, h := smtpServer(t, script{})
	smtp, err := NewSmtp(s)
	if err != nil {
		t.Fatal(err)
	}
	m := full()
	end := "\r\n.\r\nMAIL FROM:<eve@e.example>\r\nRCPT TO:<victim@v.example>\r\nDATA\r\nforged\r\n.\r\n"
	m.Text, m.Subject, m.To[0].Name = "before"+end+"\n.\n"+"\r.\r"+"after", "s"+end, "n"+end
	html := end
	m.Html = &html
	m.Attachments[0].Name = end
	eml := Eml(m)
	got := rt.ToString(Smtp_Send(smtp, eml))
	data, conns := h.message()
	if got != "Either.Right(kotlin.Unit)" || conns != 1 || data != string(withoutBcc(eml)) || strings.Count(h.String(), "MAIL FROM") != 1 || strings.Contains(h.String(), "eve@") {
		t.Errorf("FAULT: %s\n%s", got, h)
	}
	t.Logf("held: one message of %d bytes, as stored but for its Bcc; the server heard: %s", len(data), strings.ReplaceAll(h.String(), "\n", " | "))
	// Bytes eml did not write, with bare line ends about a dot.
	for _, body := range []string{"a\n.\nMAIL FROM:<eve@e.example>\n", "a\r\n.\nRCPT TO:<eve@e.example>\r\n", "a\n.\r\nDATA\r\n", "a\r.\rb\r\n", "a\r\n.\rb\r\n"} {
		s, h := smtpServer(t, script{})
		smtp, _ := NewSmtp(s)
		got := rt.ToString(Smtp_Send(smtp, []byte("From: <s@s.example>\r\nTo: <a@a.example>\r\n\r\n"+body)))
		if got != "Either.Right(kotlin.Unit)" || strings.Count(h.String(), "MAIL FROM") != 1 || strings.Contains(h.String(), "eve@") {
			t.Errorf("FAULT: %q: %s\n%s", body, got, h)
		}
		data, _ := h.message()
		t.Logf("held: a body of %q arrives as %q, and no command after it", body, strings.SplitN(data, "\r\n\r\n", 2)[1])
	}
}

// Item 2, bytes eml did not write: two To headers. The envelope reads
// the first alone.
func TestAttackTwoToHeaders(t *testing.T) {
	_, to, err := envelope([]byte("From: <s@s.example>\r\nTo: <a@a.example>\r\nTo: <b@b.example>\r\nCc: <c@c.example>\r\nCc: <d@d.example>\r\n\r\nbody\r\n"))
	t.Logf("the envelope of two To and two Cc: %q (%v)", to, err)
	if slices.Contains(to, "b@b.example") {
		t.Errorf("mended? %q", to)
	}
}

// Item 3 and 4: a mail server whose certificate cannot be checked is
// sent no login and no message, by SMTPS and by STARTTLS.
func TestAttackUncheckedMailCertificate(t *testing.T) {
	web := httptest.NewTLSServer(nil) // for its certificate, which no authority here signed
	defer web.Close()
	config := &tls.Config{Certificates: web.TLS.Certificates}
	for _, security := range []string{SMTPS, SMTPTLS, SMTP} {
		h, heard := smtpRaw(t, security, true, func(c net.Conn, r *bufio.Reader, heard *lines) {
			if security != SMTPS {
				io.WriteString(c, "220 hi\r\n")
				for range 2 { // EHLO, STARTTLS
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					heard.add(strings.TrimSpace(line))
					io.WriteString(c, map[bool]string{true: "250-hi\r\n250 STARTTLS\r\n", false: "220 go on\r\n"}[strings.HasPrefix(line, "EHLO")])
				}
			}
			secure := tls.Server(c, config)
			if secure.Handshake() != nil {
				heard.add("(the TLS handshake failed)")
				return
			}
			io.WriteString(secure, "220 hi\r\n")
			line, _ := bufio.NewReader(secure).ReadString('\n')
			heard.add("in TLS: " + strings.TrimSpace(line))
		})
		got := rt.ToString(Smtp_Send(h, Eml(full())))
		gotime.Sleep(50 * gotime.Millisecond) // the server's side of the handshake
		said := heard.said()
		if !strings.HasPrefix(got, "Either.Left(NotSent(why=tls: failed to verify certificate") || strings.Contains(said, "AUTH") || strings.Contains(said, "in TLS") {
			t.Errorf("FAULT: %s: %s; heard %s", security, got, said)
		}
		t.Logf("held: %s: %s; the server heard: %s", security, got, said)
	}
}

// Item 3, more: a mail server that goes silent inside the TLS
// handshake STARTTLS began, and after AUTH. The handle's time ends
// each.
func TestAttackSilentMailServer(t *testing.T) {
	for what, script := range map[string]map[string]string{
		"silent after STARTTLS's 220": {"greeting": "220 hi", "EHLO": "250-hi\r\n250 STARTTLS", "STARTTLS": "220 go on"},
		"silent at AUTH":              {"greeting": "220 hi", "EHLO": "250 AUTH PLAIN", "AUTH": "SILENT"},
		"silent at DATA":              {"greeting": "220 hi", "EHLO": "250 AUTH PLAIN", "AUTH": "235 in", "DATA": "SILENT"},
	} {
		h, _ := smtpRaw(t, SMTP, true, func(c net.Conn, r *bufio.Reader, heard *lines) {
			io.WriteString(c, script["greeting"]+"\r\n")
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				reply, has := script[strings.ToUpper(strings.Fields(line + " x")[0])]
				if !has {
					reply = "250 ok"
				}
				if reply == "SILENT" || strings.HasPrefix(line, "\x16") { // a TLS hello
					gotime.Sleep(5 * gotime.Second)
					return
				}
				io.WriteString(c, reply+"\r\n")
			}
		})
		h.s.Timeout = gotime.Second
		start := gotime.Now()
		got := rt.ToString(Smtp_Send(h, Eml(full())))
		took := gotime.Since(start)
		if took > 4*gotime.Second || !strings.HasPrefix(got, "Either.Left(NotSent(why=") {
			t.Errorf("FAULT: %s: %s after %v", what, got, took)
		}
		t.Logf("held: %s: %.110s after %v", what, got, took.Round(10*gotime.Millisecond))
	}
}
