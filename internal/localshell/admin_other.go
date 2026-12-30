//go:build !windows

package localshell

import "context"

func systemAdminShells() []Shell { return nil }

func startAdmin(context.Context, Shell, int, int, uintptr, StepFunc) (Proc, error) {
	return nil, ErrUnsupported
}

// RunAdminHelper is the helper mode (Windows only).
func RunAdminHelper([]string) int { return exitUsage }
