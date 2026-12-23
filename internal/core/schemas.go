package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

// Shared helpers exported for driver implementations in internal/driver/*.

// SHA256Hex returns the lowercase hex SHA-256 digest of b.
func SHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// NormalizeConfigMode validates and normalizes a node config_mode string.
func NormalizeConfigMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ConfigModeManaged:
		return ConfigModeManaged, nil
	case ConfigModeTemplate:
		return ConfigModeTemplate, nil
	case ConfigModeRaw:
		return ConfigModeRaw, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidConfigMode, mode)
	}
}

// ParseJSONObjectStrict parses a single JSON object strictly with size cap and trailing-token rejection.
func ParseJSONObjectStrict(raw string, maxBytes int, sentinel error) (map[string]any, error) {
	if len(raw) > maxBytes {
		return nil, fmt.Errorf("%w: %d bytes > limit %d", ErrConfigTooLarge, len(raw), maxBytes)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: config payload is empty", sentinel)
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, fmt.Errorf("%w: must be a valid JSON object", sentinel)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: trailing tokens after JSON object", sentinel)
	}
	return obj, nil
}

// MarshalJSONDeterministic marshals v with stable two-space indentation and trailing newline.
func MarshalJSONDeterministic(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// CloneJSONMap performs a JSON round-trip deep copy of a string-keyed map.
func CloneJSONMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return map[string]any{}
	}
	var cp map[string]any
	if err := json.Unmarshal(b, &cp); err != nil || cp == nil {
		return map[string]any{}
	}
	return cp
}

// SliceOfMaps extracts map elements from a JSON-decoded slice value.
func SliceOfMaps(v any) []map[string]any {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, item := range arr {
		if m, ok := item.(map[string]any); ok && m != nil {
			out = append(out, m)
		}
	}
	return out
}

// MapVal returns v as a map[string]any, or nil if it is not one.
func MapVal(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// FirstNonEmpty returns the first non-blank trimmed value from vals.
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// FindTargetNodeContext locates ctx.NodeName in ctx.State.Nodes (applying ctx.Nodes overrides)
// and verifies it matches expectedCoreType.
func FindTargetNodeContext(ctx RenderContext, expectedCoreType string) (NodeContext, error) {
	for _, n := range ctx.State.Nodes {
		if n.Name != ctx.NodeName {
			continue
		}
		nc := NodeContextFromNode(n)
		if ctx.Nodes != nil {
			if override, ok := ctx.Nodes[n.ID]; ok {
				nc = override
			}
		}
		if nc.EffectiveCoreType() != expectedCoreType {
			return NodeContext{}, fmt.Errorf("core: node %q uses core_type %q (expected %q)", n.Name, nc.EffectiveCoreType(), expectedCoreType)
		}
		return nc, nil
	}
	return NodeContext{}, fmt.Errorf("core: node %q not found in cluster state", ctx.NodeName)
}

// StrVal returns v as a string if it is one, or "".
func StrVal(v any) string {
	s, _ := v.(string)
	return s
}

// ValidateCoreLogFilePath validates a core log file path and rejects paths under /var/lib/waygate-agent.
func ValidateCoreLogFilePath(raw, fieldName string, sentinel error) error {
	if err := topology.ValidateLocalFilePath(raw, fieldName); err != nil {
		return fmt.Errorf("%w: %w", sentinel, err)
	}
	clean := strings.ToLower(path.Clean(raw))
	if clean == "/var/lib/waygate-agent" || strings.HasPrefix(clean, "/var/lib/waygate-agent/") {
		return fmt.Errorf("%w: %s must not write under /var/lib/waygate-agent", sentinel, fieldName)
	}
	return nil
}
