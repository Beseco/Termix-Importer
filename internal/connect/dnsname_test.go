package connect

import (
	"context"
	"errors"
	"testing"
)

type fakeDNS struct {
	ptr map[string][]string
	a   map[string][]string
}

func (f fakeDNS) LookupAddr(_ context.Context, addr string) ([]string, error) {
	if v, ok := f.ptr[addr]; ok {
		return v, nil
	}
	return nil, errors.New("no ptr")
}

func (f fakeDNS) LookupHost(_ context.Context, host string) ([]string, error) {
	if v, ok := f.a[host]; ok {
		return v, nil
	}
	return nil, errors.New("no a")
}

func TestKerberosName(t *testing.T) {
	old := dnsResolver
	defer func() { dnsResolver = old }()
	dnsResolver = fakeDNS{
		ptr: map[string][]string{
			"10.22.70.26": {"admin-01.lra.lan."},
			"10.0.0.9":    {"stale.lra.lan."}, // PTR points to a name that resolves elsewhere
			"10.0.0.7":    {"short"},          // not a FQDN
		},
		a: map[string][]string{
			"admin-01.lra.lan": {"10.22.70.26"},
			"stale.lra.lan":    {"10.0.0.99"},
		},
	}
	cases := map[string]string{
		"10.22.70.26":      "admin-01.lra.lan",
		"10.0.0.9":         "10.0.0.9",
		"10.0.0.7":         "10.0.0.7",
		"10.0.0.8":         "10.0.0.8", // no PTR
		"admin-01.lra.lan": "admin-01.lra.lan",
	}
	for in, want := range cases {
		if got := KerberosName(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}
