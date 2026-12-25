// Package livestate reads the current state of a Linux server over SSH:
// load, memory, disks, network, uptime and temperatures. It runs one fixed
// script that only reads (no sudo, nothing from the host list goes into it)
// and turns its output into numbers and plain text. Nothing is stored.
package livestate

import (
	_ "embed"
	"errors"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Command is what the server is asked to run; the script goes to its input, so
// the login shell of the user (fish, csh …) does not matter.
const Command = "/bin/sh"

// Script is the fixed script, see script.sh.
//
//go:embed script.sh
var Script string

// MaxOutput limits what is read from the server.
const MaxOutput = 1 << 20

const (
	marker   = "@@raxoon "
	maxText  = 120 // characters of one text from the server
	maxItems = 64  // disks, network interfaces, sensors
)

// State is one snapshot. Values the server does not offer are nil or empty.
type State struct {
	OS           string        `json:"os"`
	Kernel       string        `json:"kernel"`
	Arch         string        `json:"arch"`
	Hostname     string        `json:"hostname"`
	Uptime       int64         `json:"uptime"` // seconds, 0 = unknown
	CPU          *float64      `json:"cpu"`    // percent busy during the last second
	Cores        int           `json:"cores"`
	Load         []float64     `json:"load"` // 1, 5, 15 minutes
	Memory       *Usage        `json:"memory"`
	Swap         *Usage        `json:"swap"`
	Disks        []Disk        `json:"disks"`
	Networks     []Network     `json:"networks"`
	Temperatures []Temperature `json:"temperatures"`
}

// Usage is in bytes.
type Usage struct {
	Total int64 `json:"total"`
	Used  int64 `json:"used"`
}

// Disk is one mounted file system.
type Disk struct {
	Mount   string  `json:"mount"`
	Type    string  `json:"type"`
	Total   int64   `json:"total"`
	Used    int64   `json:"used"`
	Percent float64 `json:"percent"` // as df shows it: without the reserve for root
}

// Network is one interface; Rx and Tx are bytes per second.
type Network struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
	Rx        *float64 `json:"rx"`
	Tx        *float64 `json:"tx"`
}

// Temperature is one sensor in °C.
type Temperature struct {
	Name    string  `json:"name"`
	Celsius float64 `json:"celsius"`
}

// ErrNotLinux: the script did not run (Windows, a switch, a restricted login).
var ErrNotLinux = errors.New("Der Server hat die Abfrage nicht verstanden. Den Live-Zustand gibt es nur für Linux-Server, auf denen das Konto Befehle ausführen darf.")

// ErrIncomplete: the answer ended early.
var ErrIncomplete = errors.New("Der Server hat die Abfrage nicht vollständig beantwortet.")

// Parse reads the output of Script.
func Parse(out string) (*State, error) {
	sec := map[string][]string{}
	name := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if n, ok := strings.CutPrefix(line, marker); ok {
			name = n
			sec[name] = []string{}
		} else if name != "" && strings.TrimSpace(line) != "" {
			sec[name] = append(sec[name], line)
		}
	}
	system := sec["system"]
	if len(system) == 0 {
		return nil, ErrNotLinux
	}
	if os := text(system[0]); os != "Linux" {
		return nil, errors.New("Auf dem Server läuft " + os + ". Den Live-Zustand gibt es nur für Linux.")
	}
	if _, ok := sec["end"]; !ok {
		return nil, ErrIncomplete
	}
	st := &State{OS: osName(sec["release"]), Load: []float64{}}
	if len(system) > 2 {
		st.Kernel, st.Arch = text(system[1]), text(system[2])
	}
	if h := sec["host"]; len(h) > 0 {
		st.Hostname = text(h[0])
	}
	if c := sec["cores"]; len(c) > 0 {
		st.Cores = int(integer(c[0]))
	}
	if l := sec["load"]; len(l) > 0 {
		if f := strings.Fields(l[0]); len(f) >= 3 {
			for _, v := range f[:3] {
				if n, ok := number(v); ok {
					st.Load = append(st.Load, n)
				}
			}
		}
	}
	if len(st.Load) != 3 {
		st.Load = []float64{}
	}
	a, b := readRates(sec["first"]), readRates(sec["second"])
	st.Uptime = int64(max(a.uptime, b.uptime))
	st.CPU = cpuPercent(a.cpu, b.cpu)
	st.Memory, st.Swap = memory(sec["memory"])
	st.Disks = disks(sec["disks"], sec["mounts"])
	st.Networks = networks(a, b, sec["addresses"])
	st.Temperatures = temperatures(sec["temperatures"])
	return st, nil
}

// text makes a text of the server safe to show: one line, no control or
// direction characters, not endless.
func text(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) && r != unicode.ReplacementChar {
			return r
		}
		return -1
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > maxText {
		s = string(r[:maxText]) + "…"
	}
	return s
}

// number accepts finite, not negative numbers only; anything else is 0.
func number(s string) (float64, bool) {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 1e18 {
		return 0, false
	}
	return n, true
}

func integer(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func osName(release []string) string {
	v := map[string]string{}
	for _, l := range release {
		k, val, ok := strings.Cut(l, "=")
		if ok {
			v[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(val), `"'`)
		}
	}
	if v["PRETTY_NAME"] != "" {
		return text(v["PRETTY_NAME"])
	}
	if v["NAME"] != "" {
		return text(v["NAME"] + " " + v["VERSION_ID"])
	}
	return "Linux"
}

// rates are the counters that only make sense as a difference.
type rates struct {
	uptime float64
	cpu    []float64
	names  []string
	net    map[string][2]float64
}

func readRates(lines []string) rates {
	r := rates{net: map[string][2]float64{}}
	for i, l := range lines {
		f := strings.Fields(l)
		switch {
		case i == 0 && len(f) == 2:
			r.uptime, _ = number(f[0])
		case len(f) > 4 && f[0] == "cpu":
			for _, v := range f[1:] {
				n, _ := number(v)
				r.cpu = append(r.cpu, n)
			}
		default:
			// "eth0:123 …" – old kernels leave no space after the colon.
			name, rest, ok := strings.Cut(l, ":")
			v := strings.Fields(rest)
			if !ok || len(v) < 16 {
				continue
			}
			rx, ok1 := number(v[0])
			tx, ok2 := number(v[8])
			if name = strings.TrimSpace(name); ok1 && ok2 && name != "lo" {
				r.names = append(r.names, name)
				r.net[name] = [2]float64{rx, tx}
			}
		}
	}
	return r
}

// cpuPercent: user nice system idle iowait irq softirq steal (guest is part of user).
func cpuPercent(a, b []float64) *float64 {
	if len(a) != len(b) || len(a) < 4 {
		return nil
	}
	var total, idle float64
	for i := range a[:min(len(a), 8)] {
		d := max(0, b[i]-a[i])
		total += d
		if i == 3 || i == 4 {
			idle += d
		}
	}
	if total <= 0 {
		return nil
	}
	p := 100 * (total - idle) / total
	return &p
}

func memory(lines []string) (mem, swap *Usage) {
	v := map[string]int64{}
	for _, l := range lines {
		k, rest, _ := strings.Cut(l, ":")
		if f := strings.Fields(rest); len(f) > 0 {
			v[k] = min(integer(f[0]), math.MaxInt64/1024) * 1024
		}
	}
	if t := v["MemTotal"]; t > 0 {
		free, ok := v["MemAvailable"]
		if !ok { // kernels before 3.14
			free = v["MemFree"] + v["Buffers"] + v["Cached"]
		}
		mem = &Usage{Total: t, Used: max(0, t-free)}
	}
	if t := v["SwapTotal"]; t > 0 {
		swap = &Usage{Total: t, Used: max(0, t-v["SwapFree"])}
	}
	return mem, swap
}

// df -P: source, blocks, used, available, capacity, mount point (may contain spaces).
var dfLine = regexp.MustCompile(`^(.+?)\s+(\d+)\s+(\d+)\s+(-?\d+)\s+(\d+)%\s+(/.*)$`)

// Not storage of the server: memory, images and views of other file systems.
var noDisk = map[string]bool{"tmpfs": true, "devtmpfs": true, "ramfs": true, "squashfs": true, "overlay": true, "aufs": true,
	"iso9660": true, "efivarfs": true, "fuse.lxcfs": true, "fuse.snapfuse": true, "nsfs": true, "autofs": true}

// Single files a container gets from its host.
var hostFile = map[string]bool{"/etc/hostname": true, "/etc/hosts": true, "/etc/resolv.conf": true}

func disks(df, mounts []string) []Disk {
	types := map[string]string{}
	for _, l := range mounts {
		if f := strings.Fields(l); len(f) >= 3 {
			types[unescape(f[1])] = f[2]
		}
	}
	out := []Disk{}
	seen := map[string]int{} // the same device mounted again (bind mount, Btrfs subvolume)
	for _, l := range df {
		m := dfLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		source, mount := m[1], m[6]
		total, used := min(integer(m[2]), math.MaxInt64/1024)*1024, min(integer(m[3]), math.MaxInt64/1024)*1024
		typ := types[mount]
		if total == 0 || mount != "/" && (noDisk[typ] || hostFile[mount] || typ == "" && !strings.HasPrefix(source, "/")) {
			continue
		}
		p, _ := number(m[5])
		d := Disk{Mount: text(mount), Type: text(typ), Total: total, Used: used, Percent: min(p, 100)}
		if i, ok := seen[source]; ok && strings.HasPrefix(source, "/") {
			if len(d.Mount) < len(out[i].Mount) {
				out[i] = d
			}
			continue
		}
		if len(out) == maxItems {
			break
		}
		seen[source] = len(out)
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Mount < out[j].Mount })
	return out
}

// unescape: /proc/mounts writes a space as \040.
func unescape(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}

// Ends of container connections; a Docker or Kubernetes server has dozens.
var virtualNet = regexp.MustCompile(`^(veth|cali|lxc[0-9a-f]{6}|cni|flannel|tunl|sit|ip6tnl|gre|gretap|erspan|dummy|ifb|fwbr|fwln|fwpr|tap)`)

func networks(a, b rates, addr []string) []Network {
	ips := map[string][]string{}
	for _, l := range addr { // "2: eth0    inet 192.0.2.7/24 brd …"
		f := strings.Fields(l)
		if len(f) < 4 || f[2] != "inet" && f[2] != "inet6" || strings.HasPrefix(f[3], "fe80:") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimSuffix(f[1], ":"), "@")
		ip, _, _ := strings.Cut(f[3], "/")
		if len(ips[name]) < 8 {
			ips[name] = append(ips[name], text(ip))
		}
	}
	dt := b.uptime - a.uptime
	out := []Network{}
	for _, name := range b.names {
		if virtualNet.MatchString(name) && len(ips[name]) == 0 {
			continue
		}
		n := Network{Name: text(name), Addresses: ips[name]}
		if n.Addresses == nil {
			n.Addresses = []string{}
		}
		if old, ok := a.net[name]; ok && dt > 0.2 {
			rx, tx := max(0, b.net[name][0]-old[0])/dt, max(0, b.net[name][1]-old[1])/dt
			n.Rx, n.Tx = &rx, &tx
		}
		if out = append(out, n); len(out) == maxItems {
			break
		}
	}
	return out
}

func temperatures(lines []string) []Temperature {
	out := []Temperature{}
	seen := map[string]bool{}
	for _, l := range lines {
		f := strings.SplitN(l, "|", 3)
		if len(f) != 3 {
			continue
		}
		milli, ok := number(strings.TrimSpace(f[0]))
		c := milli / 1000
		if !ok || c < 1 || c > 150 { // unconnected sensors report 0 or nonsense
			continue
		}
		name := text(strings.TrimSpace(f[1]) + " " + strings.TrimSpace(f[2]))
		if name == "" {
			name = "Sensor"
		}
		if seen[name] { // several cores or disks of the same kind
			for i := 2; ; i++ {
				if n := name + " " + strconv.Itoa(i); !seen[n] {
					name = n
					break
				}
			}
		}
		seen[name] = true
		if out = append(out, Temperature{Name: name, Celsius: c}); len(out) == maxItems {
			break
		}
	}
	return out
}
