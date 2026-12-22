//go:build windows

package applock

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wtsapi32                       = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInformation = wtsapi32.NewProc("WTSQuerySessionInformationW")
	procWTSFreeMemory              = wtsapi32.NewProc("WTSFreeMemory")
	user32                         = windows.NewLazySystemDLL("user32.dll")
	procGetLastInputInfo           = user32.NewProc("GetLastInputInfo")
	procGetSystemMetrics           = user32.NewProc("GetSystemMetrics")
	procAllowSetForeground         = user32.NewProc("AllowSetForegroundWindow")
	kernel32                       = windows.NewLazySystemDLL("kernel32.dll")
	procGetTickCount               = kernel32.NewProc("GetTickCount")
	credui                         = windows.NewLazySystemDLL("credui.dll")
	procCredUIPrompt               = credui.NewProc("CredUIPromptForWindowsCredentialsW")
	procCredUnPack                 = credui.NewProc("CredUnPackAuthenticationBufferW")
	ole32                          = windows.NewLazySystemDLL("ole32.dll")
	procCoTaskMemFree              = ole32.NewProc("CoTaskMemFree")
	advapi32                       = windows.NewLazySystemDLL("advapi32.dll")
	procLogonUser                  = advapi32.NewProc("LogonUserW")
)

// SessionLocked reports whether Windows has locked the current session.
func SessionLocked() bool {
	const wtsSessionInfoEx = 25
	var buf *byte
	var n uint32
	r, _, _ := procWTSQuerySessionInformation.Call(0, 0xFFFFFFFF, wtsSessionInfoEx,
		uintptr(unsafe.Pointer(&buf)), uintptr(unsafe.Pointer(&n)))
	if r == 0 || buf == nil {
		return false
	}
	defer procWTSFreeMemory.Call(uintptr(unsafe.Pointer(buf)))
	if n < 20 {
		return false
	}
	// WTSINFOEXW{Level; Data{SessionId; SessionState; SessionFlags …}} — the
	// union is 8-byte aligned, so SessionFlags is at offset 16.
	// WTS_SESSIONSTATE_LOCK = 0 (Windows 8 and later).
	flags := *(*int32)(unsafe.Add(unsafe.Pointer(buf), 16))
	return flags == 0
}

// RemoteSession reports whether the explorer runs in a remote desktop
// session, where Windows Hello (fingerprint, camera, PIN device) is missing.
func RemoteSession() bool {
	const smRemoteSession = 0x1000
	r, _, _ := procGetSystemMetrics.Call(smRemoteSession)
	return r != 0
}

// IdleTime is the time since the last keyboard or mouse input (system-wide).
func IdleTime() time.Duration {
	var info struct {
		cbSize uint32
		dwTime uint32
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	if r, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		return 0
	}
	now, _, _ := procGetTickCount.Call()
	return time.Duration(uint32(now)-info.dwTime) * time.Millisecond
}

// ── Windows sign-in dialog ────────────────────────────────────────

type credUIInfo struct {
	cbSize         uint32
	hwndParent     uintptr
	pszMessageText *uint16
	pszCaptionText *uint16
	hbmBanner      uintptr
}

// PasswordVerifier shows the Windows security dialog for the signed-in user
// and lets Windows check the password (LogonUser). The account must be the
// one running the explorer. The password is wiped right after the check.
type PasswordVerifier struct{}

func (PasswordVerifier) Method() string { return "password" }

func (PasswordVerifier) Verify(parent uintptr, message string) error {
	const (
		errorCancelled            = 1223
		creduiwinEnumerateCurUser = 0x200
		credPackProtectedCreds    = 0x1
		logon32LogonInteractive   = 2
		logon32ProviderDefault    = 0
	)
	caption, _ := windows.UTF16PtrFromString("Raxoon entsperren")
	msg, _ := windows.UTF16PtrFromString(message)
	info := credUIInfo{hwndParent: parent, pszMessageText: msg, pszCaptionText: caption}
	info.cbSize = uint32(unsafe.Sizeof(info))

	var authPkg uint32
	var outBuf *byte
	var outSize uint32
	var save int32
	r, _, _ := procCredUIPrompt.Call(uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&authPkg)),
		0, 0, uintptr(unsafe.Pointer(&outBuf)), uintptr(unsafe.Pointer(&outSize)),
		uintptr(unsafe.Pointer(&save)), creduiwinEnumerateCurUser)
	if r == errorCancelled {
		return ErrCancelled
	}
	if r != 0 {
		return fmt.Errorf("Anmeldedialog: Fehler %d", r)
	}
	defer func() {
		clear(unsafe.Slice(outBuf, outSize))
		procCoTaskMemFree.Call(uintptr(unsafe.Pointer(outBuf)))
	}()

	user := make([]uint16, 514)
	domain := make([]uint16, 338)
	pass := make([]uint16, 1024)
	defer func() {
		for i := range pass {
			pass[i] = 0
		}
	}()
	nu, nd, np := uint32(len(user)), uint32(len(domain)), uint32(len(pass))
	r, _, err := procCredUnPack.Call(credPackProtectedCreds, uintptr(unsafe.Pointer(outBuf)), uintptr(outSize),
		uintptr(unsafe.Pointer(&user[0])), uintptr(unsafe.Pointer(&nu)),
		uintptr(unsafe.Pointer(&domain[0])), uintptr(unsafe.Pointer(&nd)),
		uintptr(unsafe.Pointer(&pass[0])), uintptr(unsafe.Pointer(&np)))
	if r == 0 {
		return fmt.Errorf("Anmeldedaten nicht lesbar: %v", err)
	}
	u, d := windows.UTF16ToString(user), windows.UTF16ToString(domain)
	if d == "" {
		if i := strings.Index(u, `\`); i > 0 {
			d, u = u[:i], u[i+1:]
		}
	}
	up, _ := windows.UTF16PtrFromString(u)
	var dp *uint16
	if d != "" {
		dp, _ = windows.UTF16PtrFromString(d)
	}
	var token windows.Token
	r, _, err = procLogonUser.Call(uintptr(unsafe.Pointer(up)), uintptr(unsafe.Pointer(dp)),
		uintptr(unsafe.Pointer(&pass[0])), logon32LogonInteractive, logon32ProviderDefault,
		uintptr(unsafe.Pointer(&token)))
	if r == 0 {
		if errno, ok := err.(syscall.Errno); ok && errno == windows.ERROR_LOGON_FAILURE {
			return errors.New("Benutzername oder Kennwort falsch")
		}
		return fmt.Errorf("Anmeldung fehlgeschlagen: %v", err)
	}
	defer token.Close()
	return sameUser(token)
}

// sameUser makes sure the verified account is the one running the explorer.
func sameUser(t windows.Token) error {
	got, err := t.GetTokenUser()
	if err != nil {
		return err
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	if !windows.EqualSid(got.User.Sid, me.User.Sid) {
		return errors.New("Bitte mit dem eigenen Windows-Konto entsperren")
	}
	return nil
}

// ── Windows Hello (via the helper, which can call WinRT) ────────────

// HelloVerifier uses Windows Hello (PIN, fingerprint, face) through
// TermixRdpHost.exe verify=1.
type HelloVerifier struct{ Helper string }

func (HelloVerifier) Method() string { return "hello" }

func (h HelloVerifier) Verify(parent uintptr, message string) error {
	// The helper may bring its dialog to the front (ASFW_ANY = 0xFFFFFFFF).
	procAllowSetForeground.Call(0xFFFFFFFF)
	args := []string{"verify=1", "message=" + message}
	if parent != 0 {
		// Binds the dialog to the Raxoon window (older helpers ignore it).
		args = append(args, "hwnd="+strconv.FormatUint(uint64(parent), 10))
	}
	out, err := exec.Command(h.Helper, args...).Output()
	res := strings.TrimSpace(string(out))
	switch {
	case res == "Verified":
		return nil
	case res == "Canceled":
		return ErrCancelled
	case err != nil && res == "":
		return fmt.Errorf("Windows Hello: %v", err)
	case res == "DeviceNotPresent", res == "NotConfiguredForUser", res == "DisabledByPolicy", res == "DeviceBusy":
		return fmt.Errorf("Windows Hello: %s: %w", res, ErrUnavailable)
	}
	return fmt.Errorf("Windows Hello: %s", res)
}

// HelloAvailable asks the helper whether Windows Hello is set up.
func HelloAvailable(helper string) bool {
	out, err := exec.Command(helper, "verify=check").Output()
	return err == nil && strings.TrimSpace(string(out)) == "Available"
}
