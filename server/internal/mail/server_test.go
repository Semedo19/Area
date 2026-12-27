package mail_test

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// smtpServer is a small SMTP server. It records the commands it receives and
// the last message.
type smtpServer struct {
	listener net.Listener
	// cert, when set, is offered through STARTTLS.
	cert *tls.Config
	// replies are the answers to the successive RCPT TO; accepted once empty.
	mu       sync.Mutex
	replies  []string
	commands []string
	message  string
}

// certificate returns a TLS configuration for 127.0.0.1, and the authority
// that signs it.
func certificate(t *testing.T) (*tls.Config, *x509.CertPool) {
	t.Helper()
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	return &tls.Config{Certificates: server.TLS.Certificates, MinVersion: tls.VersionTLS12}, roots
}

// start serves s until the end of the test, in TLS from the start when
// implicit is set.
func (s *smtpServer) start(t *testing.T, implicit *tls.Config) int {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if implicit != nil {
		listener = tls.NewListener(listener, implicit)
	}
	s.listener = listener
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return port
}

func (s *smtpServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	say := func(line string) { _, _ = fmt.Fprint(conn, line+"\r\n") }
	say("220 test ESMTP")
	reader := bufio.NewReader(conn)
	encrypted := false
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		s.record(line)
		switch verb, _, _ := strings.Cut(line, " "); verb {
		case "EHLO":
			say("250-test")
			if s.cert != nil && !encrypted {
				say("250-STARTTLS")
			}
			say("250 AUTH PLAIN")
		case "STARTTLS":
			say("220 go")
			conn = tls.Server(conn, s.cert)
			reader, encrypted = bufio.NewReader(conn), true
		case "AUTH":
			say("235 ok")
		case "RCPT":
			say(s.nextReply())
		case "DATA":
			say("354 go")
			s.receive(reader)
			say("250 accepted")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (s *smtpServer) record(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commands = append(s.commands, line)
}

func (s *smtpServer) nextReply() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.replies) == 0 {
		return "250 ok"
	}
	reply := s.replies[0]
	s.replies = s.replies[1:]
	return reply
}

func (s *smtpServer) receive(reader *bufio.Reader) {
	var message strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil || line == ".\r\n" {
			break
		}
		message.WriteString(line)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.message = message.String()
}

// count returns how many commands start with verb.
func (s *smtpServer) count(verb string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, command := range s.commands {
		if strings.HasPrefix(command, verb) {
			n++
		}
	}
	return n
}

func (s *smtpServer) received() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.message
}
