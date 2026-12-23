package xray

// BlockedPrivateCIDRs returns a copy of blockedPrivateCIDRs for external package tests.
func BlockedPrivateCIDRs() []string {
	return append([]string(nil), blockedPrivateCIDRs...)
}
