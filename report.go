package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/store"
)

func (a *App) SaveErrorReport() (bool, error) {
	return a.saveReport(func() (string, error) {
		return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
			Title:           "Fehlerbericht speichern",
			DefaultFilename: "Raxoon-Fehlerbericht-" + time.Now().Format("2006-01-02-150405") + ".zip",
			Filters:         []runtime.FileFilter{{DisplayName: "ZIP-Datei", Pattern: "*.zip"}},
		})
	})
}

func (a *App) saveReport(dialog func() (string, error)) (bool, error) {
	if a.locked() {
		return false, errLocked
	}
	path, err := dialog()
	if err != nil || path == "" {
		return false, err
	}
	if a.locked() {
		return false, errLocked
	}
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		return false, fmt.Errorf("Bitte einen Dateinamen mit der Endung .zip wählen")
	}
	s, err := a.store.Settings()
	if err != nil {
		return false, err
	}
	win, web := reportVersions()
	source := s.HostSource
	switch source {
	case "termix", "local", "central", "file", "export":
	default:
		source = "unbekannt"
	}
	info := fmt.Sprintf("Raxoon %s\nWindows %s\nWebView2 %s\nSpeicherort: %s\nApp-Sperre: %t\nAutomatische Updatesuche: %t\nZentrale: %s\n",
		Version, win, web, source, s.AppLock, s.UpdateCheck, reportCentral(a.bg(), s))
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	rdp := ""
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		rdp = filepath.Join(local, store.DataDirName, "rdphost.log")
	}
	for name, data := range map[string]string{
		"Bericht.txt": info,
		logName:       reportLog(filepath.Join(a.store.Dir, logName)),
		"rdphost.log": reportLog(rdp),
	} {
		w, err := z.Create(name)
		if err != nil {
			return false, err
		}
		if _, err = io.WriteString(w, data); err != nil {
			return false, err
		}
	}
	if err = z.Close(); err != nil {
		return false, err
	}
	if a.locked() {
		return false, errLocked
	}
	err = os.WriteFile(path, buf.Bytes(), 0600)
	return err == nil, err
}

var reportVersion = regexp.MustCompile(`^[0-9]{1,5}(\.[0-9]{1,5}){1,3}$`)

func reportCentral(ctx context.Context, s store.Settings) string {
	if s.HostSource != "central" || s.CentralURL == "" {
		return "nicht eingerichtet"
	}
	if s.CentralPin == "" {
		return "nicht geprüft (Zertifikat unbestätigt)"
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	c := hoststore.Central{URL: s.CentralURL, Pin: s.CentralPin}
	v, err := c.Version(ctx)
	if err != nil {
		return "nicht erreichbar"
	}
	if !reportVersion.MatchString(v) {
		return "erreichbar, Version unbekannt"
	}
	return "erreichbar, Version " + v
}

// Nur bekannte Ereignisse übernehmen. Freitext kann beliebige Geheimnisse
// enthalten, auch mehrzeilige Schlüssel, deren Anfang vor dem Ausschnitt liegt.
const reportLimit = 64 << 10

var reportEvent = regexp.MustCompile(`^([0-9]{4}[/\-][0-9]{2}[/\-][0-9]{2}[ T][0-9]{2}:[0-9]{2}:[0-9]{2} )?(` +
	`Raxoon wird normal beendet|Raxoon [0-9.]{1,20} gestartet|` +
	`Entsperren: (?:Anfrage|erfolgreich|abgebrochen|fehlgeschlagen|weiter mit Windows-Kennwort)|` +
	`Fehler der Oberfläche \(WebView2\), Raxoon (?:wird beendet|läuft weiter)|` +
	`(?:SSH|SFTP|RDP|VNC|Live-Zustand) Host [0-9]{1,10}: (?:verbunden|nicht verbunden|interner Fehler|SSH-Agent übersprungen|beendet)|` +
	`Zentrale|Anmeldeprofil|Administrator-Konsole|` +
	`Hello(?: mit Fensterbindung)?|` +
	`Reconnect(?: [0-9]{1,5}x[0-9]{1,5})?|` +
	`UpdateSessionDisplaySettings|panic|fatal error)(?:: 0x[0-9A-F]{8})?`)

func reportLog(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "Protokoll nicht verfügbar\n"
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return "Protokoll nicht verfügbar\n"
	}
	offset := max(int64(0), st.Size()-reportLimit)
	data, err := io.ReadAll(io.NewSectionReader(f, offset, reportLimit))
	if err != nil {
		return "Protokoll nicht lesbar\n"
	}
	if offset > 0 {
		_, data, _ = bytes.Cut(data, []byte("\n"))
	}
	var out strings.Builder
	hidden := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		event := reportEvent.FindString(line)
		if event == "" {
			if !hidden {
				out.WriteString("[geschwärzt]\n")
			}
			hidden = true
			continue
		}
		hidden = false
		out.WriteString(event)
		if event != line {
			out.WriteString(" …")
		}
		out.WriteByte('\n')
	}
	return out.String()
}
