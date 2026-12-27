package mail

import (
	"crypto/x509"
	"time"
)

// SetDelays replaces the waits between two attempts.
func (c *Client) SetDelays(delays ...time.Duration) { c.delays = delays }

// Trust makes c accept the certificates signed by roots.
func (c *Client) Trust(roots *x509.CertPool) { c.tls.RootCAs = roots }
