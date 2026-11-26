package sources

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"termix-explorer/internal/store"
)

// readText reads a file as UTF-8 (BOM stripped) or falls back to Windows-1252.
func readText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("Datei nicht lesbar: %w", err)
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if utf8.Valid(b) {
		return string(b), nil
	}
	d, err := charmap.Windows1252.NewDecoder().Bytes(b)
	if err != nil {
		return "", err
	}
	return string(d), nil
}

func readCSV(path string, delim rune) ([]string, []map[string]string, error) {
	text, err := readText(path)
	if err != nil {
		return nil, nil, err
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("CSV fehlerhaft: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil, nil
	}
	head := rows[0]
	var out []map[string]string
	for _, row := range rows[1:] {
		m := map[string]string{}
		for i, h := range head {
			if i < len(row) {
				m[strings.TrimSpace(h)] = strings.TrimSpace(row[i])
			}
		}
		out = append(out, m)
	}
	return head, out, nil
}

// ── Generic CSV ───────────────────────────────────────────────────
// Columns: name, ip (required); os, port ("22;3389"), folder (optional).

func discoverCSV(cfg store.SourceConfig) ([]Device, error) {
	delim := ','
	if d := []rune(cfg.Delimiter); len(d) > 0 {
		delim = d[0]
	}
	head, rows, err := readCSV(cfg.FilePath, delim)
	if err != nil {
		return nil, err
	}
	cols := map[string]bool{}
	for _, h := range head {
		cols[strings.ToLower(strings.TrimSpace(h))] = true
	}
	if !cols["name"] || !cols["ip"] {
		return nil, fmt.Errorf("Spalten 'name' und 'ip' erforderlich (optional: os, port, folder)")
	}
	var out []Device
	for _, raw := range rows {
		row := lower(raw)
		name, ip := row["name"], row["ip"]
		if name == "" || ip == "" {
			continue
		}
		var ports []int
		for _, p := range strings.Split(row["port"], ";") {
			if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
				ports = append(ports, n)
			}
		}
		out = append(out, Device{
			Key:    "csv:" + strings.ToLower(name),
			Name:   name,
			IP:     ip,
			OSHint: row["os"],
			Ports:  ports,
			Folder: row["folder"],
			Meta:   map[string]string{"file": filepath.Base(cfg.FilePath)},
		})
	}
	return dedupe(out), nil
}

func lower(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[strings.ToLower(k)] = v
	}
	return out
}

// ── Remote Desktop Manager export (JSON or CSV) ───────────────────

const (
	rdmRDP        = 1
	rdmSSH        = 5
	rdmFTP        = 8
	rdmFolder     = 25
	rdmVNC        = 32
	rdmCredential = 77
)

func discoverRDM(cfg store.SourceConfig) ([]Device, error) {
	if cfg.FilePath == "" {
		return nil, fmt.Errorf("RDM-Exportdatei auswählen")
	}
	var devs []Device
	var err error
	if strings.EqualFold(filepath.Ext(cfg.FilePath), ".json") {
		devs, err = rdmJSON(cfg)
	} else {
		devs, err = rdmCSV(cfg)
	}
	if err != nil {
		return nil, err
	}
	if cfg.ResolveDNS {
		for i := range devs {
			devs[i].IP = resolve(devs[i].IP)
		}
	}
	// One device per address and port.
	seen := map[string]bool{}
	var out []Device
	for _, d := range devs {
		p := 0
		if len(d.Ports) > 0 {
			p = d.Ports[0]
		}
		k := fmt.Sprintf("%s:%d", d.IP, p)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, d)
	}
	return dedupe(out), nil
}

func resolve(host string) string {
	if host == "" || net.ParseIP(host) != nil {
		return host
	}
	addrs, err := net.LookupIP(host)
	if err != nil {
		return host
	}
	for _, a := range addrs {
		if v4 := a.To4(); v4 != nil {
			return v4.String()
		}
	}
	return host
}

func rdmJSON(cfg store.SourceConfig) ([]Device, error) {
	text, err := readText(cfg.FilePath)
	if err != nil {
		return nil, err
	}
	var entries []map[string]any
	var wrapped struct {
		Connections []map[string]any `json:"Connections"`
	}
	if err := json.Unmarshal([]byte(text), &wrapped); err == nil && wrapped.Connections != nil {
		entries = wrapped.Connections
	} else if err := json.Unmarshal([]byte(text), &entries); err != nil {
		return nil, fmt.Errorf("RDM-JSON nicht lesbar: %w", err)
	}

	wanted := map[int]bool{}
	if cfg.IncludeRDP {
		wanted[rdmRDP] = true
	}
	if cfg.IncludeSSH {
		wanted[rdmSSH], wanted[rdmFTP] = true, true
	}
	if cfg.IncludeVNC {
		wanted[rdmVNC] = true
	}

	var out []Device
	for _, e := range entries {
		ct := int(num(e["ConnectionType"]))
		if ct == rdmCredential && cfg.IncludeSSH {
			if sub(e, "Terminal")["Host"] != nil {
				ct = rdmSSH
			} else {
				continue
			}
		} else if !wanted[ct] {
			continue
		}
		if d, ok := rdmEntry(e, ct); ok {
			out = append(out, d)
		}
	}
	return out, nil
}

func sub(m map[string]any, k string) map[string]any {
	if s, ok := m[k].(map[string]any); ok {
		return s
	}
	return map[string]any{}
}

func sstr(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func firstPort(def int, vals ...any) int {
	for _, v := range vals {
		if n := int(num(v)); n > 0 {
			return n
		}
	}
	return def
}

func splitHostPort(u string, def int) (string, int) {
	u = strings.TrimSpace(u)
	for _, p := range []string{"https://", "http://"} {
		if strings.HasPrefix(strings.ToLower(u), p) {
			u = u[len(p):]
		}
	}
	u = strings.Split(u, "/")[0]
	if i := strings.LastIndex(u, ":"); i > 0 {
		if n, err := strconv.Atoi(u[i+1:]); err == nil {
			return u[:i], n
		}
	}
	return u, def
}

func rdmEntry(e map[string]any, ct int) (Device, bool) {
	var host, os, kind string
	var port int
	switch ct {
	case rdmRDP:
		host, port = splitHostPort(sstr(e["Url"]), 3389)
		os, kind = "Windows", "rdp"
	case rdmSSH:
		t, p := sub(e, "Terminal"), sub(e, "Putty")
		host = firstNonEmpty(sstr(t["Host"]), sstr(p["Host"]))
		port = firstPort(22, t["Port"], p["Port"])
		os, kind = "Linux", "ssh"
	case rdmFTP:
		p, f := sub(e, "Putty"), sub(e, "Ftp")
		host = firstNonEmpty(sstr(p["Host"]), sstr(f["Host"]))
		port = firstPort(22, p["Port"])
		os, kind = "Linux", "ftp"
	case rdmVNC:
		v := sub(e, "VNC")
		host, port = sstr(v["Host"]), firstPort(5900, v["Port"])
		if host == "" {
			host, port = splitHostPort(sstr(sub(e, "DataEntry")["Url"]), 5900)
		}
		kind = "vnc"
	}
	if host == "" {
		return Device{}, false
	}
	name := firstNonEmpty(sstr(e["Name"]), host)
	id := firstNonEmpty(sstr(e["ID"]), name+"@"+host)
	return Device{
		Key:    "rdm:" + strings.ToLower(id),
		Name:   name,
		IP:     host,
		OSHint: os,
		Ports:  []int{port},
		Folder: sstr(e["Group"]),
		Meta:   map[string]string{"rdmType": kind},
	}, true
}

func rdmCSV(cfg store.SourceConfig) ([]Device, error) {
	_, rows, err := readCSV(cfg.FilePath, ',')
	if err != nil {
		return nil, err
	}
	var out []Device
	for _, r := range rows {
		host := r["Host"]
		if host == "" {
			continue
		}
		port, _ := strconv.Atoi(r["Port"])
		os := ""
		switch port {
		case 3389:
			os = "Windows"
			if !cfg.IncludeRDP {
				continue
			}
		case 22:
			os = "Linux"
			if !cfg.IncludeSSH {
				continue
			}
		}
		name := firstNonEmpty(r["Display Name"], r["Name"], host)
		var ports []int
		if port > 0 {
			ports = []int{port}
		}
		out = append(out, Device{
			Key:    "rdm:" + strings.ToLower(name+"@"+host),
			Name:   name,
			IP:     host,
			OSHint: os,
			Ports:  ports,
			Folder: r["Folder"],
			Meta:   map[string]string{"description": r["Description"]},
		})
	}
	return out, nil
}
