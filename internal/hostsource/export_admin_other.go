//go:build !windows

package hostsource

func adminKeyFile() string { return "/etc/raxoon/export-keys.txt" }
