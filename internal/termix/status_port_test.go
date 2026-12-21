package termix

import "testing"

func TestStatusPort(t *testing.T) {
	web := []WebEndpoint{{Scheme: "https", Port: 8443}, {Scheme: "http"}}
	for _, tc := range []struct {
		name string
		host Host
		port int
		web  bool
	}{
		{"SSH", Host{EnableSSH: true, Port: 2222, WebEndpoints: web}, 2222, false},
		{"RDP", Host{EnableRDP: true, Port: 3389}, 3389, false},
		{"web only", Host{Port: 22, WebEndpoints: web}, 8443, true},
		{"empty port", Host{EnableSSH: true, WebEndpoints: web}, 8443, true},
		{"HTTP", Host{WebEndpoints: []WebEndpoint{{Scheme: "http"}}}, 80, true},
		{"HTTPS", Host{WebEndpoints: []WebEndpoint{{Scheme: "https"}}}, 443, true},
		{"disabled", Host{Port: 22}, 0, false},
		{"empty", Host{}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if port, web := tc.host.StatusPort(); port != tc.port || web != tc.web {
				t.Fatalf("got (%d, %t), want (%d, %t)", port, web, tc.port, tc.web)
			}
		})
	}
}
