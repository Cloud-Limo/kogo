package mail

import (
	"io"
	"log"
	"net"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	gotime "time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/prelude/kogo/mail/smtptest"
	"github.com/Cloud-Limo/kogo/rt"
)

// A script is how the test's server misbehaves: smtptest.Script's at
// and do.
type script struct{ at, do string }

// heard is what the server was sent.
type heard struct{ *smtptest.Server }

// String is every command the server heard, a line each.
func (h heard) String() string {
	var all []string
	for _, c := range h.Heard() {
		all = append(all, c.Commands...)
	}
	return strings.Join(all, "\n")
}

// message is the last message the server read, and its connections.
func (h heard) message() (data string, conns int) {
	all := h.Heard()
	for _, c := range all {
		if c.Data != "" {
			data = c.Data
		}
	}
	return data, len(all)
}

// smtpServer starts a local server that plays sc to each connection,
// and gives the handle's values for it, with a login, and what it
// heard.
func smtpServer(t *testing.T, sc script) (Server, heard) {
	t.Helper()
	s, err := smtptest.Start(func() smtptest.Script { return smtptest.Script{At: sc.at, Do: sc.do} })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	user, password := "user", "secret"
	return Server{Host: "127.0.0.1", Port: s.Port, Security: SMTP,
		Username: &user, Password: &password, Timeout: 2 * gotime.Second}, heard{s}
}

// The DATA is the stored bytes with the Bcc header left out, its
// folded line too, and the envelope has every recipient.
func TestSendBcc(t *testing.T) {
	s, h := smtpServer(t, script{})
	m := full()
	m.Bcc = kogo.List[Address]{{Address: "audit@shop.example"}, {Name: "Desk", Address: "desk@shop.example"}}
	eml := string(Eml(m))
	bcc := "Bcc: <audit@shop.example>,\r\n \"Desk\" <desk@shop.example>\r\n"
	if !strings.Contains(eml, bcc) {
		t.Fatalf("the message's Bcc is not %q:\n%s", bcc, eml)
	}
	smtp, err := NewSmtp(s)
	if err != nil {
		t.Fatal(err)
	}
	if got := rt.ToString(Smtp_Send(smtp, kogo.ByteArray(eml))); got != "Either.Right(kotlin.Unit)" {
		t.Fatalf("send gave %s", got)
	}
	if data, _ := h.message(); data != strings.Replace(eml, bcc, "", 1) {
		t.Errorf("the DATA sent is\n%q\nfor\n%q", data, eml)
	}
	want := []string{"EHLO localhost", "AUTH PLAIN AHVzZXIAc2VjcmV0", "MAIL FROM:<shop@shop.example>",
		"RCPT TO:<ann@a.example>", "RCPT TO:<zoe@a.example>", "RCPT TO:<long@a.example>",
		"RCPT TO:<audit@shop.example>", "RCPT TO:<desk@shop.example>", "DATA", "QUIT"}
	if got := h.String(); got != strings.Join(want, "\n") {
		t.Errorf("the server heard\n%s", got)
	}
}

// Each Bcc header goes, whatever its case or folding, and every other
// byte stays, a Bcc line in the body included.
func TestWithoutBcc(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"From: <a@a.example>\r\nbcc: <b@a.example>,\r\n\t<c@a.example>\r\nTo: <d@a.example>\r\n\r\nhi\r\n",
			"From: <a@a.example>\r\nTo: <d@a.example>\r\n\r\nhi\r\n"},
		{"Bcc: <b@a.example>\nTo: <d@a.example>\nBCC : <c@a.example>\n \t<e@a.example>\n\nBcc: body\n",
			"To: <d@a.example>\n\nBcc: body\n"},
		{"To: <d@a.example>\r\nBccx: kept\r\n\r\n", "To: <d@a.example>\r\nBccx: kept\r\n\r\n"},
	} {
		if got := string(withoutBcc([]byte(c.in))); got != c.want {
			t.Errorf("withoutBcc(%q) is %q, not %q", c.in, got, c.want)
		}
	}
}

// A failure says how far the send got: a 4xx or 5xx reply to MAIL,
// RCPT, DATA or the message's end is Refused, with its code and text;
// one before the envelope refuses the session and is NotSent, its code
// and text in why, and HELO's where EHLO's was refused; at AUTH the
// code alone, since a server may say the login back. Any other
// failure before the message's end is written is NotSent, and after it
// Unknown. A server that never answers is ended by the handle's
// timeout. A server's bytes that are no UTF-8 are U+FFFD in the words.
func TestSendFailure(t *testing.T) {
	for _, c := range []struct {
		sc   script
		want string
	}{
		{script{"greeting", "554 5.3.2 not now"}, "NotSent(why=the server refused the session at the greeting: 554 5.3.2 not now)"},
		{script{"greeting", "421 4.3.2 busy"}, "NotSent(why=the server refused the session at the greeting: 421 4.3.2 busy)"},
		{script{"EHLO", "550 no"}, "NotSent(why=the server refused the session at EHLO and HELO: 550 no)"},
		{script{"AUTH", "535 5.7.8 bad login"}, "NotSent(why=the server refused the session at AUTH: 535)"},
		{script{"AUTH", "535 5.7.8 bad: AUTH PLAIN AHVzZXIAc2VjcmV0"}, "NotSent(why=the server refused the session at AUTH: 535)"},
		{script{"AUTH", "250 AUTH PLAIN AHVzZXIAc2VjcmV0"}, "NotSent(why=the server refused the session at AUTH: 250)"},
		{script{"AUTH", "AUTH PLAIN AHVzZXIAc2VjcmV0"}, "NotSent(why=the server's answer to AUTH is no SMTP reply)"},
		{script{"STARTTLS", "454 4.7.0 no TLS"}, "NotSent(why=the server refused the session at STARTTLS and the EHLO after it: 454 4.7.0 no TLS)"},
		{script{"MAIL FROM", "451 4.3.0 try later"}, "Refused(code=451, reply=4.3.0 try later)"},
		{script{"RCPT TO", "550 5.1.1 no such user"}, "Refused(code=550, reply=5.1.1 no such user)"},
		{script{"DATA", "554 no"}, "Refused(code=554, reply=no)"},
		{script{"end", "552 5.3.4 too big"}, "Refused(code=552, reply=5.3.4 too big)"},
		{script{"greeting", "554 refus\xe9"}, "NotSent(why=the server refused the session at the greeting: 554 refus\uFFFD)"}, // bytes that are no UTF-8
		{script{"RCPT TO", "550 bo\xeete inconnue"}, "Refused(code=550, reply=bo\uFFFDte inconnue)"},
		{script{"greeting", "hang up"}, "NotSent(why=EOF)"},
		{script{"EHLO", "hang up"}, "NotSent(why=EOF)"},
		{script{"AUTH", "hang up"}, "NotSent(why=EOF)"},
		{script{"MAIL FROM", "hang up"}, "NotSent(why=EOF)"},
		{script{"RCPT TO", "hang up"}, "NotSent(why=EOF)"},
		{script{"DATA", "hang up"}, "NotSent(why=EOF)"},
		{script{"end", "hang up"}, "Unknown(why=EOF)"},
		{script{"greeting", "silent"}, "NotSent(why=read tcp"},
		{script{"RCPT TO", "silent"}, "NotSent(why=read tcp"},
		{script{"body", "silent"}, "NotSent(why=write tcp"},
		{script{"end", "silent"}, "Unknown(why=read tcp"},
	} {
		s, h := smtpServer(t, c.sc)
		s.Timeout = 200 * gotime.Millisecond
		smtp, err := NewSmtp(s)
		if err != nil {
			t.Fatal(err)
		}
		m := full()
		if c.sc.at == "body" {
			m.Text = strings.Repeat("x", 16<<20) // past loopback's socket buffers
		}
		eml := Eml(m)
		start := gotime.Now()
		got := rt.ToString(Smtp_Send(smtp, eml))
		if !strings.HasPrefix(got, "Either.Left("+c.want) || strings.Contains(c.want, " tcp") && !strings.HasSuffix(got, "i/o timeout))") {
			t.Errorf("%s at %s: send gave %s, not %s", c.sc.do, c.sc.at, got, c.want)
		}
		if took := gotime.Since(start); took > gotime.Second {
			t.Errorf("%s at %s: send took %s, past its timeout", c.sc.do, c.sc.at, took)
		}
		if c.sc.at == "EHLO" && strings.HasPrefix(c.sc.do, "5") && !slices.Contains(strings.Split(h.String(), "\n"), "HELO localhost") {
			t.Errorf("%s at %s: the server heard no HELO", c.sc.do, c.sc.at)
		}
		if c.sc.at == "end" && c.sc.do != "silent" && !slices.Contains(strings.Split(h.String(), "\n"), "DATA") {
			t.Errorf("%s at %s: the server heard no DATA", c.sc.do, c.sc.at)
		}
	}
}

// A send that cannot begin is NotSent: no server at the port, bytes
// that name no recipient, which reach no server, and SMTP_TLS where
// the server offers no STARTTLS.
func TestSendNotSent(t *testing.T) {
	s, h := smtpServer(t, script{})
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := s
	closed.Port = l.Addr().(*net.TCPAddr).Port
	l.Close()
	tls := s
	tls.Security = SMTPTLS
	none := full()
	none.To, none.Cc, none.Bcc = nil, nil, nil
	for _, c := range []struct {
		s    Server
		eml  []byte
		want string
	}{
		{closed, Eml(full()), "connection refused"},
		{s, Eml(none), "the bytes are no message to send: it has no recipient in To, Cc or Bcc"},
		{s, []byte("no headers"), "the bytes are no message to send: "},
		{s, []byte("From: <s@s.example>\r\nTo: <a@a.example>\r\nBCC : <h@h.example>\r\n\r\nhi"), "it has a second Bcc header, or one with a space before its colon"},
		{s, []byte("From: <s@s.example>\r\nTo: <a@a.example>\r\nto: <b@b.example>\r\n\r\nhi"), "it has a second To header"},
		{s, []byte("From: <s@s.example>\r\nTo: <a@a.example>\r\nCc: <c@c.example>\r\nCc: <d@d.example>\r\n\r\nhi"), "it has a second Cc header"},
		{s, []byte("From: undisclosed:;\r\nTo: <a@a.example>\r\n\r\nhi"), "its From names no address"},
		{tls, Eml(full()), "the server offers no STARTTLS, which SMTP_TLS asks"},
	} {
		smtp, err := NewSmtp(c.s)
		if err != nil {
			t.Fatal(err)
		}
		if got := rt.ToString(Smtp_Send(smtp, c.eml)); !strings.HasPrefix(got, "Either.Left(NotSent(why=") || !strings.Contains(got, c.want) {
			t.Errorf("send gave %s, not NotSent for %q", got, c.want)
		}
	}
	if _, conns := h.message(); conns != 1 {
		t.Errorf("the server had %d connections, not the SMTP_TLS send's alone", conns)
	}
}

// One send reads 64 KiB of what the server says and no more, all its
// replies and a TLS handshake counted together.
func TestSendReadsABoundedReply(t *testing.T) {
	const why = "why=the server said more than 64 KiB)"
	for _, c := range []struct {
		sc   script
		want string
	}{
		{script{"greeting", strings.Repeat("a", 64<<10)}, "NotSent(" + why},
		{script{"EHLO", strings.Repeat("250-a\r\n", 9360) + "250 a"}, "NotSent(" + why}, // under 64 KiB, but for the greeting
		{script{"RCPT TO", strings.Repeat("550-a\r\n", 10000) + "550 a"}, "NotSent(" + why},
		{script{"end", strings.Repeat("250-a\r\n", 10000) + "250 a"}, "Unknown(" + why},
	} {
		s, _ := smtpServer(t, c.sc)
		smtp, _ := NewSmtp(s)
		if got := rt.ToString(Smtp_Send(smtp, Eml(full()))); got != "Either.Left("+c.want+")" {
			t.Errorf("at %s: send gave %.200s, not %s", c.sc.at, got, c.want)
		}
	}
	web := httptest.NewUnstartedServer(nil)
	web.Config.ErrorLog = log.New(io.Discard, "", 0) // its handshake fails
	web.StartTLS()
	defer web.Close()
	chain := &web.TLS.Certificates[0].Certificate
	*chain = slices.Repeat(*chain, 200) // a certificate message past the limit
	smtp, _ := NewSmtp(Server{Host: "127.0.0.1", Port: web.Listener.Addr().(*net.TCPAddr).Port, Security: SMTPS, Timeout: 2 * gotime.Second})
	if got := rt.ToString(Smtp_Send(smtp, Eml(full()))); got != "Either.Left(NotSent("+why+")" {
		t.Errorf("in a TLS handshake: send gave %.200s", got)
	}
}

// A failure's text is cut at 4 KiB, at a whole character, and says so.
func TestSendCutsAReply(t *testing.T) {
	long := strings.Repeat("é", 10000)
	for at, want := range map[string]string{
		"RCPT TO":  "Refused(code=550, reply=x" + long[:4094] + " [cut: the first 4096 of 20001 bytes])",
		"greeting": "NotSent(why=the server refused the session at the greeting: 550 x",
	} {
		s, _ := smtpServer(t, script{at, "550 x" + long})
		smtp, _ := NewSmtp(s)
		if got := rt.ToString(Smtp_Send(smtp, Eml(full()))); !strings.HasPrefix(got, "Either.Left("+want) || len(got) > 4200 {
			t.Errorf("at %s: send gave %d bytes, %.100s", at, len(got), got)
		}
	}
}

// The constructor checks its values without the network.
func TestNewSmtp(t *testing.T) {
	user, empty := "user", ""
	good := Server{Host: "smtp.example", Port: 587, Security: SMTPTLS, Username: &user, Password: &user, Timeout: gotime.Second}
	for _, c := range []struct {
		change func(*Server)
		want   string
	}{
		{func(s *Server) { s.Host = "" }, "not a host name"},
		{func(s *Server) { s.Host = "smtp.example:587" }, "not a host name"},
		{func(s *Server) { s.Port = 0 }, "port 0 is not 1 to 65535"},
		{func(s *Server) { s.Security = "TLS" }, `security "TLS" is not SMTP, SMTP_TLS or SMTPS`},
		{func(s *Server) { s.Password = nil }, "both or neither"},
		{func(s *Server) { s.Username = &empty }, "both or neither"},
		{func(s *Server) { s.Timeout = 0 }, "states no SMTP Timeout"},
	} {
		s := good
		c.change(&s)
		if _, err := NewSmtp(s); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("NewSmtp gave %v, not %q", err, c.want)
		}
	}
	h, err := NewSmtp(good)
	if address, local := h.Local(); err != nil || local || address != "smtp.example:587" {
		t.Errorf("NewSmtp gave %v, and Local %s %v", err, address, local)
	}
	good.Host = "::1"
	h, _ = NewSmtp(good)
	if address, local := h.Local(); !local || address != "[::1]:587" {
		t.Errorf("Local gave %s %v", address, local)
	}
}

// A handle bound to a call sends no longer than the call has.
func TestSendEndsWithItsCall(t *testing.T) {
	s, _ := smtpServer(t, script{"greeting", "silent"})
	s.Timeout = 5 * gotime.Second
	smtp, err := NewSmtp(s)
	if err != nil {
		t.Fatal(err)
	}
	start := gotime.Now()
	bound := kogo.For(smtp, kogo.Call{By: start.Add(200 * gotime.Millisecond)})
	got := rt.ToString(Smtp_Send(bound, Eml(full())))
	if took := gotime.Since(start); !strings.Contains(got, "i/o timeout") || took > gotime.Second {
		t.Errorf("a send of a call with 200 ms left gives %s after %v", got, took)
	}
}
