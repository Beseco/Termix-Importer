// Package termixmock is an in-memory imitation of the Termix REST API
// endpoints used by the explorer (modelled on the Termix sources). It backs
// the client integration tests and `go run ./tools/mocktermix` for UI work
// without a real server.
package termixmock

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type Server struct {
	APIKey string

	mu     sync.Mutex
	hosts  map[int]map[string]any
	nextID int
	Shares [][2]int
	Calls  []string // "METHOD path" log
	Creds  []map[string]any
	Roles  []map[string]any
	// NoBulkUpdate simulates an older Termix without PATCH /host/bulk-update.
	NoBulkUpdate bool
	// Secrets per host id: "password", "key", "keyPassword", "proto:rdp".
	Secrets map[int]map[string]string
	// FolderCredential: credential inherited by hosts in a folder.
	FolderCredential map[string]int
	// Status per host id: online | reachable | offline.
	Status map[int]string
	// ShareDenied: hosts whose share request fails (owned by someone else).
	ShareDenied map[int]bool
	// Folders: folder records, also empty ones (PUT /host/folders/metadata).
	Folders map[string]bool
	// NoFolderRecords simulates an older Termix without folder records.
	NoFolderRecords bool
	// LastCreate is the last body of POST /host/db/host (secrets included).
	LastCreate map[string]any
	// LastRemoteDesktop is the last body of PUT /plugins/remote-desktop/settings/host/:id.
	LastRemoteDesktop map[string]any
}

func New(apiKey string) *Server {
	return &Server{
		APIKey:           apiKey,
		hosts:            map[int]map[string]any{},
		Secrets:          map[int]map[string]string{},
		FolderCredential: map[string]int{},
		Status:           map[int]string{},
		Folders:          map[string]bool{},
		nextID:           1,
		Creds:            []map[string]any{{"id": 7, "name": "Mein_Admin", "username": "admin", "password": "geheim"}},
		Roles:            []map[string]any{{"id": 3, "name": "ops", "displayName": "Betrieb"}, {"id": 4, "name": "helpdesk", "displayName": "Helpdesk"}},
	}
}

// Add stores a host as the API would return it and returns its id.
func (s *Server) Add(h map[string]any) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addLocked(h)
}

func (s *Server) addLocked(h map[string]any) int {
	id := s.nextID
	s.nextID++
	c := map[string]any{"connectionType": "ssh", "authType": "none", "tags": []any{}, "folder": nil, "pin": false}
	for k, v := range h {
		c[k] = v
	}
	if t, ok := c["tags"].([]string); ok {
		a := make([]any, len(t))
		for i := range t {
			a[i] = t[i]
		}
		c["tags"] = a
	}
	c["id"] = float64(id)
	sec := map[string]string{}
	for _, k := range []string{"password", "key", "keyPassword"} {
		if v, ok := c[k].(string); ok && v != "" {
			sec[k] = v
		}
		delete(c, k)
	}
	if v, ok := c["rdpPassword"].(string); ok {
		sec["proto:rdp"] = v
		delete(c, "rdpPassword")
	}
	for _, p := range []string{"vnc", "telnet"} {
		if v, ok := c[p+"Password"].(string); ok {
			sec["proto:"+p] = v
			delete(c, p+"Password")
		}
	}
	// Termix lists a login for every protocol that has a saved password.
	pa, _ := c["protocolAuth"].(map[string]any)
	for _, p := range []string{"rdp", "vnc", "telnet"} {
		if sec["proto:"+p] != "" && pa[p] == nil {
			if pa == nil {
				pa = map[string]any{}
				c["protocolAuth"] = pa
			}
			pa[p] = map[string]any{"authType": "direct", "username": "", "hasPassword": true, "fields": map[string]any{}}
		}
	}
	s.Secrets[id] = sec
	s.hosts[id] = c
	return id
}

// Host returns a copy of a stored host.
func (s *Server) Host(id int) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hosts[id]
}

func (s *Server) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.hosts)
}

func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func key(h map[string]any) string {
	port := h["port"]
	if f, ok := port.(float64); ok {
		port = int(f)
	}
	return fmt.Sprintf("%s:%v:%s", str(h["ip"]), port, str(h["username"]))
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Calls = append(s.Calls, r.Method+" "+r.URL.Path)
	if r.Header.Get("Authorization") != "Bearer "+s.APIKey {
		writeJSON(w, 401, map[string]string{"error": "Invalid API key"})
		return
	}
	var body map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	p := r.URL.Path
	switch {
	case r.Method == "GET" && p == "/host/db/host":
		ids := make([]int, 0, len(s.hosts))
		for id := range s.hosts {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		out := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			h := s.hosts[id]
			sec := s.Secrets[id]
			h["hasPassword"], h["hasKey"], h["hasKeyPassword"] = sec["password"] != "", sec["key"] != "", sec["keyPassword"] != ""
			out = append(out, h)
		}
		writeJSON(w, 200, out)
	case r.Method == "GET" && p == "/host/folders":
		// Like Termix: the folder records (created with a host or on their own).
		seen := map[string]bool{}
		for f := range s.Folders {
			seen[f] = true
		}
		for _, h := range s.hosts {
			if f := str(h["folder"]); f != "" {
				seen[f] = true
			}
		}
		names := make([]string, 0, len(seen))
		for f := range seen {
			names = append(names, f)
		}
		sort.Strings(names)
		out := []map[string]any{}
		for _, f := range names {
			out = append(out, map[string]any{"name": f})
		}
		writeJSON(w, 200, out)
	case r.Method == "PUT" && p == "/host/folders/metadata":
		if s.NoFolderRecords {
			writeJSON(w, 404, map[string]string{"error": "Not found"})
			return
		}
		name := str(body["name"])
		if name == "" {
			writeJSON(w, 400, map[string]string{"error": "Folder name is required"})
			return
		}
		s.Folders[name] = true
		writeJSON(w, 200, map[string]string{"message": "Folder metadata updated successfully"})
	case r.Method == "POST" && p == "/host/db/host":
		s.LastCreate = map[string]any{}
		for k, v := range body {
			s.LastCreate[k] = v
		}
		port, _ := body["port"].(float64)
		if str(body["ip"]) == "" || port < 1 || port > 65535 {
			writeJSON(w, 400, map[string]string{"error": "Invalid SSH data"})
			return
		}
		if t, ok := body["tags"].([]any); ok { // Termix stores tags comma-separated
			parts := make([]string, 0, len(t))
			for _, x := range t {
				parts = append(parts, str(x))
			}
			body["tags"] = strings.Join(parts, ",")
		}
		if str(body["folder"]) == "" {
			body["folder"] = nil
		}
		retiredToPlugin(body)
		id := s.addLocked(body)
		writeJSON(w, 200, s.hosts[id])
	case r.Method == "GET" && p == "/host/status":
		out := map[string]any{}
		for id, st := range s.Status {
			out[strconv.Itoa(id)] = map[string]string{"status": st, "lastChecked": "2026-01-01T00:00:00Z"}
		}
		writeJSON(w, 200, out)
	case r.Method == "GET" && p == "/host/defaults/resolve":
		id, _ := strconv.Atoi(r.URL.Query().Get("hostId"))
		values := map[string]any{}
		if h := s.hosts[id]; h != nil {
			if cid := s.FolderCredential[str(h["folder"])]; cid > 0 {
				values["core.auth"] = map[string]any{"value": map[string]any{"authType": "credential", "credentialId": cid}}
			}
		}
		writeJSON(w, 200, map[string]any{"values": values})
	case r.Method == "GET" && strings.HasPrefix(p, "/host/db/host/") && strings.HasSuffix(p, "/password"):
		id, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(p, "/host/db/host/"), "/password"))
		v := s.secret(id, r.URL.Query().Get("field"), r.URL.Query().Get("protocol"))
		if v == "" {
			writeJSON(w, 404, map[string]string{"error": "No password set"})
			return
		}
		writeJSON(w, 200, map[string]string{"value": v})
	case r.Method == "GET" && strings.HasPrefix(p, "/host/db/host/") && strings.HasSuffix(p, "/local-connection-auth"):
		id, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(p, "/host/db/host/"), "/local-connection-auth"))
		h := s.hosts[id]
		if h == nil || h["isShared"] != true {
			writeJSON(w, 404, map[string]string{"error": "Shared host not found"})
			return
		}
		user := str(h["username"])
		if c := s.cred(s.credID(h)); c != nil && h["overrideCredentialUsername"] != true {
			user = str(c["username"])
		}
		writeJSON(w, 200, map[string]any{"username": user, "authType": h["authType"],
			"password": s.secret(id, "password", ""), "key": nil, "keyPassword": nil, "keyType": nil})
	case r.Method == "PUT" && strings.HasPrefix(p, "/plugins/remote-desktop/settings/host/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(p, "/plugins/remote-desktop/settings/host/"))
		h := s.hosts[id]
		if h == nil {
			writeJSON(w, 403, map[string]string{"error": "Access denied to host"})
			return
		}
		ps, _ := h["pluginSettings"].(map[string]any)
		if ps == nil {
			ps = map[string]any{}
		}
		rd, _ := ps["remote-desktop"].(map[string]any)
		if rd == nil { // the plugin's defaults, as Termix reports them
			rd = map[string]any{"enableRdp": false, "enableVnc": false, "enableTelnet": false,
				"rdpPort": float64(3389), "vncPort": float64(5900), "telnetPort": float64(23), "rdpIgnoreCert": false}
		}
		for k, v := range body {
			rd[k] = v
		}
		ps["remote-desktop"] = rd
		h["pluginSettings"] = ps
		s.LastRemoteDesktop = body
		writeJSON(w, 200, map[string]any{"id": "remote-desktop", "hostId": id, "values": rd})
	case r.Method == "PUT" && strings.HasPrefix(p, "/plugins/web-endpoint/settings/host/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(p, "/plugins/web-endpoint/settings/host/"))
		h := s.hosts[id]
		if h == nil {
			writeJSON(w, 403, map[string]string{"error": "Access denied to host"})
			return
		}
		ps, _ := h["pluginSettings"].(map[string]any)
		if ps == nil {
			ps = map[string]any{}
		}
		ps["web-endpoint"] = body
		h["pluginSettings"] = ps
		writeJSON(w, 200, map[string]any{"id": "web-endpoint", "values": body})
	case r.Method == "GET" && p == "/credentials":
		list := make([]map[string]any, 0, len(s.Creds))
		for _, c := range s.Creds { // the list never contains secrets
			list = append(list, map[string]any{"id": c["id"], "name": c["name"], "username": c["username"]})
		}
		writeJSON(w, 200, list)
	case r.Method == "GET" && strings.HasPrefix(p, "/credentials/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(p, "/credentials/"))
		for _, c := range s.Creds {
			if c["id"] == id {
				writeJSON(w, 200, c)
				return
			}
		}
		writeJSON(w, 404, map[string]string{"error": "Credential not found"})
	case r.Method == "GET" && p == "/rbac/roles":
		writeJSON(w, 200, map[string]any{"roles": s.Roles})
	case r.Method == "POST" && p == "/host/bulk-import":
		s.bulkImport(w, body)
	case r.Method == "PATCH" && p == "/host/bulk-update":
		if s.NoBulkUpdate {
			writeJSON(w, 404, map[string]string{"error": "Not found"})
			return
		}
		upd, _ := body["updates"].(map[string]any)
		n := 0
		for _, v := range body["hostIds"].([]any) {
			if h := s.hosts[int(v.(float64))]; h != nil {
				if f, ok := upd["folder"]; ok {
					h["folder"] = f
				}
				n++
			}
		}
		writeJSON(w, 200, map[string]any{"updated": n, "failed": 0, "errors": []string{}})
	case r.Method == "PUT" && strings.HasPrefix(p, "/host/db/host/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(p, "/host/db/host/"))
		old := s.hosts[id]
		if old == nil {
			writeJSON(w, 404, map[string]string{"error": "Host not found"})
			return
		}
		if str(body["ip"]) == "" {
			writeJSON(w, 400, map[string]string{"error": "Invalid SSH data"})
			return
		}
		body["id"] = float64(id)
		pa := deriveProtocolAuth(old, body)
		s.updateSecrets(id, body)
		for proto, v := range pa { // hasPassword follows the secrets that are left
			if m, ok := v.(map[string]any); ok && m["authType"] == "direct" {
				m["hasPassword"] = s.Secrets[id]["proto:"+proto] != ""
			}
		}
		body["protocolAuth"] = pa
		retiredToPlugin(body)
		if ps := old["pluginSettings"]; ps != nil && body["pluginSettings"] == nil {
			body["pluginSettings"] = ps // plugin settings survive a host save
		}
		s.hosts[id] = body
		writeJSON(w, 200, body)
	case r.Method == "DELETE" && strings.HasPrefix(p, "/host/db/host/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(p, "/host/db/host/"))
		if s.hosts[id] == nil {
			writeJSON(w, 404, map[string]string{"error": "Host not found"})
			return
		}
		delete(s.hosts, id)
		writeJSON(w, 200, map[string]string{"message": "deleted"})
	case r.Method == "PUT" && p == "/host/folders/rename":
		oldName, newName := str(body["oldName"]), str(body["newName"])
		n := 0
		for _, h := range s.hosts {
			f := str(h["folder"])
			if f == oldName || strings.HasPrefix(f, oldName+" / ") {
				h["folder"] = newName + strings.TrimPrefix(f, oldName)
				n++
			}
		}
		var renamed []string
		for f := range s.Folders {
			if f == oldName || strings.HasPrefix(f, oldName+" / ") {
				renamed = append(renamed, f)
			}
		}
		for _, f := range renamed {
			delete(s.Folders, f)
			s.Folders[newName+strings.TrimPrefix(f, oldName)] = true
		}
		writeJSON(w, 200, map[string]any{"message": "Folder renamed successfully", "updatedHosts": n})
	case r.Method == "POST" && strings.HasPrefix(p, "/rbac/host/") && strings.HasSuffix(p, "/share"):
		id, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(p, "/rbac/host/"), "/share"))
		if s.ShareDenied[id] {
			writeJSON(w, 403, map[string]string{"error": "Only the host owner can share"})
			return
		}
		s.Shares = append(s.Shares, [2]int{id, int(body["targetRoleId"].(float64))})
		writeJSON(w, 200, map[string]string{"message": "shared"})
	default:
		writeJSON(w, 404, map[string]string{"error": "Not found"})
	}
}

// deriveProtocolAuth is the protocol login summary after a host save: the old
// entries, changed by the protocolAuth the body carries.
func deriveProtocolAuth(old, body map[string]any) map[string]any {
	pa := map[string]any{}
	if o, ok := old["protocolAuth"].(map[string]any); ok {
		for k, v := range o {
			pa[k] = v
		}
	}
	if in, ok := body["protocolAuth"].(map[string]any); ok {
		for proto, v := range in {
			l, _ := v.(map[string]any)
			if l == nil || (str(l["authType"]) != "" && str(l["authType"]) != "direct") {
				pa[proto] = map[string]any{"authType": "none", "username": "", "hasPassword": false, "fields": map[string]any{}}
				continue
			}
			f, _ := l["fields"].(map[string]any)
			if f == nil {
				f = map[string]any{}
			}
			pa[proto] = map[string]any{"authType": "direct", "username": str(l["username"]), "hasPassword": false, "fields": f}
		}
	}
	return pa
}

// retiredToPlugin drops the host fields Termix 26.11+ no longer stores in the
// host itself (they are Remote Desktop plugin settings): a host save that
// carries them changes nothing.
func retiredToPlugin(body map[string]any) {
	for _, k := range []string{"enableRdp", "enableVnc", "enableTelnet", "rdpPort", "vncPort", "telnetPort", "rdpIgnoreCert"} {
		delete(body, k)
	}
}

// updateSecrets applies the secret rules of a real Termix host save:
//   - SSH host, authType password: a password only when given (empty = keep);
//     authType key: the key only when given; none/agent: everything removed.
//   - other main protocol (rdp/vnc/telnet): "password" only when given and
//     NEVER removed by an empty one.
//   - protocol logins (rdpPassword & co.): empty keeps; a protocolAuth entry
//     with authType other than "direct" (or null) removes that login's password.
func (s *Server) updateSecrets(id int, body map[string]any) {
	sec := s.Secrets[id]
	if sec == nil {
		sec = map[string]string{}
		s.Secrets[id] = sec
	}
	given := func(k string) string { v, _ := body[k].(string); return v }
	ct := str(body["connectionType"])
	if ct == "" {
		ct = "ssh"
	}
	switch {
	case ct != "ssh":
		if v := given("password"); v != "" {
			sec["password"] = v
		}
		delete(sec, "key")
		delete(sec, "keyPassword")
	case body["authType"] == "password":
		if v := given("password"); v != "" {
			sec["password"] = v
		}
		delete(sec, "key")
		delete(sec, "keyPassword")
	case body["authType"] == "key":
		if v := given("key"); v != "" {
			sec["key"] = v
		}
		if _, ok := body["keyPassword"]; ok {
			if v := given("keyPassword"); v != "" {
				sec["keyPassword"] = v
			} else {
				delete(sec, "keyPassword")
			}
		}
		delete(sec, "password")
	case body["authType"] == "credential":
		delete(sec, "key")
		delete(sec, "keyPassword")
	default:
		delete(sec, "password")
		delete(sec, "key")
		delete(sec, "keyPassword")
	}
	for _, p := range []string{"rdp", "vnc", "telnet"} {
		if v := given(p + "Password"); v != "" {
			sec["proto:"+p] = v
		}
	}
	if pa, ok := body["protocolAuth"].(map[string]any); ok {
		for proto, v := range pa {
			l, _ := v.(map[string]any)
			if l == nil || (str(l["authType"]) != "" && str(l["authType"]) != "direct") {
				delete(sec, "proto:"+proto)
			}
		}
	}
	for _, k := range []string{"password", "key", "keyPassword", "rdpPassword", "vncPassword", "telnetPassword"} {
		delete(body, k)
	}
}

func (s *Server) cred(id int) map[string]any {
	for _, c := range s.Creds {
		if c["id"] == id {
			return c
		}
	}
	return nil
}

func (s *Server) credID(h map[string]any) int {
	if str(h["authType"]) != "credential" {
		return 0
	}
	if f, ok := h["credentialId"].(float64); ok && f > 0 {
		return int(f)
	}
	if n, ok := h["credentialId"].(int); ok && n > 0 {
		return n
	}
	return s.FolderCredential[str(h["folder"])]
}

// secret resolves like Termix: a credential's secret for credential hosts.
func (s *Server) secret(id int, field, protocol string) string {
	h := s.hosts[id]
	if h == nil {
		return ""
	}
	if protocol != "" {
		return s.Secrets[id]["proto:"+protocol]
	}
	if field == "" {
		field = "password"
	}
	if c := s.cred(s.credID(h)); c != nil {
		return str(c[field])
	}
	return s.Secrets[id][field]
}

// bulkImport mirrors Termix: hosts are matched by ip:port:username.
func (s *Server) bulkImport(w http.ResponseWriter, body map[string]any) {
	list, _ := body["hosts"].([]any)
	overwrite, _ := body["overwrite"].(bool)
	byKey := map[string]int{}
	for id, h := range s.hosts {
		byKey[key(h)] = id
	}
	res := map[string]any{"success": 0, "updated": 0, "skipped": 0, "failed": 0, "errors": []string{}}
	inc := func(k string) { res[k] = res[k].(int) + 1 }
	for _, x := range list {
		h := x.(map[string]any)
		if str(h["ip"]) == "" {
			inc("failed")
			res["errors"] = append(res["errors"].([]string), "missing ip")
			continue
		}
		if id, ok := byKey[key(h)]; ok {
			if !overwrite {
				inc("skipped")
				continue
			}
			h["id"] = float64(id)
			s.hosts[id] = h
			inc("updated")
			continue
		}
		s.addLocked(h)
		inc("success")
	}
	writeJSON(w, 200, res)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
