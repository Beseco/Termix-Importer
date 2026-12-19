// Package rdphost ships TermixRdpHost.exe, a tiny helper (host.cs) that hosts
// the Windows Remote Desktop ActiveX control. It can be handed the password
// directly — mstsc can't, and with Credential Guard Windows refuses saved
// credentials for Remote Desktop.
package rdphost

//go:generate go run ../../tools/buildrdphost .

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed TermixRdpHost.exe
var exe []byte

// Path extracts the helper (once per version) and returns its location.
func Path() (string, error) {
	sum := sha256.Sum256(exe)
	base, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "TermixExplorer", "bin")
	path := filepath.Join(dir, "TermixRdpHost-"+hex.EncodeToString(sum[:4])+".exe")
	if st, err := os.Stat(path); err == nil && st.Size() == int64(len(exe)) {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, exe, 0o700); err != nil {
		return "", err
	}
	return path, os.Rename(tmp, path)
}

// Options describe one session.
type Options struct {
	Server, User, Domain, Title string
	Port, Width, Height, Scale  int
	Window                      bool // own resizable window instead of being embedded
}

// Args builds the helper's command line (never contains the password).
func Args(o Options) []string {
	user, domain := o.User, o.Domain
	if i := strings.Index(user, `\`); i > 0 { // DOMAIN\user
		domain, user = user[:i], user[i+1:]
	}
	args := []string{"server=" + o.Server}
	add := func(k, v string) {
		if v != "" && v != "0" {
			args = append(args, k+"="+v)
		}
	}
	add("port", strconv.Itoa(o.Port))
	add("user", user)
	add("domain", domain)
	add("width", strconv.Itoa(o.Width))
	add("height", strconv.Itoa(o.Height))
	add("scale", strconv.Itoa(o.Scale))
	add("title", o.Title)
	if o.Window {
		args = append(args, "window=1")
	}
	return args
}
