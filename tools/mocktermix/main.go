// mocktermix runs an in-memory Termix API with demo hosts for UI work
// without a real server:
//
//	go run ./tools/mocktermix -addr 127.0.0.1:8899 -key tmx_demo
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"termix-explorer/internal/termixmock"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8899", "listen address")
	key := flag.String("key", "tmx_demo", "API key")
	flag.Parse()

	m := termixmock.New(*key)
	demo := []struct{ name, ip, folder, conn, user string }{
		{"web01", "10.10.1.11", `Server\Linux\Web`, "ssh", "root"},
		{"web02", "10.10.1.12", `Server\Linux\Web`, "ssh", "root"},
		{"db01", "10.10.1.21", `Server\Linux\Datenbank`, "ssh", "root"},
		{"monitoring", "10.10.1.30", `Server\Linux`, "ssh", "admin"},
		{"dc01", "10.10.2.10", `Server\Windows\AD`, "rdp", "Administrator"},
		{"dc02", "10.10.2.11", `Server\Windows\AD`, "rdp", "Administrator"},
		{"fileserver", "10.10.2.20", `Server\Windows`, "rdp", "Administrator"},
		{"sw-core-01", "10.10.0.2", `Netzwerk\Core`, "ssh", "admin"},
		{"sw-access-12", "10.10.0.112", `Netzwerk\Access`, "ssh", "admin"},
		{"fw01", "10.10.0.1", `Netzwerk`, "ssh", "admin"},
		{"schule-gym-srv", "10.20.5.10", `Schulen\Gymnasium`, "rdp", "Administrator"},
		{"schule-rs-srv", "10.20.6.10", `Schulen\Realschule`, "rdp", "Administrator"},
		{"testvm", "10.99.0.5", "", "ssh", "root"},
	}
	for i, d := range demo {
		port := 22
		if d.conn == "rdp" {
			port = 3389
		}
		auth := "none"
		if i%3 == 0 && d.conn == "ssh" {
			auth = "credential"
		}
		id := m.Add(map[string]any{
			"name": d.name, "ip": d.ip, "port": port, "username": d.user, "folder": d.folder,
			"connectionType": d.conn, "authType": auth, "tags": []string{d.conn, "demo"},
			"enableSsh": d.conn == "ssh", "enableRdp": d.conn == "rdp",
		})
		// Demo reachability as Termix' status checks would report it; the rest stays unchecked.
		switch i % 4 {
		case 0, 1:
			m.Status[id] = "online"
		case 2:
			m.Status[id] = "offline"
		}
	}
	fmt.Printf("Mock-Termix auf http://%s  (API-Key: %s)\n", *addr, *key)
	log.Fatal(http.ListenAndServe(*addr, m))
}
