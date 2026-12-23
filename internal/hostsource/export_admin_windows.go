package hostsource

import (
	"os"
	"path/filepath"
)

// adminKeyFile: %ProgramData%\Raxoon\export-keys.txt – normally only administrators can write there.
func adminKeyFile() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "Raxoon", "export-keys.txt")
}
