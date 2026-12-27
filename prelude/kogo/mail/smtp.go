package mail

// The SMTP binding: a handle made in main, and send, which sends the
// stored bytes of a message (prelude/mail.kg).

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/Cloud-Limo/kogo/prelude/kogo"
	"github.com/Cloud-Limo/kogo/rt"
)

// A Server is what main states of the SMTP server mail goes through.
// Username and Password are its login, both or neither; no Kogo code
// sees either, and neither is ever written out.
type Server struct {
	Host     string
	Port     int
	Security string        // SMTP, SMTP_TLS or SMTPS
	Username *string       // nil for no login
	Password *string       // nil for no login
	Timeout  time.Duration // of one send, from the dial to the reply to its end
}

// Security is how a send meets TLS: SMTP takes STARTTLS where the
// server offers it, SMTP_TLS refuses a server that does not, and SMTPS
// speaks TLS from the first byte.
const (
	SMTP    = "SMTP"
	SMTPTLS = "SMTP_TLS"
	SMTPS   = "SMTPS"
)

// An Smtp is a handle for one server.
type Smtp struct {
	s      Server
	serves kogo.Call // the call it is made for, none as main makes it
}

// For is h for one call (kogo.For): a send ends at that call's time
// where its own Timeout is longer.
func (h Smtp) For(c kogo.Call) any { h.serves = c; return h }

// NewSmtp makes a handle. It checks what it is given and touches no
// network.
func NewSmtp(s Server) (Smtp, error) {
	switch {
	case s.Host == "" || strings.ContainsAny(s.Host, " \t\r\n/@[]") || strings.Count(s.Host, ":") == 1:
		return Smtp{}, fmt.Errorf("kogo.mail: the SMTP host %q is not a host name or an address, with no port", s.Host)
	case s.Port < 1 || s.Port > 65535:
		return Smtp{}, fmt.Errorf("kogo.mail: %s's SMTP port %d is not 1 to 65535", s.Host, s.Port)
	case s.Security != SMTP && s.Security != SMTPTLS && s.Security != SMTPS:
		return Smtp{}, fmt.Errorf("kogo.mail: %s's SMTP security %q is not SMTP, SMTP_TLS or SMTPS", s.Host, s.Security)
	case (s.Username == nil) != (s.Password == nil) || s.Username != nil && *s.Username == "":
		return Smtp{}, fmt.Errorf("kogo.mail: %s's SMTP login is a username and a password, both or neither", s.Host)
	case s.Timeout <= 0:
		return Smtp{}, fmt.Errorf("kogo.mail: %s states no SMTP Timeout, the longest one send may take", s.Host)
	}
	return Smtp{s: s}, nil
}

// Local says whether the handle's server is on this machine, as
// khttp.Http's does, for the test runner (prelude/kogo/test, Reaching).
func (h Smtp) Local() (address string, local bool) {
	if h.s.Host == "" {
		return "", true // Go's zero Smtp, which reaches nothing
	}
	ip := net.ParseIP(h.s.Host)
	return net.JoinHostPort(h.s.Host, strconv.Itoa(h.s.Port)), h.s.Host == "localhost" || ip != nil && ip.IsLoopback()
}

// AtStandIn is the handle like h in its login and its time limit, to
// a test's stand-in at port on 127.0.0.1, in plain SMTP, since a
// stand-in has no certificate (prelude/kogo/test).
func (h Smtp) AtStandIn(port int) Smtp {
	s := h.s
	s.Host, s.Port, s.Security = "127.0.0.1", port, SMTP
	return Smtp{s: s}
}

// SmtpFailure is prelude/mail.kg's, written here as the emitter would
// write it.
type SmtpFailure interface{}

type SmtpFailure_NotSent struct {
	_   struct{} `kogo:"NotSent"`
	Why string   `kogo:"why"`
}

type SmtpFailure_Unknown struct {
	_   struct{} `kogo:"Unknown"`
	Why string   `kogo:"why"`
}

type SmtpFailure_Refused struct {
	_     struct{} `kogo:"Refused"`
	Code  int32    `kogo:"code"`
	Reply string   `kogo:"reply"`
}

// Smtp_Send sends a message's bytes once: from its From, to each of
// its To, Cc and Bcc, and with its Bcc header left out of the DATA.
func Smtp_Send(this Smtp, eml kogo.ByteArray) kogo.Either[SmtpFailure, rt.Unit] {
	if f := this.send(eml); f != nil {
		return kogo.Either_Left[SmtpFailure]{Value: f}
	}
	return kogo.Either_Right[rt.Unit]{Value: rt.Unit{}}
}

// send sorts a failure by how far it got: a 4xx or 5xx reply to MAIL
// FROM, a RCPT TO, DATA or the message's end is Refused; one before
// the envelope refuses the session, and converse words it so that it
// is NotSent, as is any other failure before the message's end is
// written, since no server delivers a message whose end it has not
// read; after it, Unknown, since the server may have read the end and
// taken it.
func (h Smtp) send(eml []byte) SmtpFailure {
	from, to, err := envelope(eml)
	if err != nil {
		return SmtpFailure_NotSent{Why: asText("the bytes are no message to send: " + err.Error())}
	}
	data, c, err := h.converse(from, to)
	ended := false // whether the message's end may have left
	if err == nil {
		// Dot-stuffing keeps the body from writing the end, so a
		// failed Write is NotSent; only Close writes the end.
		if _, err = data.Write(withoutBcc(eml)); err == nil {
			ended = true
			err = data.Close() // the message's end, and its reply
		}
		if err == nil {
			c.Quit() // the message is taken: a QUIT that fails changes nothing
		}
		c.Close()
	}
	var reply *textproto.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &reply) && reply.Code >= 400 && reply.Code < 600:
		return SmtpFailure_Refused{Code: int32(reply.Code), Reply: asText(reply.Msg)}
	case !ended:
		return SmtpFailure_NotSent{Why: asText(err.Error())}
	}
	return SmtpFailure_Unknown{Why: asText(err.Error())}
}

// asText gives a failure's words as a String holds them: a server's
// bytes, or the message's, that are no UTF-8 are U+FFFD, and past 4 KiB
// they are cut, at a whole character, with a mark that says so.
func asText(words string) string {
	words = strings.ToValidUTF8(words, "\uFFFD")
	if len(words) > 4<<10 {
		return fmt.Sprintf("%s [cut: the first 4096 of %d bytes]", strings.ToValidUTF8(words[:4<<10], ""), len(words))
	}
	return words
}

// A bounded connection fails a read once left bytes have been read. It
// is under the TLS, so a handshake counts too.
type bounded struct {
	net.Conn
	left int
}

func (b *bounded) Read(p []byte) (int, error) {
	if b.left == 0 {
		return 0, errors.New("the server said more than 64 KiB")
	}
	n, err := b.Conn.Read(p[:min(len(p), b.left)])
	b.left -= n
	return n, err
}

// converse connects, greets, logs in and names the envelope, under a
// deadline and a limit of bytes read on the whole send, since net/smtp
// takes neither, and gives the writer of DATA once the server has taken
// it.
func (h Smtp) converse(from string, to []string) (data io.WriteCloser, c *smtp.Client, err error) {
	deadline := h.serves.Within(h.s.Timeout)
	conn, err := (&net.Dialer{Deadline: deadline}).Dial("tcp", net.JoinHostPort(h.s.Host, strconv.Itoa(h.s.Port)))
	if err != nil {
		return nil, nil, err
	}
	conn.SetDeadline(deadline)
	conn = &bounded{conn, 64 << 10}
	tlsConfig := &tls.Config{ServerName: h.s.Host}
	if h.s.Security == SMTPS {
		conn = tls.Client(conn, tlsConfig)
	}
	client, err := smtp.NewClient(conn, h.s.Host)
	if err != nil {
		conn.Close()
		return nil, nil, session("the greeting", err)
	}
	defer func() {
		if err != nil {
			client.Close()
		}
	}()
	c = client
	if err = c.Hello("localhost"); err != nil { // HELO's reply, where EHLO's was refused
		return nil, nil, session("EHLO and HELO", err)
	}
	if offered, _ := c.Extension("STARTTLS"); offered && h.s.Security != SMTPS {
		if err = c.StartTLS(tlsConfig); err != nil {
			return nil, nil, session("STARTTLS and the EHLO after it", err)
		}
	} else if h.s.Security == SMTPTLS {
		return nil, nil, errors.New("the server offers no STARTTLS, which SMTP_TLS asks")
	}
	if h.s.Username != nil {
		if err = c.Auth(smtp.PlainAuth("", *h.s.Username, *h.s.Password, h.s.Host)); err != nil {
			return nil, nil, login(err)
		}
	}
	if err = c.Mail(from); err != nil {
		return nil, nil, err
	}
	for _, r := range to {
		if err = c.Rcpt(r); err != nil {
			return nil, nil, err
		}
	}
	w, err := c.Data()
	if err != nil {
		return nil, nil, err
	}
	return w, c, nil
}

// session words a 4xx or 5xx reply before the envelope as an error
// that is no reply, so send answers it NotSent: it refuses the session,
// a login say, and not the message. Any other error is as it was.
func session(at string, err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) && reply.Code >= 400 && reply.Code < 600 {
		return fmt.Errorf("the server refused the session at %s: %d %s", at, reply.Code, reply.Msg)
	}
	return err
}

// login words a failure at AUTH: of a reply its code alone, and of a
// line that is no reply nothing, since a server may say the command
// back in either, and the name and password with it.
func login(err error) error {
	var reply *textproto.Error
	var garbled textproto.ProtocolError
	switch {
	case errors.As(err, &reply):
		return fmt.Errorf("the server refused the session at AUTH: %d", reply.Code)
	case errors.As(err, &garbled):
		return errors.New("the server's answer to AUTH is no SMTP reply")
	}
	return err
}

// envelope reads the sender from the From header and the recipients
// from To, Cc and Bcc. The bytes may be a row's from before Kogo, so
// net/mail reads them, and one it cannot read is no panic. AddressList
// sees neither a "Bcc :" nor a second header of a name, so either is an
// error, and no recipient is dropped unsaid.
func envelope(eml []byte) (from string, to []string, err error) {
	m, err := mail.ReadMessage(bytes.NewReader(eml))
	if err != nil {
		return "", nil, err
	}
	senders, err := m.Header.AddressList("From")
	if err != nil {
		return "", nil, fmt.Errorf("its From: %w", err)
	}
	if len(senders) == 0 {
		return "", nil, errors.New("its From names no address")
	}
	for _, header := range []string{"To", "Cc", "Bcc"} {
		for name, values := range m.Header {
			if strings.EqualFold(strings.TrimSpace(name), header) && (name != header || len(values) > 1) {
				return "", nil, fmt.Errorf("it has a second %s header, or one with a space before its colon", header)
			}
		}
		list, err := m.Header.AddressList(header)
		if err != nil && err != mail.ErrHeaderNotPresent {
			return "", nil, fmt.Errorf("its %s: %w", header, err)
		}
		for _, a := range list {
			to = append(to, a.Address)
		}
	}
	if len(to) == 0 {
		return "", nil, errors.New("it has no recipient in To, Cc or Bcc")
	}
	return senders[0].Address, to, nil
}

// withoutBcc is the bytes with each Bcc header, its folded lines
// included, left out; the rest is as it was, byte for byte.
func withoutBcc(eml []byte) []byte {
	var out []byte
	bcc := false
	for rest := eml; len(rest) > 0; {
		line := rest
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			line = rest[:i+1]
		}
		rest = rest[len(line):]
		if len(bytes.TrimRight(line, "\r\n")) == 0 { // the headers' end
			return append(append(out, line...), rest...)
		}
		if line[0] != ' ' && line[0] != '\t' {
			name, _, _ := bytes.Cut(line, []byte(":"))
			bcc = strings.EqualFold(strings.TrimSpace(string(name)), "Bcc")
		}
		if !bcc {
			out = append(out, line...)
		}
	}
	return out
}
