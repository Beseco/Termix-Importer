package sources

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"termix-explorer/internal/store"
)

type nmapRun struct {
	Hosts []struct {
		Status struct {
			State string `xml:"state,attr"`
		} `xml:"status"`
		Addresses []struct {
			Addr string `xml:"addr,attr"`
			Type string `xml:"addrtype,attr"`
		} `xml:"address"`
		Hostnames []struct {
			Name string `xml:"name,attr"`
		} `xml:"hostnames>hostname"`
		Ports []struct {
			ID    int `xml:"portid,attr"`
			State struct {
				State string `xml:"state,attr"`
			} `xml:"state"`
			Service struct {
				OSType string `xml:"ostype,attr"`
			} `xml:"service"`
		} `xml:"ports>port"`
		OSMatches []struct {
			Name string `xml:"name,attr"`
		} `xml:"os>osmatch"`
	} `xml:"host"`
}

func findNmap(configured string) (string, error) {
	cands := []string{configured, "nmap",
		`C:\Program Files (x86)\Nmap\nmap.exe`, `C:\Program Files\Nmap\nmap.exe`}
	for _, c := range cands {
		if c == "" {
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", errors.New("nmap nicht gefunden — bitte installieren (https://nmap.org) oder Pfad angeben")
}

func discoverNmap(ctx context.Context, cfg store.SourceConfig) ([]Device, error) {
	subnet := strings.TrimSpace(cfg.Subnet)
	if subnet == "" {
		return nil, errors.New("Subnetz angeben, z. B. 10.0.0.0/24")
	}
	bin, err := findNmap(cfg.NmapPath)
	if err != nil {
		return nil, err
	}
	ports := strings.TrimSpace(cfg.ScanPorts)
	if ports == "" {
		ports = "22,3389,5900,23"
	}
	cmd := exec.CommandContext(ctx, bin, "-oX", "-", "-p", ports, "-sV", "--version-intensity", "2", "--open", subnet)
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("nmap fehlgeschlagen: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	return parseNmap(out)
}

func parseNmap(data []byte) ([]Device, error) {
	var run nmapRun
	if err := xml.Unmarshal(data, &run); err != nil {
		return nil, fmt.Errorf("nmap-Ausgabe nicht lesbar: %w", err)
	}
	var out []Device
	for _, h := range run.Hosts {
		if h.Status.State != "up" {
			continue
		}
		ip := ""
		for _, a := range h.Addresses {
			if a.Type == "ipv4" {
				ip = a.Addr
			}
		}
		if ip == "" {
			continue
		}
		name := ip
		if len(h.Hostnames) > 0 && h.Hostnames[0].Name != "" {
			name = h.Hostnames[0].Name
		}
		os := ""
		if len(h.OSMatches) > 0 {
			os = h.OSMatches[0].Name
		}
		var open []int
		for _, p := range h.Ports {
			if p.State.State == "open" {
				open = append(open, p.ID)
				if os == "" && p.Service.OSType != "" {
					os = p.Service.OSType
				}
			}
		}
		if len(open) == 0 {
			continue
		}
		if os == "" {
			switch {
			case contains(open, 3389):
				os = "Windows (RDP erkannt)"
			case contains(open, 22):
				os = "Linux (SSH erkannt)"
			}
		}
		out = append(out, Device{
			Key: "scan:" + ip, Name: name, IP: ip, OSHint: os, Ports: open,
			Meta: map[string]string{"ports": joinInts(open)},
		})
	}
	return out, nil
}

func contains(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func joinInts(s []int) string {
	parts := make([]string, len(s))
	for i, v := range s {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ",")
}
