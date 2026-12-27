package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"time"

	"area/server/internal/config"
)

// attemptTimeout bounds one delivery attempt, from the connection to the
// answer of the server.
const attemptTimeout = 10 * time.Second

// retryDelays are the waits before each new attempt, after a temporary
// failure. With them, a message takes at most 36 s, under the minute that the
// background queue gives to a task.
var retryDelays = []time.Duration{time.Second, 5 * time.Second}

// permanentReply is the first SMTP reply code of a definitive refusal (RFC
// 5321, section 4.2.1): trying again would give the same answer.
const permanentReply = 500

// errNoStartTLS: the server does not offer the encryption that the
// configuration requires. The message is not sent in clear instead.
var errNoStartTLS = errors.New("the SMTP server does not offer STARTTLS")

// ReplyError is a refusal of the SMTP server. It leaves out the text of the
// reply, which often quotes the address of the recipient: that text must not
// reach the logs.
type ReplyError struct {
	Step string
	Code int
}

func (e *ReplyError) Error() string {
	return fmt.Sprintf("the SMTP server refused %s with code %d", e.Step, e.Code)
}

// Client sends messages through one SMTP server. It opens a connection per
// message.
type Client struct {
	cfg    config.SMTP
	delays []time.Duration
	tls    *tls.Config
}

// NewClient returns a Client of the server of cfg.
func NewClient(cfg config.SMTP) *Client {
	return &Client{
		cfg:    cfg,
		delays: retryDelays,
		tls:    &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12},
	}
}

// Send delivers message, and returns once the server has accepted it. A
// temporary failure is tried again, twice at most.
func (c *Client) Send(ctx context.Context, message Message) error {
	to, err := mail.ParseAddress(message.To)
	if err != nil {
		// The error of ParseAddress is dropped: it may quote the address.
		return errors.New("invalid recipient address")
	}
	content, err := message.encode(&c.cfg.From, to, time.Now())
	if err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		err := c.deliver(ctx, to.Address, content)
		if err == nil || permanent(err) || attempt == len(c.delays) {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("gave up after %d attempts: %w", attempt+1, err)
		case <-time.After(c.delays[attempt]):
		}
	}
}

func permanent(err error) bool {
	var reply *ReplyError
	return errors.Is(err, errNoStartTLS) || errors.As(err, &reply) && reply.Code >= permanentReply
}

// deliver makes one attempt.
func (c *Client) deliver(ctx context.Context, to string, content []byte) error {
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	conn, err := c.dial(ctx)
	if err != nil {
		return fmt.Errorf("connect to the SMTP server: %w", err)
	}
	// net/smtp knows no context: closing the connection ends the exchange.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	client, err := smtp.NewClient(conn, c.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return stepError("the connection", err)
	}
	defer func() { _ = client.Close() }()
	if err := c.secure(client); err != nil {
		return err
	}
	return c.transfer(client, to, content)
}

func (c *Client) dial(ctx context.Context) (net.Conn, error) {
	address := net.JoinHostPort(c.cfg.Host, strconv.Itoa(c.cfg.Port))
	if c.cfg.TLS == config.SMTPImplicitTLS {
		return (&tls.Dialer{Config: c.tls}).DialContext(ctx, "tcp", address)
	}
	return (&net.Dialer{}).DialContext(ctx, "tcp", address)
}

// secure encrypts the connection as configured, then logs in.
func (c *Client) secure(client *smtp.Client) error {
	if c.cfg.TLS == config.SMTPStartTLS {
		offered, _ := client.Extension("STARTTLS")
		if !offered {
			return errNoStartTLS
		}
		if err := client.StartTLS(c.tls); err != nil {
			return stepError("STARTTLS", err)
		}
	}
	if c.cfg.Username == "" {
		return nil
	}
	auth := smtp.PlainAuth("", c.cfg.Username, c.cfg.Password.Reveal(), c.cfg.Host)
	if err := client.Auth(auth); err != nil {
		return stepError("the login", err)
	}
	return nil
}

// transfer hands the message over.
func (c *Client) transfer(client *smtp.Client, to string, content []byte) error {
	if err := client.Mail(c.cfg.From.Address); err != nil {
		return stepError("the sender", err)
	}
	if err := client.Rcpt(to); err != nil {
		return stepError("the recipient", err)
	}
	data, err := client.Data()
	if err != nil {
		return stepError("the message", err)
	}
	if _, err := data.Write(content); err != nil {
		return stepError("the message", err)
	}
	if err := data.Close(); err != nil {
		return stepError("the message", err)
	}
	// Accepted: an error from here on must not send the message twice.
	_ = client.Quit()
	return nil
}

// stepError keeps the code of a refusal and drops its text (ReplyError). Any
// other error, of the network or of TLS, is kept.
func stepError(step string, err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return &ReplyError{Step: step, Code: reply.Code}
	}
	return fmt.Errorf("%s: %w", step, err)
}
