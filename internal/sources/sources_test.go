package sources

import (
	"os"
	"path/filepath"
	"testing"

	"termix-explorer/internal/store"
)

func write(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRDMJSON(t *testing.T) {
	p := write(t, "export.json", string(rune(0xFEFF))+`{"Connections":[
		{"ID":"a1","Name":"DC01","ConnectionType":1,"Url":"10.0.0.1:3390","Group":"Server\\Windows"},
		{"ID":"b2","Name":"web","ConnectionType":5,"Terminal":{"Host":"10.0.0.2","Port":"2222"},"Group":"Linux"},
		{"Name":"cred","ConnectionType":77,"Terminal":{"Host":"10.0.0.3"}},
		{"Name":"vnc","ConnectionType":32,"VNC":{"Host":"10.0.0.4"}},
		{"Name":"folder","ConnectionType":25},
		{"Name":"dup","ConnectionType":1,"Url":"10.0.0.1:3390"}]}`)
	devs, err := discoverRDM(store.SourceConfig{FilePath: p, IncludeRDP: true, IncludeSSH: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 3 {
		t.Fatalf("want 3 devices (vnc off, folder skipped, dup removed), got %d: %+v", len(devs), devs)
	}
	if devs[0].Key != "rdm:a1" || devs[0].Ports[0] != 3390 || !devs[0].IsWindows() || devs[0].Folder != `Server\Windows` {
		t.Fatalf("rdp entry %+v", devs[0])
	}
	if devs[1].Ports[0] != 2222 || !devs[1].IsLinux() {
		t.Fatalf("ssh entry %+v", devs[1])
	}
}

func TestCSVWithFolderAndCp1252(t *testing.T) {
	// "Büro" in Windows-1252
	p := write(t, "hosts.csv", "Name;IP;OS;Port;Folder\nsrv1;10.0.0.1;Ubuntu;22;B\xfcro\n;10.0.0.2;x;;\n")
	devs, err := discoverCSV(store.SourceConfig{FilePath: p, Delimiter: ";"})
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 1 || devs[0].Folder != "Büro" || devs[0].Ports[0] != 22 || devs[0].Key != "csv:srv1" {
		t.Fatalf("%+v", devs)
	}
	if _, err := discoverCSV(store.SourceConfig{FilePath: write(t, "bad.csv", "host,addr\n")}); err == nil {
		t.Fatal("missing columns must fail")
	}
}

func TestParseNmap(t *testing.T) {
	xml := `<?xml version="1.0"?><nmaprun>
	<host><status state="up"/><address addr="10.0.0.5" addrtype="ipv4"/>
	  <hostnames><hostname name="dc01.example.lan"/></hostnames>
	  <ports><port protocol="tcp" portid="3389"><state state="open"/><service name="ms-wbt-server" ostype="Windows"/></port></ports></host>
	<host><status state="up"/><address addr="10.0.0.6" addrtype="ipv4"/>
	  <ports><port protocol="tcp" portid="22"><state state="open"/><service name="ssh"/></port></ports></host>
	<host><status state="down"/><address addr="10.0.0.7" addrtype="ipv4"/></host>
	</nmaprun>`
	devs, err := parseNmap([]byte(xml))
	if err != nil || len(devs) != 2 {
		t.Fatalf("%v %+v", err, devs)
	}
	if devs[0].Name != "dc01.example.lan" || !devs[0].IsWindows() || devs[1].OSHint != "Linux (SSH erkannt)" {
		t.Fatalf("%+v", devs)
	}
}
