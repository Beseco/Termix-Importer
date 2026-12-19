package connect

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// Resolver is the DNS access KerberosName needs (replaceable in tests).
type Resolver interface {
	LookupAddr(ctx context.Context, addr string) ([]string, error)
	LookupHost(ctx context.Context, host string) ([]string, error)
}

var (
	dnsResolver Resolver = net.DefaultResolver
	dnsCache    sync.Map // ip → name ("" = keep the IP)
)

// KerberosName returns the DNS name for an IP address when reverse and
// forward lookup agree (forward-confirmed reverse DNS), otherwise addr.
//
// Windows only hands saved credentials (our TERMSRV entry) to servers it can
// authenticate with Kerberos — which needs the host name. Connecting by IP
// falls back to NTLM, and the password prompt appears despite the entry.
func KerberosName(addr string) string {
	ip := net.ParseIP(addr)
	if ip == nil {
		return addr // already a name
	}
	if v, ok := dnsCache.Load(addr); ok {
		if name := v.(string); name != "" {
			return name
		}
		return addr
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	name := ""
	if names, err := dnsResolver.LookupAddr(ctx, addr); err == nil {
		for _, n := range names {
			n = strings.TrimSuffix(n, ".")
			if n == "" || !strings.Contains(n, ".") {
				continue
			}
			if ips, err := dnsResolver.LookupHost(ctx, n); err == nil && contains(ips, ip) {
				name = n
				break
			}
		}
	}
	dnsCache.Store(addr, name)
	if name == "" {
		return addr
	}
	return name
}

func contains(ips []string, ip net.IP) bool {
	for _, s := range ips {
		if p := net.ParseIP(s); p != nil && p.Equal(ip) {
			return true
		}
	}
	return false
}
