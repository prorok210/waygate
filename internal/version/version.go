package version

import "fmt"

// Populated at link time via -ldflags.
var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

// String returns a human-readable build identifier without secrets.
func String(binary string) string {
	if binary == "" {
		binary = "waygate"
	}
	return fmt.Sprintf("%s %s (commit=%s, built=%s)", binary, Version, Commit, BuildDate)
}
