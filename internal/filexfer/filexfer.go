// Package filexfer is the file transfer (SFTP) behind the "Dateien" tab.
package filexfer

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

// Entry is one file or directory.
type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Dir      bool   `json:"dir"`
	Link     bool   `json:"link"`
	Size     int64  `json:"size"`
	Mode     string `json:"mode"`
	Modified string `json:"modified"`
}

// FS is a remote file system.
type FS struct {
	c *sftp.Client
}

func New(c *sftp.Client) *FS { return &FS{c: c} }

func (f *FS) Close() error { return f.c.Close() }

// Home is the start directory (the login directory).
func (f *FS) Home() string {
	if wd, err := f.c.Getwd(); err == nil && wd != "" {
		return wd
	}
	return "/"
}

// List returns a directory, directories first, then by name.
func (f *FS) List(dir string) (string, []Entry, error) {
	dir = clean(dir)
	infos, err := f.c.ReadDir(dir)
	if err != nil {
		return dir, nil, friendly(err)
	}
	out := make([]Entry, 0, len(infos))
	for _, fi := range infos {
		e := Entry{Name: fi.Name(), Path: path.Join(dir, fi.Name()), Size: fi.Size(),
			Mode: fi.Mode().String(), Modified: fi.ModTime().Format(time.RFC3339)}
		if fi.Mode()&os.ModeSymlink != 0 {
			e.Link = true
			if st, err := f.c.Stat(e.Path); err == nil {
				e.Dir = st.IsDir()
			}
		} else {
			e.Dir = fi.IsDir()
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return dir, out, nil
}

// Progress reports transferred bytes of the current file.
type Progress func(name string, done, total int64)

type counter struct {
	n     int64
	total int64
	name  string
	fn    Progress
	last  time.Time
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	if c.fn != nil && (time.Since(c.last) > 150*time.Millisecond || c.n == c.total) {
		c.last = time.Now()
		c.fn(c.name, c.n, c.total)
	}
	return len(p), nil
}

// Download copies a remote file to local (written as .part, renamed when complete).
func (f *FS) Download(remote, local string, progress Progress) error {
	src, err := f.c.Open(remote)
	if err != nil {
		return friendly(err)
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return friendly(err)
	}
	if st.IsDir() {
		return errors.New("Ordner können nicht heruntergeladen werden — bitte Dateien wählen")
	}
	tmp := local + ".part"
	dst, err := os.Create(tmp)
	if err != nil {
		return err
	}
	c := &counter{total: st.Size(), name: path.Base(remote), fn: progress}
	_, err = io.Copy(io.MultiWriter(dst, c), src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return fmt.Errorf("Download von %s abgebrochen: %w", path.Base(remote), err)
	}
	if c.fn != nil {
		c.fn(c.name, c.n, c.total)
	}
	_ = os.Remove(local)
	return os.Rename(tmp, local)
}

// Upload copies a local file or folder (recursively) into remoteDir.
func (f *FS) Upload(local, remoteDir string, progress Progress) error {
	st, err := os.Stat(local)
	if err != nil {
		return err
	}
	target := path.Join(clean(remoteDir), filepath.Base(local))
	if st.IsDir() {
		if err := f.c.MkdirAll(target); err != nil {
			return friendly(err)
		}
		entries, err := os.ReadDir(local)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := f.Upload(filepath.Join(local, e.Name()), target, progress); err != nil {
				return err
			}
		}
		return nil
	}
	src, err := os.Open(local)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := target + ".part"
	dst, err := f.c.Create(tmp)
	if err != nil {
		return friendly(err)
	}
	c := &counter{total: st.Size(), name: filepath.Base(local), fn: progress}
	_, err = io.Copy(io.MultiWriter(dst, c), src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = f.c.Remove(tmp)
		return fmt.Errorf("Upload von %s abgebrochen: %w", filepath.Base(local), friendly(err))
	}
	if c.fn != nil {
		c.fn(c.name, c.n, c.total)
	}
	_ = f.c.Remove(target)
	if err := f.c.Rename(tmp, target); err != nil {
		return friendly(err)
	}
	_ = f.c.Chmod(target, st.Mode().Perm())
	return nil
}

func (f *FS) Mkdir(dir, name string) error {
	if err := validName(name); err != nil {
		return err
	}
	return friendly(f.c.Mkdir(path.Join(clean(dir), name)))
}

func (f *FS) Rename(p, newName string) error {
	if err := validName(newName); err != nil {
		return err
	}
	return friendly(f.c.Rename(p, path.Join(path.Dir(p), newName)))
}

// Remove deletes a file, or a folder with everything in it. Symlinks are
// removed themselves, never followed.
func (f *FS) Remove(p string) error {
	p = clean(p)
	if p == "/" || p == "." {
		return errors.New("Das Wurzelverzeichnis wird nicht gelöscht")
	}
	fi, err := f.c.Lstat(p)
	if err != nil {
		return friendly(err)
	}
	if !fi.IsDir() {
		return friendly(f.c.Remove(p))
	}
	entries, err := f.c.ReadDir(p)
	if err != nil {
		return friendly(err)
	}
	for _, e := range entries {
		if err := f.Remove(path.Join(p, e.Name())); err != nil {
			return err
		}
	}
	return friendly(f.c.RemoveDirectory(p))
}

func clean(p string) string {
	if p == "" {
		return "/"
	}
	return path.Clean(strings.ReplaceAll(p, `\`, "/"))
}

func validName(n string) error {
	if strings.TrimSpace(n) == "" || strings.ContainsAny(n, `/\`) || n == "." || n == ".." {
		return errors.New("Ungültiger Name")
	}
	return nil
}

func friendly(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, os.ErrPermission):
		return errors.New("Keine Berechtigung")
	case errors.Is(err, os.ErrNotExist):
		return errors.New("Nicht gefunden")
	case errors.Is(err, os.ErrExist):
		return errors.New("Existiert bereits")
	}
	return err
}
