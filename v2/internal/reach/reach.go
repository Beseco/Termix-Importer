// Package reach checks from this PC whether hosts accept connections on
// their port (TCP connect), with a small cache so the UI can poll cheaply.
package reach

import (
	"net"
	"strconv"
	"sync"
	"time"
)

// States.
const (
	Online  = "online"
	Offline = "offline"
	Unknown = "unknown"
)

// Target is one address to probe.
type Target struct {
	ID      int
	Address string
	Port    int
}

type entry struct {
	state string
	at    time.Time
}

// Prober caches results for TTL and probes at most Parallel hosts at once.
type Prober struct {
	Timeout  time.Duration
	TTL      time.Duration
	Parallel int
	Dial     func(network, addr string, timeout time.Duration) (net.Conn, error)

	mu    sync.Mutex
	cache map[string]entry
}

func New() *Prober {
	return &Prober{Timeout: 1500 * time.Millisecond, TTL: 60 * time.Second, Parallel: 32,
		Dial: net.DialTimeout, cache: map[string]entry{}}
}

func key(t Target) string { return net.JoinHostPort(t.Address, strconv.Itoa(t.Port)) }

// Check returns id → online/offline for all targets (cached ones are not probed again).
func (p *Prober) Check(targets []Target) map[int]string {
	out := make(map[int]string, len(targets))
	var todo []Target
	now := time.Now()
	p.mu.Lock()
	for _, t := range targets {
		if t.Address == "" || t.Port <= 0 {
			out[t.ID] = Unknown
			continue
		}
		if e, ok := p.cache[key(t)]; ok && now.Sub(e.at) < p.TTL {
			out[t.ID] = e.state
			continue
		}
		todo = append(todo, t)
	}
	p.mu.Unlock()

	var wg sync.WaitGroup
	var mu sync.Mutex
	sem := make(chan struct{}, max(1, p.Parallel))
	for _, t := range todo {
		wg.Add(1)
		sem <- struct{}{}
		go func(t Target) {
			defer wg.Done()
			defer func() { <-sem }()
			state := Offline
			if c, err := p.Dial("tcp", key(t), p.Timeout); err == nil {
				c.Close()
				state = Online
			}
			p.mu.Lock()
			p.cache[key(t)] = entry{state, time.Now()}
			p.mu.Unlock()
			mu.Lock()
			out[t.ID] = state
			mu.Unlock()
		}(t)
	}
	wg.Wait()
	return out
}
