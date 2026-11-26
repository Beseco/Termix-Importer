package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// MigrateV1 imports settings and profiles of the Python tool (v1.x) once,
// when no v2 settings exist yet. The v1 files are left untouched.
func (s *Store) MigrateV1(home string) {
	if _, err := os.Stat(s.path("settings.json")); err == nil {
		return
	}
	var cfg map[string]any
	if b, err := os.ReadFile(filepath.Join(home, ".termix-importer.json")); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	if cfg == nil {
		return
	}

	st := defaultSettings()
	st.TermixURL = str(cfg["termix_url"])
	st.VerifySSL = boolean(cfg["verify_ssl"], false)
	st.SSHUser = orStr(str(cfg["ssh_user"]), st.SSHUser)
	st.RDPUser = orStr(str(cfg["rdp_user"]), st.RDPUser)
	st.RDPDomain = str(cfg["rdp_domain"])
	st.CredentialName = str(cfg["credential_name"])
	st.ShareRoles = strList(cfg["share_roles"])
	// api_key: v1.1 already keeps it under the same secret name; older
	// versions had it in the JSON file.
	if k, _ := s.Secrets.Get("api_key"); k == "" {
		st.APIKey = str(cfg["api_key"])
	} else {
		st.APIKey = k
	}
	if err := s.SaveSettings(st); err != nil {
		return
	}

	var old []map[string]any
	if b, err := os.ReadFile(filepath.Join(home, ".termix-explorer-profiles.json")); err == nil {
		_ = json.Unmarshal(b, &old)
	}
	vcPass, _ := s.Secrets.Get("vcenter_password")
	if vcPass == "" {
		vcPass = str(cfg["vcenter_password"])
	}
	for _, o := range old {
		p := Profile{
			Name:          str(o["name"]),
			SourceType:    str(o["source_type"]),
			FolderMapping: map[string]string{},
			CredByFolder:  map[string]string{},
			Tags:          strList(o["tags"]),
			ShareRoles:    strList(o["share_roles"]),
			LastRun:       str(o["last_import"]),
		}
		if m, ok := o["folder_mapping"].(map[string]any); ok {
			for k, v := range m {
				p.FolderMapping[k] = str(v)
			}
		}
		if m, ok := o["credential_rules"].(map[string]any); ok {
			for k, v := range m {
				switch k {
				case "_default_linux":
					p.CredLinux = str(v)
				case "_default_windows":
					p.CredWindows = str(v)
				case "_default":
				default:
					p.CredByFolder[k] = str(v)
				}
			}
		}
		// v1 kept source connection settings globally, not per profile.
		switch p.SourceType {
		case "vmware":
			p.Source = SourceConfig{
				Host: str(cfg["vcenter_host"]), Port: atoi(cfg["vcenter_port"], 443),
				User: str(cfg["vcenter_user"]), Password: vcPass,
				VerifySSL:  !boolean(cfg["vcenter_skip_ssl"], true),
				IncludeOff: boolean(cfg["vcenter_include_off"], false), FolderFilter: str(cfg["vcenter_folder_filter"]),
			}
		case "proxmox":
			p.Source = SourceConfig{
				Host: str(cfg["proxmox_host"]), Port: atoi(cfg["proxmox_port"], 8006),
				User: str(cfg["proxmox_user"]), TokenName: str(cfg["proxmox_token_name"]),
				VerifySSL:  !boolean(cfg["proxmox_skip_ssl"], true),
				IncludeOff: !boolean(cfg["proxmox_running_only"], true), NodeFilter: str(cfg["proxmox_node_filter"]),
			}
		case "rdm":
			p.Source = SourceConfig{
				FilePath: str(cfg["rdm_file_path"]), IncludeRDP: boolean(cfg["rdm_include_rdp"], true),
				IncludeSSH: boolean(cfg["rdm_include_ssh"], true), IncludeVNC: boolean(cfg["rdm_include_vnc"], false),
				ResolveDNS: boolean(cfg["rdm_resolve_dns"], true),
			}
		case "csv":
			p.Source = SourceConfig{FilePath: str(cfg["csv_file_path"]), Delimiter: orStr(str(cfg["csv_delimiter"]), ",")}
		case "netscan":
			p.Source = SourceConfig{Subnet: str(cfg["scan_subnet"]), ScanPorts: orStr(str(cfg["scan_ports"]), "22,3389,5900,23")}
		}
		if p.Name == "" || p.SourceType == "" {
			continue
		}
		_, _ = s.SaveProfile(p)
	}
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

func orStr(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func boolean(v any, d bool) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return d
}

func atoi(v any, d int) int {
	if n, err := strconv.Atoi(str(v)); err == nil && n > 0 {
		return n
	}
	return d
}

func strList(v any) []string {
	out := []string{}
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			if s := str(x); s != "" {
				out = append(out, s)
			}
		}
	case string:
		for _, s := range strings.Split(t, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}
