package reach

import (
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	_, ps, _ := net.SplitHostPort(ln.Addr().String())
	open, _ := strconv.Atoi(ps)

	// A port that was just free is (almost certainly) closed.
	l2, _ := net.Listen("tcp", "127.0.0.1:0")
	_, cs, _ := net.SplitHostPort(l2.Addr().String())
	closed, _ := strconv.Atoi(cs)
	l2.Close()

	p := New()
	p.Timeout = 500 * time.Millisecond
	var dials int32
	dial := p.Dial
	p.Dial = func(n, a string, to time.Duration) (net.Conn, error) {
		atomic.AddInt32(&dials, 1)
		return dial(n, a, to)
	}
	targets := []Target{{1, "127.0.0.1", open}, {2, "127.0.0.1", closed}, {3, "", 22}}
	got := p.Check(targets)
	if got[1] != Online || got[2] != Offline || got[3] != Unknown {
		t.Fatalf("%v", got)
	}
	p.Check(targets)
	if dials != 2 {
		t.Fatalf("results must be cached, dialed %d times", dials)
	}
}
