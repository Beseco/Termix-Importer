package termix

import (
	"errors"
	"net"
	"net/url"
	"time"
)

// Reachable checks with a short TCP connect whether the server answers at
// all, so callers can fall back quickly (API calls wait up to 120 s).
func (c *Client) Reachable(timeout time.Duration) error {
	u, err := url.Parse(c.base)
	if err != nil || u.Host == "" {
		return errors.New("Termix-Server-URL ungültig")
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(u.Hostname(), port), timeout)
	if err != nil {
		return err
	}
	return conn.Close()
}
