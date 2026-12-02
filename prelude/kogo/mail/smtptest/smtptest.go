// Package smtptest is an SMTP server on this machine that plays a
// script, one a conversation, and keeps what each was sent: the
// binding's own tests talk to it, and so does a Kogo test's stand-in
// for an Smtp (prelude/kogo/test), so that both meet one server.
package smtptest

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
)

// Stages names where a test's Script may act: the greeting, each
// command, and "end" for the message's end. The binding's own tests
// also use "body", the message after DATA's 354, which no test may
// name: there the server stops reading, whatever Do says.
var Stages = []string{"greeting", "EHLO", "STARTTLS", "AUTH", "MAIL FROM", "RCPT TO", "DATA", "end"}

// A Script is how one conversation goes: at At it gives the reply Do,
// as "550 5.1.1 no such user", or with Do "hang up" closes the
// connection, or with "silent" never answers, so that the client's own
// limit ends the talk; at "body" it stops reading, whatever Do. Every
// other stage says yes, and the zero Script takes the message. Only
// with At "STARTTLS" does EHLO offer STARTTLS; a RCPT TO's script is
// the first's.
type Script struct{ At, Do string }

// Heard is what one conversation was sent: each command, the envelope
// and the message, its leading dots unstuffed.
type Heard struct {
	Commands []string
	From     string
	To       []string
	Data     string
}

// A Server plays a script for each connection it takes.
type Server struct {
	Port  int
	l     net.Listener
	next  func() Script
	done  chan struct{} // closed by Close: a silent server lets go
	conns sync.WaitGroup
	mu    sync.Mutex
	heard []*Heard
}

// Start listens on a port of 127.0.0.1 and gives each connection the
// script next gives.
func Start(next func() Script) (*Server, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{Port: l.Addr().(*net.TCPAddr).Port, l: l, next: next, done: make(chan struct{})}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			h := &Heard{}
			s.mu.Lock()
			s.heard = append(s.heard, h)
			s.mu.Unlock()
			s.conns.Add(1)
			go func() {
				defer s.conns.Done()
				defer conn.Close()
				s.converse(conn, h, next())
			}()
		}
	}()
	return s, nil
}

// Heard is what each conversation so far was sent, in the order they
// began.
func (s *Server) Heard() []Heard {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []Heard
	for _, h := range s.heard {
		all = append(all, Heard{append([]string{}, h.Commands...), h.From, append([]string{}, h.To...), h.Data})
	}
	return all
}

// Close stops listening, lets a silent conversation go, and waits for
// each to end.
func (s *Server) Close() {
	s.l.Close()
	close(s.done)
	s.conns.Wait()
}

func (s *Server) converse(conn net.Conn, h *Heard, sc Script) {
	r := bufio.NewReader(conn)
	// say gives a stage's reply, or the script's: false ends the talk.
	say := func(at, reply string) bool {
		if at == sc.At {
			switch sc.Do {
			case "hang up":
				return false
			case "silent":
				go func() { <-s.done; conn.Close() }()
				io.Copy(io.Discard, conn) // until the client gives up
				return false
			}
			reply = sc.Do
		}
		fmt.Fprintf(conn, "%s\r\n", reply)
		return true
	}
	if !say("greeting", "220 test") {
		return
	}
	rcpt := "RCPT TO"
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb, arg, _ := strings.Cut(line, ":")
		address, _, _ := strings.Cut(strings.TrimPrefix(arg, "<"), ">")
		s.mu.Lock()
		h.Commands = append(h.Commands, line)
		switch verb {
		case "MAIL FROM":
			h.From = address
		case "RCPT TO":
			h.To = append(h.To, address)
		}
		s.mu.Unlock()
		verb, _, _ = strings.Cut(verb, " ")
		ok := true
		switch verb {
		case "EHLO", "HELO":
			offer := ""
			if sc.At == "STARTTLS" {
				offer = "250-STARTTLS\r\n"
			}
			ok = say("EHLO", "250-test\r\n"+offer+"250 AUTH PLAIN")
		case "STARTTLS", "AUTH":
			ok = say(verb, map[string]string{"STARTTLS": "220 go on", "AUTH": "235 in"}[verb])
		case "MAIL":
			ok = say("MAIL FROM", "250 ok")
		case "RCPT":
			ok = say(rcpt, "250 ok")
			rcpt = "a later RCPT TO"
		case "DATA":
			if !say("DATA", "354 go on") {
				return
			}
			if sc.At == "DATA" {
				continue // refused: no message follows
			}
			if sc.At == "body" {
				<-s.done // reads no more, so the client's writes fill the buffers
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
			s.mu.Lock()
			h.Data = data.String()
			s.mu.Unlock()
			ok = say("end", "250 queued")
		case "QUIT":
			say("QUIT", "221 bye")
			return
		default:
			fmt.Fprintf(conn, "500 what\r\n")
		}
		if !ok {
			return
		}
	}
}
