//go:build windows

package connect

import "golang.org/x/sys/windows/registry"

// setUsernameHint stores the username mstsc pre-fills for a server.
func setUsernameHint(server, user string) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER,
		`Software\Microsoft\Terminal Server Client\Servers\`+server, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.SetStringValue("UsernameHint", user)
}
