package hoststore

import (
	"context"
	"net"
	"strings"
	"testing"
)

func TestVerbindungVerweigertNenntUrsache(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close() // Port ist jetzt zu

	var d net.Dialer
	_, err = d.DialContext(context.Background(), "tcp", addr)
	if err == nil {
		t.Fatal("Verbindung sollte scheitern")
	}
	if msg := unreachable(err).Error(); !strings.Contains(msg, "Verbindung verweigert") || !strings.Contains(msg, "RAXOON_LISTEN") {
		t.Errorf("Meldung ohne Hinweis: %s", msg)
	}
}
