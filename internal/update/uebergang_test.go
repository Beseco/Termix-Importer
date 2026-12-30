package update

// Nachweis für den Übergang Termix Explorer 2.x → Raxoon 3.x:
// Ein alter Explorer sucht in der Release-Liste nach „TermixExplorer.exe“ und nimmt
// die Release als Update, wenn ihr Tag eine höhere Version hat. Der Auswahlweg des
// alten Programms (Stand Tag v2.13.1, vor der Umbenennung) steht hier als Fixture.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
)

const altAssetName = "TermixExplorer.exe" // AssetName im Stand v2.13.1

// altChoose ist die Release-Auswahl des alten Explorers 1:1 (internal/update, v2.13.1):
// Entwürfe und Vorabversionen überspringen, nur Tags mit höherer Version, nur Releases
// mit der Datei TermixExplorer.exe; die höchste gewinnt. Gibt Version, Download-Adresse
// und Prüfsummen-Adresse zurück.
func altChoose(apiURL, current string) (version, download, sumURL string, err error) {
	resp, err := http.Get(apiURL + "/repos/o/r/releases?per_page=20&limit=20")
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	var list []struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return "", "", "", err
	}
	for _, r := range list {
		if r.Draft || r.Prerelease || !Newer(r.Tag, current) {
			continue
		}
		var dl, sum string
		for _, a := range r.Assets {
			switch a.Name {
			case altAssetName:
				dl = a.URL
			case altAssetName + ".sha256":
				sum = a.URL
			}
		}
		if dl == "" {
			continue
		}
		if version != "" && !Newer(strings.TrimPrefix(r.Tag, "v"), version) {
			continue
		}
		version, download, sumURL = strings.TrimPrefix(r.Tag, "v"), dl, sum
	}
	return version, download, sumURL, nil
}

// So sieht die Release-Seite nach dem Workflow aus: beide Dateinamen mit Prüfsummen.
const releaseRaxoon3 = `[
 {"tag_name":"v3.2.0-beta.1","prerelease":true,"assets":[
   {"name":"Raxoon.exe","browser_download_url":"%[1]s/beta"},
   {"name":"TermixExplorer.exe","browser_download_url":"%[1]s/beta"}]},
 {"tag_name":"v3.1.0","body":"Raxoon","assets":[
   {"name":"Raxoon.exe","browser_download_url":"%[1]s/exe"},
   {"name":"Raxoon.exe.sha256","browser_download_url":"%[1]s/sum"},
   {"name":"TermixExplorer.exe","browser_download_url":"%[1]s/exe"},
   {"name":"TermixExplorer.exe.sha256","browser_download_url":"%[1]s/sum"}]},
 {"tag_name":"v2.13.1","assets":[
   {"name":"TermixExplorer.exe","browser_download_url":"%[1]s/old"}]}]`

func TestAlterExplorerFindetRaxoon3(t *testing.T) {
	payload := []byte(strings.Repeat("R", 2<<20))
	src := newFake(t, releaseRaxoon3, payload)
	for _, cur := range []string{"2.12.0", "2.13.0", "2.13.1"} {
		v, dl, sum, err := altChoose(src.srv.URL+"/api", cur)
		if err != nil {
			t.Fatal(err)
		}
		if v != "3.1.0" || dl != src.srv.URL+"/exe" || sum != src.srv.URL+"/sum" {
			t.Fatalf("alter Explorer %s wählt falsch: %q %q %q", cur, v, dl, sum)
		}
		// Download wie im alten Programm: Prüfsumme der Datei muss zur .sha256 passen.
		resp, _ := http.Get(dl)
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		sr, _ := http.Get(sum)
		sb, _ := io.ReadAll(sr.Body)
		sr.Body.Close()
		h := sha256.Sum256(b)
		if f := strings.Fields(string(sb)); len(f) == 0 || f[0] != hex.EncodeToString(h[:]) {
			t.Fatal("Prüfsumme passt nicht")
		}
	}
	// Vorabversion (Bindestrich) erreicht den alten Explorer nicht, auch wenn sie höher ist.
	src.list = `[{"tag_name":"v3.2.0-beta.1","prerelease":true,"assets":[{"name":"TermixExplorer.exe","browser_download_url":"%[1]s/beta"}]}]`
	if v, _, _, _ := altChoose(src.srv.URL+"/api", "2.13.1"); v != "" {
		t.Fatalf("Vorabversion erreichte alten Explorer: %s", v)
	}
	// Ein Release nur mit Raxoon.exe (ohne Kopie) würde der alte Explorer übersehen – darum die Kopie.
	src.list = `[{"tag_name":"v3.1.0","assets":[{"name":"Raxoon.exe","browser_download_url":"%[1]s/exe"}]}]`
	if v, _, _, _ := altChoose(src.srv.URL+"/api", "2.13.1"); v != "" {
		t.Fatalf("ohne TermixExplorer.exe darf der alte Explorer nichts finden: %s", v)
	}
}

func TestRaxoon3Auswahl(t *testing.T) {
	payload := []byte(strings.Repeat("R", 2<<20))
	src := newFake(t, releaseRaxoon3, payload)
	withSources(t, src.source("A"))
	ctx := context.Background()

	// Raxoon 2.x/3.0 bekommt 3.1.0, aber nie die Vorabversion.
	for _, cur := range []string{"2.13.1", "3.0.0"} {
		rel, err := Check(ctx, cur)
		if err != nil || rel == nil || rel.Version != "3.1.0" || rel.SHA256 == "" {
			t.Fatalf("%s: %+v %v", cur, rel, err)
		}
	}
	// Das neueste Raxoon hält sich selbst nicht für veraltet; auch die Vorabversion löst nichts aus.
	for _, cur := range []string{"3.1.0", "3.1.1"} {
		if rel, _ := Check(ctx, cur); rel != nil {
			t.Fatalf("%s hält sich für veraltet: %+v", cur, rel)
		}
	}
	// Der Download der Prüfsummen-Datei und der EXE klappt von Ende zu Ende.
	rel, _ := Check(ctx, "2.13.1")
	exe := t.TempDir() + "/" + AssetName
	_ = os.WriteFile(exe, []byte("alt"), 0o755)
	if err := Apply(ctx, *rel, exe, nil); err != nil {
		t.Fatal(err)
	}
}

// Die Versionsnummer im Code muss vergleichbar sein, sich selbst nicht als veraltet
// halten und ein Tag ergeben, das ein alter Explorer als neuer erkennt.
func TestCodeVersionImUebergang(t *testing.T) {
	src, err := os.ReadFile("../../app.go")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const Version = "([^"]+)"`).FindSubmatch(src)
	if m == nil {
		t.Fatal("Version in app.go nicht gefunden")
	}
	v := string(m[1])
	if _, ok := ParseVersion(v); !ok || strings.Contains(v, "-") {
		t.Fatalf("Version %q nicht vergleichbar oder Vorabversion", v)
	}
	if Newer("v"+v, v) || Newer(v, "v"+v) {
		t.Fatalf("Version %s hält sich für veraltet", v)
	}
	if strings.HasPrefix(v, "3.") && !Newer("v"+v, "2.13.1") {
		t.Fatalf("Tag v%s wäre für einen alten Explorer nicht neuer als 2.13.1", v)
	}
}

// Der Bauweg muss Tags v2.* und v3.* bauen und die EXE unter beiden Namen mit Prüfsumme anhängen.
func TestReleaseWorkflowBautV3(t *testing.T) {
	b, err := os.ReadFile("../../.github/workflows/release-v2.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`"v2.*"`, `"v3.*"`, "needs: zentrale", `$paket "$paket.sha256"`, "build/bin/Raxoon.exe.sha256", "build/bin/TermixExplorer.exe.sha256", "--prerelease"} {
		if !strings.Contains(s, want) {
			t.Errorf("Workflow enthält %s nicht", want)
		}
	}
	// Der Dateiname der Kopie muss genau der Name sein, den alte Explorer suchen.
	if !strings.Contains(s, fmt.Sprintf("build/bin/%s ", altAssetName)) && !strings.Contains(s, "build/bin/"+altAssetName) {
		t.Error("Kopie unter altem Namen fehlt")
	}
}

// Das Release trägt zusätzlich das Server-Paket der Zentrale. Der Updater (neu und alt) darf
// trotzdem nur das Windows-Programm samt dessen Prüfsumme nehmen.
func TestServerPaketStoertUpdaterNicht(t *testing.T) {
	const paket = `{"name":"raxoon-zentrale-3.1.1.tar.gz","browser_download_url":"%[1]s/falsch"},
   {"name":"raxoon-zentrale-3.1.1.tar.gz.sha256","browser_download_url":"%[1]s/falsch"}`
	payload := []byte(strings.Repeat("X", 2<<20))
	src := newFake(t, `[{"tag_name":"v3.1.1","assets":[`+paket+`,
   {"name":"Raxoon.exe","browser_download_url":"%[1]s/exe"},
   {"name":"Raxoon.exe.sha256","browser_download_url":"%[1]s/sum"},
   {"name":"TermixExplorer.exe","browser_download_url":"%[1]s/exe"},
   {"name":"TermixExplorer.exe.sha256","browser_download_url":"%[1]s/sum"}]}]`, payload)
	withSources(t, src.source("A"))
	rel, err := Check(context.Background(), "3.1.0")
	sum := sha256.Sum256(payload)
	if err != nil || rel == nil || rel.Download != src.srv.URL+"/exe" || rel.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("%+v %v", rel, err)
	}
	if _, down, sumURL, err := altChoose(src.srv.URL+"/api", "2.13.1"); err != nil || down != src.srv.URL+"/exe" || sumURL != src.srv.URL+"/sum" {
		t.Fatalf("alter Explorer: %q %q %v", down, sumURL, err)
	}
	nur := newFake(t, `[{"tag_name":"v3.1.1","assets":[`+paket+`]}]`, payload)
	withSources(t, nur.source("A"))
	if rel, err := Check(context.Background(), "3.1.0"); err != nil || rel != nil {
		t.Fatalf("Server-Paket als Update angeboten: %+v %v", rel, err)
	}
}
