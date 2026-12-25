package main

import (
	"errors"
	"path"
	"path/filepath"
	"sync"

	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/filexfer"
	"termix-explorer/internal/sshterm"
)

// fileSession is one open "Dateien" tab.
type fileSession struct {
	conn *sshterm.Conn
	fs   *filexfer.FS
	mu   sync.Mutex // one transfer at a time per tab
}

var (
	filesMu sync.Mutex
	files   = map[string]*fileSession{}
)

// FilesOpen connects the file transfer tab sid to an SSH host (same login,
// jump hosts and host-key checks as the terminal). Returns the start folder.
func (a *App) FilesOpen(sid string, id int, user, password, trustKey string, remember bool) (res SSHResult) {
	if a.locked() {
		return SSHResult{Code: "error", Message: errLocked.Error()}
	}
	h, err := a.cached(id)
	if err != nil {
		return SSHResult{Code: "error", Message: err.Error()}
	}
	ctx, done := a.sess.begin(sid)
	defer done()
	defer func() { logResult("Dateien", id, &res) }()
	defer caught("Dateien", id, &res)
	a.logAttempt("Dateien", h, password != "")
	tgt, res, ok := a.sshTarget(attempt{ctx, sid}, h, user, password, trustKey)
	if !ok {
		return res
	}
	var c *sftp.Client
	conn, err := sshterm.DialWith(a.sshConfig(ctx, sid, h), tgt, sshterm.StepFiles, func(conn *sshterm.Conn) (err error) {
		c, err = sftp.NewClient(conn.Client)
		return err
	})
	var use *sshterm.UseError
	if err != nil && !errors.As(err, &use) {
		return a.teamRefused(attempt{ctx, sid}, h, password, sshFailure(res, err), err)
	}
	if err != nil {
		res.Code, res.Message = "error", "Der Server bietet keine Dateiübertragung (SFTP) an: "+err.Error()
		return res
	}
	a.rememberer(h, "ssh", password, remember)()
	fs := filexfer.New(c)
	a.closeFiles(sid)
	if ctx.Err() != nil { // the tab was closed at the last moment
		fs.Close()
		conn.Close()
		res.Code, res.Message = sshterm.CodeCancelled, "Verbindung abgebrochen"
		return res
	}
	filesMu.Lock()
	files[sid] = &fileSession{conn: conn, fs: fs}
	filesMu.Unlock()
	res.OK = true
	res.Message = fs.Home()
	return res
}

func (a *App) fileSession(sid string) (*fileSession, error) {
	if a.locked() {
		return nil, errLocked
	}
	filesMu.Lock()
	defer filesMu.Unlock()
	if f := files[sid]; f != nil {
		return f, nil
	}
	return nil, errors.New("Verbindung getrennt — bitte neu verbinden")
}

// FileListing is a directory for the UI.
type FileListing struct {
	Path    string           `json:"path"`
	Entries []filexfer.Entry `json:"entries"`
}

func (a *App) FilesList(sid, dir string) (FileListing, error) {
	f, err := a.fileSession(sid)
	if err != nil {
		return FileListing{}, err
	}
	p, entries, err := f.fs.List(dir)
	return FileListing{Path: p, Entries: entries}, err
}

func (a *App) progress2(sid string) filexfer.Progress {
	return func(name string, done, total int64) {
		runtime.EventsEmit(a.ctx, "files:progress", sid, name, done, total)
	}
}

// FilesDownload asks where to save and downloads the given files.
// One file: save dialog; several: folder dialog. Returns the target ("" = cancelled).
func (a *App) FilesDownload(sid string, remotes []string) (string, error) {
	f, err := a.fileSession(sid)
	if err != nil || len(remotes) == 0 {
		return "", err
	}
	var targets []string
	var shown string
	if len(remotes) == 1 {
		p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "Datei speichern", DefaultFilename: path.Base(remotes[0])})
		if err != nil || p == "" {
			return "", err
		}
		targets, shown = []string{p}, p
	} else {
		dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Zielordner für den Download"})
		if err != nil || dir == "" {
			return "", err
		}
		for _, r := range remotes {
			targets = append(targets, joinLocal(dir, path.Base(r)))
		}
		shown = dir
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, r := range remotes {
		if err := f.fs.Download(r, targets[i], a.progress2(sid)); err != nil {
			return "", err
		}
	}
	return shown, nil
}

// FilesUpload asks for files (or a folder) and uploads them into dir.
func (a *App) FilesUpload(sid, dir string, folder bool) (int, error) {
	f, err := a.fileSession(sid)
	if err != nil {
		return 0, err
	}
	var locals []string
	if folder {
		d, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Ordner hochladen"})
		if err != nil || d == "" {
			return 0, err
		}
		locals = []string{d}
	} else {
		locals, err = runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Dateien hochladen"})
		if err != nil || len(locals) == 0 {
			return 0, err
		}
	}
	return a.upload(sid, f, dir, locals)
}

// FilesUploadPaths uploads files dropped onto the tab.
func (a *App) FilesUploadPaths(sid, dir string, locals []string) (int, error) {
	f, err := a.fileSession(sid)
	if err != nil {
		return 0, err
	}
	return a.upload(sid, f, dir, locals)
}

func (a *App) upload(sid string, f *fileSession, dir string, locals []string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, l := range locals {
		if err := f.fs.Upload(l, dir, a.progress2(sid)); err != nil {
			return i, err
		}
	}
	return len(locals), nil
}

func (a *App) FilesMkdir(sid, dir, name string) error {
	f, err := a.fileSession(sid)
	if err != nil {
		return err
	}
	return f.fs.Mkdir(dir, name)
}

func (a *App) FilesRename(sid, p, name string) error {
	f, err := a.fileSession(sid)
	if err != nil {
		return err
	}
	return f.fs.Rename(p, name)
}

func (a *App) FilesRemove(sid string, paths []string) error {
	f, err := a.fileSession(sid)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range paths {
		if err := f.fs.Remove(p); err != nil {
			return err
		}
	}
	return nil
}

// FilesClose also cancels an attempt that is still running.
func (a *App) FilesClose(sid string) {
	a.sess.cancel(sid)
	a.closeFiles(sid)
}

func (a *App) closeFiles(sid string) {
	filesMu.Lock()
	f := files[sid]
	delete(files, sid)
	filesMu.Unlock()
	if f != nil {
		f.fs.Close()
		f.conn.Close()
	}
}

func closeAllFiles() {
	filesMu.Lock()
	all := files
	files = map[string]*fileSession{}
	filesMu.Unlock()
	for _, f := range all {
		f.fs.Close()
		f.conn.Close()
	}
}

func joinLocal(dir, name string) string { return filepath.Join(dir, filepath.Base(name)) }
