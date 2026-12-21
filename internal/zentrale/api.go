package zentrale

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"modernc.org/sqlite"
)

// Nur ausdrücklich erlaubte Felder. Keine Rohdaten oder Zugangsdaten aus Termix.
type Host struct {
	ID             int      `json:"id"`
	Name           string   `json:"name"`
	IP             string   `json:"ip"`
	Port           int      `json:"port"`
	Username       string   `json:"username"`
	Folder         string   `json:"folder"`
	Tags           []string `json:"tags"`
	ConnectionType string   `json:"connectionType"`
	AuthType       string   `json:"authType"`
	Notes          string   `json:"notes"`
	Pin            bool     `json:"pin"`

	EnableSSH    bool `json:"enableSsh"`
	EnableRDP    bool `json:"enableRdp"`
	EnableVNC    bool `json:"enableVnc"`
	EnableTelnet bool `json:"enableTelnet"`
	SSHPort      int  `json:"sshPort"`
	RDPPort      int  `json:"rdpPort"`
	VNCPort      int  `json:"vncPort"`
	TelnetPort   int  `json:"telnetPort"`

	RDPUser            string `json:"rdpUser"`
	RDPDomain          string `json:"rdpDomain"`
	RDPIgnoreCert      bool   `json:"rdpIgnoreCert"`
	StatusCheckEnabled bool   `json:"statusCheckEnabled"`
	JumpHostIDs        []int  `json:"jumpHostIds"`
}

type Folder struct {
	ID   int    `json:"id"`
	Path string `json:"path"`
}

func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
 CREATE TABLE IF NOT EXISTS folders(id INTEGER PRIMARY KEY AUTOINCREMENT,path TEXT UNIQUE NOT NULL);
 CREATE TABLE IF NOT EXISTS hosts(id INTEGER PRIMARY KEY AUTOINCREMENT,
 folder TEXT REFERENCES folders(path) ON UPDATE CASCADE, data TEXT NOT NULL);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

type resource struct {
	table, projection, insert, update string
	decode                            func(*json.Decoder, int) []any
}

func Handler(db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	for _, res := range []resource{
		{"folders", `json_object('id',id,'path',path)`, "(path) VALUES (?)", "path=?", func(d *json.Decoder, id int) []any {
			var f Folder
			if d.Decode(&f) != nil || (f.ID != 0 && f.ID != id) || strings.ContainsRune(f.Path, 0) {
				return nil
			}
			for _, part := range strings.Split(f.Path, " / ") {
				if part == "" || strings.TrimSpace(part) != part || strings.Contains(part, "/") {
					return nil
				}
			}
			return []any{f.Path}
		}},
		{"hosts", `json_set(data,'$.id',id,'$.folder',coalesce(folder,''))`,
			"(folder,data) VALUES (nullif(?,''),?)", "folder=nullif(?,''),data=?", func(d *json.Decoder, id int) []any {
				var h Host
				if d.Decode(&h) != nil || (h.ID != 0 && h.ID != id) || strings.TrimSpace(h.IP) == "" {
					return nil
				}
				for _, p := range []int{h.Port, h.SSHPort, h.RDPPort, h.VNCPort, h.TelnetPort} {
					if p < 0 || p > 65535 {
						return nil
					}
				}
				folder := h.Folder
				h.Folder = ""
				data, _ := json.Marshal(h)
				return []any{folder, string(data)}
			}},
	} {
		path := "/api/v1/" + res.table
		for _, pattern := range []string{"GET " + path, "POST " + path, "GET " + path + "/{id}", "PUT " + path + "/{id}", "DELETE " + path + "/{id}"} {
			mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { res.serve(db, w, r) })
		}
	}
	return mux
}

func (s resource) serve(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fail := func(code int) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": http.StatusText(code)})
	}
	id := 0
	if raw := r.PathValue("id"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			fail(400)
			return
		}
		id = n
	}
	// SQL-Fragmente stammen ausschließlich aus der festen Liste oben.
	query := "SELECT " + s.projection + " FROM " + s.table + " WHERE id=?"
	args := []any{id}
	status := 200
	switch r.Method {
	case "POST", "PUT":
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		d.DisallowUnknownFields()
		args = s.decode(d, id)
		if args == nil || d.Decode(new(any)) != io.EOF {
			fail(400)
			return
		}
		if id == 0 {
			query = "INSERT INTO " + s.table + s.insert + " RETURNING " + s.projection
			status = 201
		} else {
			query = "UPDATE " + s.table + " SET " + s.update + " WHERE id=? RETURNING " + s.projection
			args = append(args, id)
		}
	case "DELETE":
		query = "DELETE FROM " + s.table + " WHERE id=? RETURNING id"
		status = 204
	default:
		if id == 0 {
			query = "SELECT json_group_array(" + s.projection + " ORDER BY id) FROM " + s.table
			args = nil
		}
	}
	var data string
	err := db.QueryRowContext(r.Context(), query, args...).Scan(&data)
	if err != nil {
		var e *sqlite.Error
		switch {
		case errors.Is(err, sql.ErrNoRows):
			fail(404)
		case errors.As(err, &e) && e.Code()&255 == 19:
			fail(409)
		default:
			fail(500)
		}
		return
	}
	w.WriteHeader(status)
	if status != 204 {
		io.WriteString(w, data)
	}
}
