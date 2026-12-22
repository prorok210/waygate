package sub

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	maxTemplateNestingDepth = 32
	maxTemplateYAMLNodes    = 4096
	proxyListSentinel       = "__WAYGATE_PROXIES__"
)

var clashAllowedTopKeys = map[string]struct{}{
	"port":                      {},
	"socks-port":                {},
	"redir-port":                {},
	"tproxy-port":               {},
	"mixed-port":                {},
	"allow-lan":                 {},
	"bind-address":              {},
	"mode":                      {},
	"log-level":                 {},
	"ipv6":                      {},
	"unified-delay":             {},
	"tcp-concurrent":            {},
	"find-process-mode":         {},
	"global-client-fingerprint": {},
	"geodata-mode":              {},
	"geo-auto-update":           {},
	"geo-update-interval":       {},
	"profile":                   {},
	"sniffer":                   {},
	"tun":                       {},
	"dns":                       {},
	"ntp":                       {},
	"proxies":                   {},
	"proxy-groups":              {},
	"rules":                     {},
	"rule-providers":            {},
}

var singboxAllowedTopKeys = map[string]struct{}{
	"log":          {},
	"dns":          {},
	"ntp":          {},
	"certificate":  {},
	"inbounds":     {},
	"outbounds":    {},
	"route":        {},
	"experimental": {},
}

var xrayJSONAllowedTopKeys = map[string]struct{}{
	"log":              {},
	"api":              {},
	"dns":              {},
	"routing":          {},
	"policy":           {},
	"inbounds":         {},
	"outbounds":        {},
	"stats":            {},
	"reverse":          {},
	"fakedns":          {},
	"metrics":          {},
	"observatory":      {},
	"burstObservatory": {},
}

func effectiveRenderOptions(p *Profile, opts RenderOptions) RenderOptions {
	if p == nil || p.RenderOptions == nil {
		return opts
	}
	out := *p.RenderOptions
	if opts.ClashTemplate != "" {
		out.ClashTemplate = opts.ClashTemplate
	}
	if opts.SingboxTemplate != "" {
		out.SingboxTemplate = opts.SingboxTemplate
	}
	if opts.XrayJSONTemplate != "" {
		out.XrayJSONTemplate = opts.XrayJSONTemplate
	}
	if opts.SingboxCompat != "" {
		out.SingboxCompat = opts.SingboxCompat
	}
	return out
}

func prevalidateRawTemplate(raw string) error {
	if len(raw) > MaxClientTemplateBytes {
		return fmt.Errorf("%w: template exceeds %d bytes", ErrInvalidClientTemplate, MaxClientTemplateBytes)
	}
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%w: template must not be empty", ErrInvalidClientTemplate)
	}
	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if b == '\t' || b == '\n' || b == '\r' {
			continue
		}
		if b < 0x20 || b == 0x7f {
			return fmt.Errorf("%w: template contains forbidden control character", ErrInvalidClientTemplate)
		}
	}
	if !utf8.ValidString(raw) {
		return fmt.Errorf("%w: template must be valid UTF-8", ErrInvalidClientTemplate)
	}
	return nil
}

func parseAndValidateJSONTemplate(raw string, allowedTopKeys map[string]struct{}, protectedArrayKey string) (map[string]any, error) {
	if raw == "" {
		return nil, nil
	}
	if err := prevalidateRawTemplate(raw); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var parsed map[string]any
	if err := dec.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: parse json: %w", ErrInvalidClientTemplate, err)
	}
	if parsed == nil {
		return nil, fmt.Errorf("%w: template must be a JSON object", ErrInvalidClientTemplate)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("%w: trailing content after JSON object", ErrInvalidClientTemplate)
	}
	cleanAny, err := normalizeTemplateValue(parsed, 0)
	if err != nil {
		return nil, err
	}
	cleanMap, ok := cleanAny.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: template must be an object", ErrInvalidClientTemplate)
	}
	if err := validateTopLevelTemplateMap(cleanMap, allowedTopKeys, protectedArrayKey); err != nil {
		return nil, err
	}
	return cleanMap, nil
}

func parseAndValidateYAMLTemplate(raw string, allowedTopKeys map[string]struct{}, protectedArrayKey string) (map[string]any, error) {
	if raw == "" {
		return nil, nil
	}
	if err := prevalidateRawTemplate(raw); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		return parseAndValidateJSONTemplate(trimmed, allowedTopKeys, protectedArrayKey)
	}
	parsed, err := parseStrictTemplateYAML(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidClientTemplate, err)
	}
	cleanAny, err := normalizeTemplateValue(parsed, 0)
	if err != nil {
		return nil, err
	}
	cleanMap, ok := cleanAny.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: template root must be a YAML mapping", ErrInvalidClientTemplate)
	}
	if err := validateTopLevelTemplateMap(cleanMap, allowedTopKeys, protectedArrayKey); err != nil {
		return nil, err
	}
	return cleanMap, nil
}

func validateTopLevelTemplateMap(m map[string]any, allowedTopKeys map[string]struct{}, protectedArrayKey string) error {
	for k, v := range m {
		if _, ok := allowedTopKeys[k]; !ok {
			return fmt.Errorf("%w: unsupported top-level key %q", ErrInvalidClientTemplate, k)
		}
		if protectedArrayKey != "" && k == protectedArrayKey {
			if err := validateProtectedEmptyArray(v, protectedArrayKey); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateProtectedEmptyArray(v any, key string) error {
	if v == nil {
		return nil
	}
	arr, ok := v.([]any)
	if !ok {
		return fmt.Errorf("%w: %q must be empty or omitted", ErrInvalidClientTemplate, key)
	}
	if len(arr) > 0 {
		return fmt.Errorf("%w: overriding non-empty %q is not allowed", ErrInvalidClientTemplate, key)
	}
	return nil
}

// validateSingBoxTemplateOutbounds allows either empty/omitted "outbounds" or
// custom selector/urltest group outbounds where at least one group references
// proxyListSentinel inside its "outbounds" list.
func validateSingBoxTemplateOutbounds(tplMap map[string]any) error {
	raw, exists := tplMap["outbounds"]
	if !exists || raw == nil {
		return nil
	}
	arr, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("%w: \"outbounds\" must be an array", ErrInvalidClientTemplate)
	}
	if len(arr) == 0 {
		return nil
	}
	seenTags := make(map[string]struct{}, len(arr))
	hasSentinel := false
	for _, item := range arr {
		gm, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: template outbound entry must be an object", ErrInvalidClientTemplate)
		}
		usedSentinel, err := validateSingBoxTemplateGroup(gm, seenTags)
		if err != nil {
			return err
		}
		if usedSentinel {
			hasSentinel = true
		}
	}
	if !hasSentinel {
		return fmt.Errorf("%w: non-empty \"outbounds\" must include %q in a selector or urltest group", ErrInvalidClientTemplate, proxyListSentinel)
	}
	return nil
}

func validateSingBoxTemplateGroup(gm map[string]any, seenTags map[string]struct{}) (bool, error) {
	obType, _ := gm["type"].(string)
	if obType != "selector" && obType != "urltest" {
		return false, fmt.Errorf("%w: template outbound type %q is not allowed", ErrInvalidClientTemplate, obType)
	}
	tag, _ := gm["tag"].(string)
	if strings.TrimSpace(tag) == "" {
		return false, fmt.Errorf("%w: template outbound missing tag", ErrInvalidClientTemplate)
	}
	if tag == singBoxDirectTag || tag == singBoxReservedBlockTag || tag == singBoxDNSOutTag {
		return false, fmt.Errorf("%w: template outbound cannot use reserved tag %q", ErrInvalidClientTemplate, tag)
	}
	if _, dup := seenTags[tag]; dup {
		return false, fmt.Errorf("%w: duplicate template outbound tag %q", ErrInvalidClientTemplate, tag)
	}
	seenTags[tag] = struct{}{}
	if def, ok := gm["default"].(string); ok && def == proxyListSentinel {
		return false, fmt.Errorf("%w: template group %q default cannot be %q", ErrInvalidClientTemplate, tag, proxyListSentinel)
	}
	return validateSingBoxTemplateGroupMembers(tag, gm)
}

func validateSingBoxTemplateGroupMembers(tag string, gm map[string]any) (bool, error) {
	rawMembers, hasMembers := gm["outbounds"]
	if !hasMembers || rawMembers == nil {
		return false, fmt.Errorf("%w: template group %q missing outbounds array", ErrInvalidClientTemplate, tag)
	}
	members, ok := rawMembers.([]any)
	if !ok {
		return false, fmt.Errorf("%w: template group %q outbounds must be an array", ErrInvalidClientTemplate, tag)
	}
	usedSentinel := false
	for _, m := range members {
		s, ok := m.(string)
		if !ok || s == "" {
			return false, fmt.Errorf("%w: template group %q outbounds entries must be non-empty strings", ErrInvalidClientTemplate, tag)
		}
		if s == proxyListSentinel {
			usedSentinel = true
		}
	}
	return usedSentinel, nil
}

func normalizeTemplateValue(v any, depth int) (any, error) {
	if depth > maxTemplateNestingDepth {
		return nil, fmt.Errorf("%w: exceeds max nesting depth", ErrInvalidClientTemplate)
	}
	switch val := v.(type) {
	case nil, bool, int, int64:
		return val, nil
	case json.Number:
		return normalizeTemplateJSONNumber(val)
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return nil, fmt.Errorf("%w: non-finite float", ErrInvalidClientTemplate)
		}
		return val, nil
	case string:
		if err := validateNoControl(val, "template.value"); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidClientTemplate, err)
		}
		return val, nil
	case []any:
		return normalizeTemplateSlice(val, depth)
	case map[string]any:
		return normalizeTemplateMap(val, depth)
	default:
		return nil, fmt.Errorf("%w: unsupported value type %T", ErrInvalidClientTemplate, v)
	}
}

func normalizeTemplateJSONNumber(val json.Number) (any, error) {
	if i, err := val.Int64(); err == nil {
		return i, nil
	}
	f, err := val.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("%w: invalid number %q", ErrInvalidClientTemplate, val.String())
	}
	return f, nil
}

func normalizeTemplateSlice(val []any, depth int) ([]any, error) {
	out := make([]any, len(val))
	for i, item := range val {
		norm, err := normalizeTemplateValue(item, depth+1)
		if err != nil {
			return nil, err
		}
		out[i] = norm
	}
	return out, nil
}

func normalizeTemplateMap(val map[string]any, depth int) (map[string]any, error) {
	out := make(map[string]any, len(val))
	for k, item := range val {
		if k == "" {
			return nil, fmt.Errorf("%w: empty map key", ErrInvalidClientTemplate)
		}
		if err := validateNoControl(k, "template.key"); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidClientTemplate, err)
		}
		norm, err := normalizeTemplateValue(item, depth+1)
		if err != nil {
			return nil, err
		}
		out[k] = norm
	}
	return out, nil
}

func deepMergeMaps(base, override map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		ovMap, ovIsMap := v.(map[string]any)
		baseMap, baseIsMap := out[k].(map[string]any)
		if ovIsMap && baseIsMap {
			out[k] = deepMergeMaps(baseMap, ovMap)
			continue
		}
		out[k] = v
	}
	return out
}

// --- Strict YAML decoder backed by go.yaml.in/yaml/v3 ---

func parseStrictTemplateYAML(raw string) (map[string]any, error) {
	dec := yaml.NewDecoder(strings.NewReader(raw))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}
	var trailing yaml.Node
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("multiple YAML documents are not allowed")
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		return nil, fmt.Errorf("empty yaml document")
	}
	if doc.Anchor != "" {
		return nil, fmt.Errorf("YAML anchors are not supported")
	}
	nodeCount := 0
	root := doc.Content[0]
	val, err := yamlNodeToValue(root, 0, &nodeCount)
	if err != nil {
		return nil, err
	}
	m, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("template root must be a YAML mapping")
	}
	return m, nil
}

func yamlNodeToValue(n *yaml.Node, depth int, nodeCount *int) (any, error) {
	if n == nil {
		return nil, nil
	}
	if depth > maxTemplateNestingDepth {
		return nil, fmt.Errorf("max YAML depth exceeded")
	}
	*nodeCount++
	if *nodeCount > maxTemplateYAMLNodes {
		return nil, fmt.Errorf("max YAML node count exceeded")
	}
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		return nil, fmt.Errorf("YAML anchors and aliases are not supported")
	}
	switch n.Kind {
	case yaml.MappingNode:
		if err := validateYAMLTag(n, "!!map"); err != nil {
			return nil, err
		}
		return yamlMapNodeToMap(n, depth, nodeCount)
	case yaml.SequenceNode:
		if err := validateYAMLTag(n, "!!seq"); err != nil {
			return nil, err
		}
		return yamlSeqNodeToSlice(n, depth, nodeCount)
	case yaml.ScalarNode:
		return yamlScalarNodeToValue(n)
	default:
		return nil, fmt.Errorf("unsupported YAML node kind")
	}
}

func validateYAMLTag(n *yaml.Node, expected string) error {
	tag := n.ShortTag()
	if tag == "" || tag == expected {
		return nil
	}
	return fmt.Errorf("unsupported YAML tag %q", n.Tag)
}

func yamlMapNodeToMap(n *yaml.Node, depth int, nodeCount *int) (map[string]any, error) {
	if len(n.Content)%2 != 0 {
		return nil, fmt.Errorf("malformed YAML mapping")
	}
	out := make(map[string]any, len(n.Content)/2)
	for i := 0; i < len(n.Content); i += 2 {
		*nodeCount++
		if *nodeCount > maxTemplateYAMLNodes {
			return nil, fmt.Errorf("max YAML node count exceeded")
		}
		keyNode := n.Content[i]
		valNode := n.Content[i+1]
		if keyNode.Anchor != "" || keyNode.Kind == yaml.AliasNode {
			return nil, fmt.Errorf("YAML anchors and aliases are not supported")
		}
		if keyNode.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("YAML map keys must be strings")
		}
		if keyNode.ShortTag() != "!!str" && keyNode.Tag != "" {
			return nil, fmt.Errorf("YAML map key must be a string (got %q)", keyNode.Tag)
		}
		key := keyNode.Value
		if key == "" {
			return nil, fmt.Errorf("empty YAML map key")
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("duplicate key %q", key)
		}
		val, err := yamlNodeToValue(valNode, depth+1, nodeCount)
		if err != nil {
			return nil, err
		}
		out[key] = val
	}
	return out, nil
}

func yamlSeqNodeToSlice(n *yaml.Node, depth int, nodeCount *int) ([]any, error) {
	out := make([]any, 0, len(n.Content))
	for _, item := range n.Content {
		val, err := yamlNodeToValue(item, depth+1, nodeCount)
		if err != nil {
			return nil, err
		}
		out = append(out, val)
	}
	return out, nil
}

func yamlScalarNodeToValue(n *yaml.Node) (any, error) {
	switch n.ShortTag() {
	case "!!null":
		return nil, nil
	case "!!bool":
		var b bool
		if err := n.Decode(&b); err != nil {
			return nil, fmt.Errorf("invalid bool scalar: %w", err)
		}
		return b, nil
	case "!!int":
		var i int64
		if err := n.Decode(&i); err != nil {
			return nil, fmt.Errorf("invalid int scalar: %w", err)
		}
		return i, nil
	case "!!float":
		var f float64
		if err := n.Decode(&f); err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("invalid float scalar")
		}
		return f, nil
	case "", "!!str":
		return n.Value, nil
	default:
		return nil, fmt.Errorf("unsupported YAML tag %q", n.Tag)
	}
}
