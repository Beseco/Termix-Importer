package store

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// legacyMarker is written into the new data folder after the take-over.
const legacyMarker = ".uebernommen-von-termixexplorer"

// MigrateLegacy copies the data of the program's old name (settings, login
// profiles, offline copy, asked folders, sync profiles, history ...) from
// oldDir into the new data folder, once, and the browser data (favourites,
// recents) from oldWebview into <Dir>/webview. Nothing is deleted or changed in
// the old folders. Existing files in the new folder are never overwritten.
// Secrets need no copying: secrets.Fallback finds the old entries.
func (s *Store) MigrateLegacy(oldDir, oldWebview string) (copied int) {
	if _, err := os.Stat(s.path(legacyMarker)); err == nil {
		return 0
	}
	if fi, err := os.Stat(oldDir); err == nil && fi.IsDir() {
		copied += copyTree(oldDir, s.Dir, func(rel string) bool {
			// temporary files, locks, the program copy for RDP (is rebuilt) and the webview are not taken
			first := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
			return first == "bin" || first == "webview" || strings.HasSuffix(rel, ".tmp") || strings.HasSuffix(rel, ".lock")
		})
	}
	if fi, err := os.Stat(oldWebview); err == nil && fi.IsDir() {
		if _, err := os.Stat(filepath.Join(s.Dir, "webview")); err != nil {
			copied += copyTree(oldWebview, filepath.Join(s.Dir, "webview"), nil)
		}
	}
	if copied > 0 {
		_ = os.WriteFile(s.path(legacyMarker), []byte("Einstellungen aus "+oldDir+" übernommen; der alte Ordner blieb unverändert.\n"), 0o600)
	}
	return copied
}

// copyTree copies src to dst without overwriting; skip(rel) excludes entries. Errors on single files are ignored.
func copyTree(src, dst string, skip func(rel string) bool) int {
	n := 0
	_ = filepath.Walk(src, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		if rel == "." {
			return nil
		}
		if skip != nil && skip(rel) {
			if fi.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if fi.IsDir() {
			_ = os.MkdirAll(target, 0o700)
			return nil
		}
		if !fi.Mode().IsRegular() {
			return nil
		}
		if _, err := os.Stat(target); err == nil {
			return nil
		}
		if copyFile(p, target) == nil {
			n++
		}
		return nil
	})
	return n
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	return out.Close()
}
