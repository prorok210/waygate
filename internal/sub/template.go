package sub

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxTemplateNestingDepth = 32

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

// --- Strict YAML subset parser for ClashTemplate ---

type yamlLine struct {
	no     int
	indent int
	text   string
}

func parseStrictTemplateYAML(raw string) (map[string]any, error) {
	lines, err := tokenizeYAMLLines(raw)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty yaml document")
	}
	val, next, err := parseYAMLMap(lines, 0, lines[0].indent, 0)
	if err != nil {
		return nil, err
	}
	if next != len(lines) {
		return nil, fmt.Errorf("line %d: unexpected trailing YAML content", lines[next].no)
	}
	return val, nil
}

func tokenizeYAMLLines(raw string) ([]yamlLine, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	rawLines := strings.Split(normalized, "\n")
	out := make([]yamlLine, 0, len(rawLines))
	for i, line := range rawLines {
		if strings.HasPrefix(strings.TrimSpace(line), "---") || strings.HasPrefix(strings.TrimSpace(line), "...") {
			continue
		}
		if strings.ContainsRune(line, '\t') {
			leading := len(line) - len(strings.TrimLeft(line, " \t"))
			if strings.ContainsRune(line[:leading], '\t') {
				return nil, fmt.Errorf("line %d: tab indentation is not allowed", i+1)
			}
		}
		stripped, err := stripYAMLComment(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		trimmed := strings.TrimSpace(stripped)
		if trimmed == "" {
			continue
		}
		indent := len(stripped) - len(strings.TrimLeft(stripped, " "))
		out = append(out, yamlLine{no: i + 1, indent: indent, text: trimmed})
	}
	return out, nil
}

func stripYAMLComment(line string) (string, error) {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			end, ok := scanYAMLDoubleQuotedEnd(line, i)
			if !ok {
				return "", fmt.Errorf("unterminated quoted string")
			}
			i = end
		case '\'':
			end, ok := scanYAMLSingleQuotedEnd(line, i)
			if !ok {
				return "", fmt.Errorf("unterminated quoted string")
			}
			i = end
		case '#':
			if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
				return strings.TrimRight(line[:i], " \t"), nil
			}
		}
	}
	return strings.TrimRight(line, " \t"), nil
}

func scanYAMLDoubleQuotedEnd(line string, start int) (int, bool) {
	for i := start + 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '"':
			return i, true
		}
	}
	return 0, false
}

func scanYAMLSingleQuotedEnd(line string, start int) (int, bool) {
	for i := start + 1; i < len(line); i++ {
		if line[i] != '\'' {
			continue
		}
		if i+1 < len(line) && line[i+1] == '\'' {
			i++
			continue
		}
		return i, true
	}
	return 0, false
}

func parseYAMLMap(lines []yamlLine, idx, baseIndent, depth int) (map[string]any, int, error) {
	if depth > maxTemplateNestingDepth {
		return nil, idx, fmt.Errorf("max YAML depth exceeded")
	}
	out := make(map[string]any)
	for idx < len(lines) {
		ln := lines[idx]
		if ln.indent < baseIndent {
			break
		}
		if ln.indent > baseIndent {
			return nil, idx, fmt.Errorf("line %d: unexpected indentation", ln.no)
		}
		if strings.HasPrefix(ln.text, "- ") || ln.text == "-" {
			break
		}
		key, rest, ok := splitYAMLMapEntry(ln.text)
		if !ok {
			return nil, idx, fmt.Errorf("line %d: expected key: value", ln.no)
		}
		if _, dup := out[key]; dup {
			return nil, idx, fmt.Errorf("line %d: duplicate key %q", ln.no, key)
		}
		if rest != "" {
			val, err := parseYAMLInlineValue(rest)
			if err != nil {
				return nil, idx, fmt.Errorf("line %d: %w", ln.no, err)
			}
			out[key] = val
			idx++
			continue
		}
		var val any
		var err error
		val, idx, err = parseYAMLNestedBlock(lines, idx+1, baseIndent, depth+1)
		if err != nil {
			return nil, idx, err
		}
		out[key] = val
	}
	return out, idx, nil
}

func parseYAMLNestedBlock(lines []yamlLine, idx, parentIndent, depth int) (any, int, error) {
	if idx >= len(lines) || lines[idx].indent <= parentIndent {
		if idx < len(lines) && lines[idx].indent == parentIndent && (strings.HasPrefix(lines[idx].text, "- ") || lines[idx].text == "-") {
			return parseYAMLSeq(lines, idx, parentIndent, depth)
		}
		return map[string]any{}, idx, nil
	}
	childIndent := lines[idx].indent
	if strings.HasPrefix(lines[idx].text, "- ") || lines[idx].text == "-" {
		return parseYAMLSeq(lines, idx, childIndent, depth)
	}
	return parseYAMLMap(lines, idx, childIndent, depth)
}

func parseYAMLSeq(lines []yamlLine, idx, baseIndent, depth int) ([]any, int, error) {
	if depth > maxTemplateNestingDepth {
		return nil, idx, fmt.Errorf("max YAML depth exceeded")
	}
	out := make([]any, 0)
	for idx < len(lines) {
		ln := lines[idx]
		if ln.indent < baseIndent {
			break
		}
		if ln.indent > baseIndent {
			return nil, idx, fmt.Errorf("line %d: unexpected sequence indentation", ln.no)
		}
		if ln.text != "-" && !strings.HasPrefix(ln.text, "- ") {
			break
		}
		afterDash := ""
		if len(ln.text) > 1 {
			afterDash = strings.TrimSpace(ln.text[2:])
		}
		item, nextIdx, err := parseYAMLSeqItem(lines, idx, baseIndent, afterDash, depth)
		if err != nil {
			return nil, nextIdx, err
		}
		out = append(out, item)
		idx = nextIdx
	}
	return out, idx, nil
}

func parseYAMLSeqItem(lines []yamlLine, idx, baseIndent int, afterDash string, depth int) (any, int, error) {
	if afterDash == "" {
		if idx+1 < len(lines) && lines[idx+1].indent > baseIndent {
			return parseYAMLNestedBlock(lines, idx+1, baseIndent, depth+1)
		}
		return nil, idx + 1, nil
	}
	if key, rest, ok := splitYAMLMapEntry(afterDash); ok {
		return parseYAMLSeqMapItem(lines, idx, baseIndent, key, rest, depth)
	}
	val, err := parseYAMLInlineValue(afterDash)
	if err != nil {
		return nil, idx, fmt.Errorf("line %d: %w", lines[idx].no, err)
	}
	return val, idx + 1, nil
}

func parseYAMLSeqMapItem(lines []yamlLine, idx, baseIndent int, key, rest string, depth int) (map[string]any, int, error) {
	itemMap := make(map[string]any)
	if rest != "" {
		val, err := parseYAMLInlineValue(rest)
		if err != nil {
			return nil, idx, fmt.Errorf("line %d: %w", lines[idx].no, err)
		}
		itemMap[key] = val
		idx++
	} else {
		nested, nextIdx, err := parseYAMLNestedBlock(lines, idx+1, baseIndent+2, depth+1)
		if err != nil {
			return nil, nextIdx, err
		}
		itemMap[key] = nested
		idx = nextIdx
	}
	if idx >= len(lines) || lines[idx].indent <= baseIndent {
		return itemMap, idx, nil
	}
	more, nextIdx, err := parseYAMLMap(lines, idx, lines[idx].indent, depth+1)
	if err != nil {
		return nil, nextIdx, err
	}
	for mk, mv := range more {
		if _, dup := itemMap[mk]; dup {
			return nil, idx, fmt.Errorf("line %d: duplicate key %q", lines[idx].no, mk)
		}
		itemMap[mk] = mv
	}
	return itemMap, nextIdx, nil
}

func splitYAMLMapEntry(text string) (string, string, bool) {
	if text == "" {
		return "", "", false
	}
	if text[0] == '"' || text[0] == '\'' {
		endQuote, key, err := parseLeadingQuotedKey(text)
		if err != nil || endQuote >= len(text) || text[endQuote] != ':' {
			return "", "", false
		}
		if endQuote+1 < len(text) && text[endQuote+1] != ' ' {
			return "", "", false
		}
		return key, strings.TrimSpace(text[endQuote+1:]), true
	}
	return splitUnquotedYAMLMapEntry(text)
}

func splitUnquotedYAMLMapEntry(text string) (string, string, bool) {
	colonIdx := strings.IndexByte(text, ':')
	if colonIdx <= 0 {
		return "", "", false
	}
	if colonIdx+1 < len(text) && text[colonIdx+1] != ' ' {
		return "", "", false
	}
	key := strings.TrimSpace(text[:colonIdx])
	if key == "" || strings.HasPrefix(key, "&") || strings.HasPrefix(key, "*") || strings.HasPrefix(key, "!") {
		return "", "", false
	}
	return key, strings.TrimSpace(text[colonIdx+1:]), true
}

func parseLeadingQuotedKey(text string) (int, string, error) {
	quote := text[0]
	for i := 1; i < len(text); i++ {
		if quote == '"' {
			if text[i] == '\\' {
				i++
				continue
			}
			if text[i] == '"' {
				s, err := strconv.Unquote(text[:i+1])
				return i + 1, s, err
			}
		} else if text[i] == '\'' {
			if i+1 < len(text) && text[i+1] == '\'' {
				i++
				continue
			}
			s := strings.ReplaceAll(text[1:i], "''", "'")
			return i + 1, s, nil
		}
	}
	return 0, "", fmt.Errorf("unterminated quoted key")
}

func parseYAMLInlineValue(raw string) (any, error) {
	if raw == "" {
		return "", nil
	}
	if strings.HasPrefix(raw, "&") || strings.HasPrefix(raw, "*") || strings.HasPrefix(raw, "!") {
		return nil, fmt.Errorf("YAML anchors, aliases, and tags are not supported")
	}
	if strings.HasPrefix(raw, "{") || strings.HasPrefix(raw, "[") {
		return parseYAMLFlowValue(raw)
	}
	if strings.HasPrefix(raw, `"`) {
		return unescapeYAMLDoubleQuoted(raw)
	}
	if strings.HasPrefix(raw, `'`) && strings.HasSuffix(raw, `'`) && len(raw) >= 2 {
		return strings.ReplaceAll(raw[1:len(raw)-1], "''", "'"), nil
	}
	return parseYAMLPlainScalar(raw), nil
}

func parseYAMLFlowValue(raw string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("invalid inline flow value: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("trailing tokens in inline flow value")
	}
	return v, nil
}

func parseYAMLPlainScalar(raw string) any {
	switch raw {
	case "true", "True", "TRUE":
		return true
	case "false", "False", "FALSE":
		return false
	case "null", "Null", "NULL", "~":
		return nil
	}
	if i, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return i
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return f
	}
	return raw
}

func unescapeYAMLDoubleQuoted(raw string) (string, error) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", fmt.Errorf("malformed double-quoted scalar")
	}
	inner := raw[1 : len(raw)-1]
	var out strings.Builder
	for i := 0; i < len(inner); i++ {
		if inner[i] != '\\' {
			out.WriteByte(inner[i])
			continue
		}
		if i+1 >= len(inner) {
			return "", fmt.Errorf("dangling backslash")
		}
		i++
		switch inner[i] {
		case '\\':
			out.WriteByte('\\')
		case '"':
			out.WriteByte('"')
		case '/':
			out.WriteByte('/')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		default:
			return "", fmt.Errorf("unsupported escape \\%c", inner[i])
		}
	}
	return out.String(), nil
}
