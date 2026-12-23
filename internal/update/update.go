// Package update checks the release pages for a newer Raxoon,
// replaces the running EXE, and installs it per user (no admin rights).
// The internal Gitea comes first: the office firewall blocks EXE downloads
// from GitHub, which stays as the fallback for machines outside.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Source is a release page with a GitHub-compatible API (GitHub or Gitea).
type Source struct {
	Name string // shown to the user
	API  string // API base, e.g. https://api.github.com
	Repo string // owner/name
}

// Sources are asked in this order; on the same version the first one wins.
var Sources = []Source{
	{Name: "git.lrafs.net", API: "https://git.lrafs.net/api/v1", Repo: "beubl/Termix-Explorer"},
	{Name: "GitHub", API: "https://api.github.com", Repo: "Beseco/Termix-Importer"},
}

// AssetName is the release file that contains the program.
const AssetName = "Raxoon.exe"

// Release is a newer version available for download.
type Release struct {
	Version   string   `json:"version"`
	Notes     string   `json:"notes"`
	URL       string   `json:"url"`      // release page
	Download  string   `json:"download"` // EXE asset
	SHA256    string   `json:"sha256"`   // from an optional Raxoon.exe.sha256 asset
	Published string   `json:"published"`
	Source    string   `json:"source"`  // where Download comes from
	Mirrors   []Mirror `json:"mirrors"` // the same version elsewhere, tried if Download fails
}

// Mirror is another source offering the same version.
type Mirror struct {
	Source   string `json:"source"`
	Download string `json:"download"`
	SHA256   string `json:"sha256"`
}

// Client uses the system proxy (GitHub is outside the internal network).
var Client = &http.Client{Timeout: 60 * time.Second}

// ParseVersion turns "v2.8.0" into comparable numbers.
func ParseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) < 2 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(strings.SplitN(p, "-", 2)[0])
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Newer reports whether a is newer than b.
func Newer(a, b string) bool {
	va, ok1 := ParseVersion(a)
	vb, ok2 := ParseVersion(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

// Check returns the newest release that is newer than current and contains
// the EXE, or nil. Pre-releases and drafts are ignored. Every source is asked;
// an unreachable one is skipped, and only if all fail is that an error.
func Check(ctx context.Context, current string) (*Release, error) {
	var best *Release
	var errs []string
	for _, src := range Sources {
		rel, err := checkSource(ctx, src, current)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		switch {
		case rel == nil:
		case best == nil || Newer(rel.Version, best.Version):
			best = rel
		case rel.Version == best.Version:
			best.Mirrors = append(best.Mirrors, Mirror{Source: rel.Source, Download: rel.Download, SHA256: rel.SHA256})
		}
	}
	if len(errs) == len(Sources) && len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "; "))
	}
	return best, nil
}

func checkSource(ctx context.Context, src Source, current string) (*Release, error) {
	// per_page is GitHub's, limit is Gitea's name for the page size.
	req, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/repos/%s/releases?per_page=20&limit=20", src.API, src.Repo), nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Raxoon-Updater")
	resp, err := Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s nicht erreichbar: %w", src.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: HTTP %d", src.Name, resp.StatusCode)
	}
	var list []struct {
		Tag        string `json:"tag_name"`
		Body       string `json:"body"`
		HTMLURL    string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Published  string `json:"published_at"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, fmt.Errorf("%s: %w", src.Name, err)
	}
	var best *Release
	for _, r := range list {
		if r.Draft || r.Prerelease || !Newer(r.Tag, current) {
			continue
		}
		rel := Release{Version: strings.TrimPrefix(r.Tag, "v"), Notes: r.Body, URL: r.HTMLURL, Published: r.Published, Source: src.Name}
		var sumURL string
		for _, a := range r.Assets {
			switch a.Name {
			case AssetName:
				rel.Download = a.URL
			case AssetName + ".sha256":
				sumURL = a.URL
			}
		}
		if rel.Download == "" {
			continue
		}
		if best != nil && !Newer(rel.Version, best.Version) {
			continue
		}
		if sumURL != "" {
			rel.SHA256 = fetchSum(ctx, sumURL)
		}
		best = &rel
	}
	return best, nil
}

func fetchSum(ctx context.Context, url string) string {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	resp, err := Client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	f := strings.Fields(string(b))
	if len(f) == 0 || len(f[0]) != 64 {
		return ""
	}
	return strings.ToLower(f[0])
}

// Apply downloads the release and replaces exe (the running program: Windows
// allows renaming it). The old file stays as <exe>.old until the next start.
// If the download fails, the mirrors are tried in order.
func Apply(ctx context.Context, rel Release, exe string, progress func(done, total int64)) error {
	tries := append([]Mirror{{Source: rel.Source, Download: rel.Download, SHA256: rel.SHA256}}, rel.Mirrors...)
	tmp := exe + ".new"
	var first error
	for _, m := range tries {
		err := download(ctx, m, tmp, progress)
		if err == nil {
			first = nil
			break
		}
		if first == nil {
			first = err
		}
	}
	if first != nil {
		return first
	}
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("Programmdatei nicht ersetzbar: %w", err)
	}
	if err := os.Rename(tmp, exe); err != nil {
		_ = os.Rename(old, exe)
		return err
	}
	return nil
}

// download writes m to tmp and checks size and checksum; on error tmp is gone.
func download(ctx context.Context, m Mirror, tmp string, progress func(done, total int64)) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", m.Download, nil)
	req.Header.Set("User-Agent", "Raxoon-Updater")
	resp, err := Client.Do(req)
	if err != nil {
		return fmt.Errorf("Download fehlgeschlagen: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Download von %s: HTTP %d", m.Source, resp.StatusCode)
	}
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	var done int64
	buf := make([]byte, 256*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmp)
				return werr
			}
			h.Write(buf[:n])
			done += int64(n)
			if progress != nil {
				progress(done, resp.ContentLength)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmp)
			return fmt.Errorf("Download abgebrochen: %w", rerr)
		}
	}
	f.Close()
	if done < 1<<20 || (resp.ContentLength > 0 && done != resp.ContentLength) {
		os.Remove(tmp)
		return errors.New("Download unvollständig")
	}
	if m.SHA256 != "" && hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		os.Remove(tmp)
		return errors.New("Prüfsumme stimmt nicht — Update verworfen")
	}
	return nil
}

// Cleanup removes the leftover of a previous update.
func Cleanup(exe string) { _ = os.Remove(exe + ".old") }

// InstallDir is the per-user install location.
func InstallDir() string {
	base, _ := os.UserCacheDir() // %LOCALAPPDATA%
	return filepath.Join(base, "Programs", "Raxoon")
}

// Installed reports whether exe already runs from the install location.
func Installed(exe string) bool {
	a, err1 := filepath.Abs(exe)
	b, err2 := filepath.Abs(filepath.Join(InstallDir(), AssetName))
	return err1 == nil && err2 == nil && strings.EqualFold(a, b)
}

// LegacyInstallDir is the install location of the program under its old name
// (Termix Explorer). Old versions update the EXE there in place.
func LegacyInstallDir() string {
	base, _ := os.UserCacheDir()
	return filepath.Join(base, "Programs", "TermixExplorer")
}

// InLegacyInstall reports whether exe runs from the old install folder, e.g.
// after an old Termix Explorer replaced itself by the first Raxoon version.
func InLegacyInstall(exe string) bool {
	a, err := filepath.Abs(filepath.Dir(exe))
	b, err2 := filepath.Abs(LegacyInstallDir())
	return err == nil && err2 == nil && strings.EqualFold(a, b)
}

// CleanLegacyInstall removes the program files of the old install folder
// (EXE, .old, .new) and the folder if it is empty then. Data folders are not touched.
func CleanLegacyInstall() {
	dir := LegacyInstallDir()
	for _, n := range []string{"TermixExplorer.exe", "TermixExplorer.exe.old", "TermixExplorer.exe.new"} {
		_ = os.Remove(filepath.Join(dir, n))
	}
	_ = os.Remove(dir) // only succeeds when empty
}
