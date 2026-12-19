// Package sources discovers devices from VMware, Proxmox, RDM, CSV and nmap.
package sources

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"strings"
	"time"

	"termix-explorer/internal/store"
)

// Device is a machine found in a source, before conversion to a Termix host.
type Device struct {
	Key    string   `json:"key"` // stable identity within the source
	Name   string   `json:"name"`
	IP     string   `json:"ip"`
	OSHint string   `json:"osHint"`
	Ports  []int    `json:"ports"`
	Folder string   `json:"folder"` // folder/group/node in the source
	Tags   []string `json:"tags"`   // tags from the source (e.g. Proxmox), added to the host
	// Skipped: exists in the source but is not importable right now (switched
	// off, no IP). Only Key/Name/Meta are set; it keeps its host from being an orphan.
	Skipped bool              `json:"skipped"`
	Meta    map[string]string `json:"meta"`
}

func (d Device) IsWindows() bool {
	h := strings.ToLower(d.OSHint)
	return containsAny(h, "windows", "win32", "microsoft")
}

func (d Device) IsLinux() bool {
	h := strings.ToLower(d.OSHint)
	return containsAny(h, "linux", "ubuntu", "debian", "centos", "rhel", "suse", "fedora", "lxc", "alma", "rocky")
}

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// Types lists the available source types with display names.
var Types = []struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}{
	{"vmware", "VMware vSphere"},
	{"proxmox", "Proxmox VE"},
	{"rdm", "Remote Desktop Manager"},
	{"csv", "CSV-Datei"},
	{"netscan", "Netzwerk-Scan (nmap)"},
}

// Discover runs the source of the given type.
func Discover(ctx context.Context, sourceType string, cfg store.SourceConfig) ([]Device, error) {
	switch sourceType {
	case "vmware":
		return discoverVMware(ctx, cfg)
	case "proxmox":
		return discoverProxmox(ctx, cfg)
	case "rdm":
		return discoverRDM(cfg)
	case "csv":
		return discoverCSV(cfg)
	case "netscan":
		return discoverNmap(ctx, cfg)
	}
	return nil, fmt.Errorf("unbekannte Quelle: %s", sourceType)
}

// directHTTP returns a client that bypasses the corporate proxy — all
// sources are on the internal network.
func directHTTP(verifySSL bool, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:           nil,
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !verifySSL}, //nolint:gosec // user setting
		},
	}
}

// Importable counts the devices that are not Skipped.
func Importable(devs []Device) int {
	n := 0
	for _, d := range devs {
		if !d.Skipped {
			n++
		}
	}
	return n
}

func dedupe(devs []Device) []Device {
	seen := map[string]bool{}
	out := make([]Device, 0, len(devs))
	for _, d := range devs {
		if seen[d.Key] {
			continue
		}
		seen[d.Key] = true
		out = append(out, d)
	}
	return out
}
