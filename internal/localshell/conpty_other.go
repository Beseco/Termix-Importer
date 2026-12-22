//go:build !windows

package localshell

const supported = false

func startProc(Shell, string, int, int) (Proc, error) { return nil, ErrUnsupported }
