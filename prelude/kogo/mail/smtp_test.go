package mail

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	gotime "time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A script is how the test's server misbehaves: at one stage
// ("greeting", "EHLO", "AUTH", "MAIL", "RCPT", "DATA", "body" for the
// message after the 354, or "." for the message's end) it gives the
// reply do, or with do "hang up" closes the connection, or with
// "silent" never answers; "silent" at "body" also stops reading.
type script struct{ at, do string }

// heard is what the server was sent: each command, and the message.
type heard struct {
	done     chan struct{} // closed when the test ends
	mu       sync.Mutex
	commands []string
	data     string
	conns    int
}

func (h *heard) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Join(h.commands, "\n")
}

func (h *heard) message() (data string, conns int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.data, h.conns
}

// smtpServer starts a local server that plays sc, and gives the
// handle's values for it, with a login, and what it heard.
func smtpServer(t *testing.T, sc script) (Server, *heard) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	h := &heard{done: make(chan struct{})}
	t.Cleanup(func() { close(h.done) })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			h.mu.Lock()
			h.conns++
			h.mu.Unlock()
			go h.converse(conn, sc)
		}
	}()
	user, password := "user", "secret"
	return Server{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Security: SMTP,
		Username: &user, Password: &password, Timeout: 2 * gotime.Second}, h
}

func (h *heard) converse(conn net.Conn, sc script) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	// say gives a stage's reply, or the script's: false ends the talk.
	say := func(at, reply string) bool {
		if at == sc.at {
			switch sc.do {
			case "hang up":
				return false
			case "silent":
				io.Copy(io.Discard, conn) // until the client gives up
				return false
			}
			reply = sc.do
		}
		fmt.Fprintf(conn, "%s\r\n", reply)
		return true
	}
	if !say("greeting", "220 test") {
		return
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		h.mu.Lock()
		h.commands = append(h.commands, line)
		h.mu.Unlock()
		verb, _, _ := strings.Cut(line, " ")
		ok := true
		switch verb {
		case "EHLO", "HELO":
			ok = say("EHLO", "250-test\r\n250 AUTH PLAIN")
		case "AUTH":
			ok = say("AUTH", "235 in")
		case "MAIL", "RCPT":
			ok = say(verb, "250 ok")
		case "DATA":
			if !say("DATA", "354 go on") {
				return
			}
			if sc.at == "DATA" {
				continue // refused: no message follows
			}
			if sc.at == "body" {
				<-h.done // reads no more, so the client's writes fill the buffers
				return
			}
			var data strings.Builder
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if line == ".\r\n" {
					break
				}
				data.WriteString(strings.TrimPrefix(line, ".")) // a dot that leads a line is doubled
			}
			h.mu.Lock()
			h.data = data.String()
			h.mu.Unlock()
			ok = say(".", "250 queued")
		case "QUIT":
			say("QUIT", "221 bye")
			return
		default:
			ok = say("", "500 what")
		}
		if !ok {
			return
		}
	}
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
// and text in why, and HELO's where EHLO's was refused. Any other
// failure before the message's end is written is NotSent, and after it
// Unknown. A server that never answers is ended by the handle's
// timeout.
func TestSendFailure(t *testing.T) {
	for _, c := range []struct {
		sc   script
		want string
	}{
		{script{"greeting", "554 5.3.2 not now"}, "NotSent(why=the server refused the session at the greeting: 554 5.3.2 not now)"},
		{script{"greeting", "421 4.3.2 busy"}, "NotSent(why=the server refused the session at the greeting: 421 4.3.2 busy)"},
		{script{"EHLO", "550 no"}, "NotSent(why=the server refused the session at EHLO and HELO: 550 no)"},
		{script{"AUTH", "535 5.7.8 bad login"}, "NotSent(why=the server refused the session at AUTH: 535 5.7.8 bad login)"},
		{script{"MAIL", "451 4.3.0 try later"}, "Refused(code=451, reply=4.3.0 try later)"},
		{script{"RCPT", "550 5.1.1 no such user"}, "Refused(code=550, reply=5.1.1 no such user)"},
		{script{"DATA", "554 no"}, "Refused(code=554, reply=no)"},
		{script{".", "552 5.3.4 too big"}, "Refused(code=552, reply=5.3.4 too big)"},
		{script{"greeting", "hang up"}, "NotSent(why=EOF)"},
		{script{"EHLO", "hang up"}, "NotSent(why=EOF)"},
		{script{"AUTH", "hang up"}, "NotSent(why=EOF)"},
		{script{"MAIL", "hang up"}, "NotSent(why=EOF)"},
		{script{"RCPT", "hang up"}, "NotSent(why=EOF)"},
		{script{"DATA", "hang up"}, "NotSent(why=EOF)"},
		{script{".", "hang up"}, "Unknown(why=EOF)"},
		{script{"greeting", "silent"}, "NotSent(why=read tcp"},
		{script{"RCPT", "silent"}, "NotSent(why=read tcp"},
		{script{"body", "silent"}, "NotSent(why=write tcp"},
		{script{".", "silent"}, "Unknown(why=read tcp"},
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
		if c.sc.at == "." && c.sc.do != "silent" && !slices.Contains(strings.Split(h.String(), "\n"), "DATA") {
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
