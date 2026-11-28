package ipmgmt

import (
	"fmt"
	"net/netip"
	"strings"
)

var manualAllowedKeys = map[string]struct{}{
	"label": {},
	"notes": {},
	"ipv4":  {},
	"ipv6":  {},
}

// ManualProvider implements the universal VPS-agnostic manual IP mode.
// It makes no external API calls and validates operator-supplied IPv4/IPv6
// addresses fail-closed.
type ManualProvider struct {
	label string
}

func newManualProvider(cfg map[string]string) (*ManualProvider, error) {
	p := &ManualProvider{}
	if err := p.ValidateConfig(cfg); err != nil {
		return nil, err
	}
	if cfg != nil {
		p.label = strings.TrimSpace(cfg["label"])
	}
	return p, nil
}

// Kind returns "manual".
func (p *ManualProvider) Kind() string {
	return ProviderKindManual
}

// Capabilities reports that manual mode requires operator-supplied IPs and
// cannot automatically allocate IPs or manage DNS records.
func (p *ManualProvider) Capabilities() Capabilities {
	return Capabilities{
		CanAllocateIP:    false,
		CanManageDNS:     false,
		RequiresManualIP: true,
		CanRotateIP:      false,
		CanRebootServer:  false,
		RotationFlow:     nil,
	}
}

// ValidateConfig validates manual provider configuration fail-closed.
func (p *ManualProvider) ValidateConfig(cfg map[string]string) error {
	if err := validateAllowedConfigKeys(cfg, manualAllowedKeys); err != nil {
		return err
	}
	if ipv4 := strings.TrimSpace(cfg["ipv4"]); ipv4 != "" {
		if _, err := ValidatePublicIPFamily(ipv4, FamilyIPv4); err != nil {
			return fmt.Errorf("%w: ipv4: %w", ErrInvalidConfig, err)
		}
	}
	if ipv6 := strings.TrimSpace(cfg["ipv6"]); ipv6 != "" {
		if _, err := ValidatePublicIPFamily(ipv6, FamilyIPv6); err != nil {
			return fmt.Errorf("%w: ipv6: %w", ErrInvalidConfig, err)
		}
	}
	return nil
}

// ValidateIP validates a single operator-supplied public IPv4 or IPv6 address.
func (p *ManualProvider) ValidateIP(raw string) (netip.Addr, string, error) {
	return ValidatePublicIP(raw)
}

// ValidateIPPair validates an operator-supplied IPv4/IPv6 pair fail-closed.
// At least one of ipv4 or ipv6 must be non-empty.
func (p *ManualProvider) ValidateIPPair(ipv4, ipv6 string) error {
	v4 := strings.TrimSpace(ipv4)
	v6 := strings.TrimSpace(ipv6)
	if v4 == "" && v6 == "" {
		return fmt.Errorf("%w: at least one of ipv4 or ipv6 must be specified", ErrInvalidIP)
	}
	if v4 != "" {
		if _, err := ValidatePublicIPFamily(v4, FamilyIPv4); err != nil {
			return fmt.Errorf("ipv4: %w", err)
		}
	}
	if v6 != "" {
		if _, err := ValidatePublicIPFamily(v6, FamilyIPv6); err != nil {
			return fmt.Errorf("ipv6: %w", err)
		}
	}
	return nil
}

// String returns a safe log representation with no secrets.
func (p *ManualProvider) String() string {
	return fmt.Sprintf("manualProvider{label=%q}", p.label)
}

// CloseIdleConnections is a no-op for ManualProvider (no outbound HTTP client).
func (p *ManualProvider) CloseIdleConnections() {}
