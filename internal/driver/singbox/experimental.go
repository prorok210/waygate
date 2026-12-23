package singbox

import (
	"fmt"
	"net"
	"net/netip"
	"path"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/topology"
)

type singboxAPIPorts struct {
	v2rayPort int
	clashPort int
}

func validateSingboxTemplateExperimental(tmplObj map[string]any, cfg *CoreConfig, buildTags *proto.CoreBuildTags) error {
	includeV2Ray, includeClash := ResolveSingboxAPIFeatures(buildTags)
	ports, err := validateSingboxExperimentalObject(tmplObj, false, includeV2Ray, includeClash, core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	if cfg == nil {
		return nil
	}
	transitPort := cfg.EffectiveTransitPort()
	if err := checkSingboxAPIPortCollision("transit", transitPort, ports, core.ErrInvalidTemplate); err != nil {
		return err
	}
	for _, inb := range cfg.ClientInbounds {
		if InboundNetwork(inb.Protocol) != core.InboundNetworkTCP {
			continue
		}
		if err := checkSingboxAPIPortCollision(inb.Tag, inb.Port, ports, core.ErrInvalidTemplate); err != nil {
			return err
		}
	}
	for _, tin := range cfg.TransitInbounds {
		if err := checkSingboxAPIPortCollision(topology.NamedTransitInboundWireTagPrefix(tin.Tag), tin.Port, ports, core.ErrInvalidTemplate); err != nil {
			return err
		}
		if tin.SecurityMode == topology.SecurityModeReality && tin.CoverTLSPort > 0 && (tin.RealityMode == "" || tin.RealityMode == topology.RealityModeSelfSteal) {
			if err := checkSingboxAPIPortCollision(topology.NamedTransitInboundWireTagPrefix(tin.Tag)+"-cover", tin.CoverTLSPort, ports, core.ErrInvalidTemplate); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateSingboxTemplateDocExperimental(tmplObj map[string]any, managedInbs []map[string]any, buildTags *proto.CoreBuildTags) error {
	includeV2Ray, includeClash := ResolveSingboxAPIFeatures(buildTags)
	ports, err := validateSingboxExperimentalObject(tmplObj, false, includeV2Ray, includeClash, core.ErrInvalidTemplate)
	if err != nil {
		return err
	}
	return validateSingboxAPIPortsAgainstWireInbounds(ports, managedInbs, core.ErrInvalidTemplate)
}

func validateRawSingboxExperimental(obj map[string]any, inbList []any) error {
	ports, err := validateSingboxExperimentalObject(obj, true, false, false, core.ErrInvalidRawConfig)
	if err != nil {
		return err
	}
	return validateSingboxAPIPortsAgainstWireInbounds(ports, sliceOfMapsFromAny(inbList), core.ErrInvalidRawConfig)
}

func validateSingboxExperimentalObject(obj map[string]any, isRaw, includeV2Ray, includeClash bool, sentinel error) (singboxAPIPorts, error) {
	expMap, err := lookupSingboxMap(obj, "experimental", "experimental", sentinel)
	if err != nil || expMap == nil {
		return singboxAPIPorts{}, err
	}
	ports, err := validateSingboxExperimentalAPIs(expMap, isRaw, sentinel)
	if err != nil {
		return singboxAPIPorts{}, err
	}
	if err := validateSingboxCacheFile(expMap, sentinel); err != nil {
		return singboxAPIPorts{}, err
	}
	if err := checkSingboxEffectiveAPIPortConflict(ports, isRaw, includeV2Ray, includeClash, sentinel); err != nil {
		return singboxAPIPorts{}, err
	}
	return ports, nil
}

func validateSingboxExperimentalAPIs(expMap map[string]any, isRaw bool, sentinel error) (singboxAPIPorts, error) {
	v2Port, err := validateSingboxV2RayAPI(expMap, isRaw, sentinel)
	if err != nil {
		return singboxAPIPorts{}, err
	}
	clashPort, err := validateSingboxClashAPI(expMap, isRaw, sentinel)
	if err != nil {
		return singboxAPIPorts{}, err
	}
	return singboxAPIPorts{v2rayPort: v2Port, clashPort: clashPort}, nil
}

func checkSingboxEffectiveAPIPortConflict(ports singboxAPIPorts, isRaw, includeV2Ray, includeClash bool, sentinel error) error {
	effV2 := ports.v2rayPort
	if !isRaw && includeV2Ray && effV2 == 0 {
		effV2 = topology.DefaultAPIPort
	}
	effClash := ports.clashPort
	if !isRaw && includeClash && effClash == 0 {
		effClash = topology.DefaultSingboxClashAPIPort
	}
	if effV2 > 0 && effClash > 0 && effV2 == effClash {
		return fmt.Errorf("%w: experimental.v2ray_api and experimental.clash_api cannot share port %d", sentinel, effV2)
	}
	return nil
}

func validateSingboxV2RayAPI(expMap map[string]any, isRaw bool, sentinel error) (int, error) {
	v2Map, err := lookupSingboxMap(expMap, "v2ray_api", "experimental.v2ray_api", sentinel)
	if err != nil || v2Map == nil {
		return 0, err
	}
	var port int
	listenVal, hasListen, err := topology.LookupCaseInsensitiveField(v2Map, "listen")
	if err != nil {
		return 0, fmt.Errorf("%w: experimental.v2ray_api.listen: %w", sentinel, err)
	}
	if hasListen {
		listenStr, ok := listenVal.(string)
		if !ok {
			return 0, fmt.Errorf("%w: experimental.v2ray_api.listen must be a string", sentinel)
		}
		p, err := validateStrictLoopbackHostPort(listenStr, "experimental.v2ray_api.listen", sentinel)
		if err != nil {
			return 0, err
		}
		port = p
	} else if isRaw {
		return 0, fmt.Errorf("%w: experimental.v2ray_api.listen must be set to a loopback address", sentinel)
	}
	if err := validateSingboxV2RayStats(v2Map, isRaw, sentinel); err != nil {
		return 0, err
	}
	return port, nil
}

func validateSingboxV2RayStats(v2Map map[string]any, isRaw bool, sentinel error) error {
	statsMap, err := lookupSingboxMap(v2Map, "stats", "experimental.v2ray_api.stats", sentinel)
	if err != nil || statsMap == nil {
		return err
	}
	if !isRaw {
		enabledVal, hasEnabled, err := topology.LookupCaseInsensitiveField(statsMap, "enabled")
		if err != nil {
			return fmt.Errorf("%w: experimental.v2ray_api.stats.enabled: %w", sentinel, err)
		}
		if hasEnabled {
			enabled, ok := enabledVal.(bool)
			if !ok || !enabled {
				return fmt.Errorf("%w: experimental.v2ray_api.stats.enabled must remain true", sentinel)
			}
		}
	}
	return nil
}

func validateSingboxClashAPI(expMap map[string]any, isRaw bool, sentinel error) (int, error) {
	clashMap, err := lookupSingboxMap(expMap, "clash_api", "experimental.clash_api", sentinel)
	if err != nil || clashMap == nil {
		return 0, err
	}
	for _, forbiddenKey := range []string{"external_ui", "external_ui_download_url", "external_ui_download_detour"} {
		val, exists, err := topology.LookupCaseInsensitiveField(clashMap, forbiddenKey)
		if err != nil {
			return 0, fmt.Errorf("%w: experimental.clash_api.%s: %w", sentinel, forbiddenKey, err)
		}
		if exists && val != nil {
			if s, isStr := val.(string); !isStr || strings.TrimSpace(s) != "" {
				return 0, fmt.Errorf("%w: experimental.clash_api.%s is forbidden for security reasons", sentinel, forbiddenKey)
			}
		}
	}
	ctrlVal, hasCtrl, err := topology.LookupCaseInsensitiveField(clashMap, "external_controller")
	if err != nil {
		return 0, fmt.Errorf("%w: experimental.clash_api.external_controller: %w", sentinel, err)
	}
	if hasCtrl {
		ctrlStr, ok := ctrlVal.(string)
		if !ok {
			return 0, fmt.Errorf("%w: experimental.clash_api.external_controller must be a string", sentinel)
		}
		return validateStrictLoopbackHostPort(ctrlStr, "experimental.clash_api.external_controller", sentinel)
	}
	if isRaw {
		return 0, fmt.Errorf("%w: experimental.clash_api.external_controller must be set to a loopback address", sentinel)
	}
	return 0, nil
}

func validateSingboxCacheFile(expMap map[string]any, sentinel error) error {
	cacheMap, err := lookupSingboxMap(expMap, "cache_file", "experimental.cache_file", sentinel)
	if err != nil || cacheMap == nil {
		return err
	}
	rawPath, hasPath, err := lookupSingboxString(cacheMap, "path", "experimental.cache_file.path", sentinel)
	if err != nil || !hasPath {
		return err
	}
	return validateSingboxCacheFilePath(rawPath, sentinel)
}

func validateSingboxCacheFilePath(rawPath string, sentinel error) error {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return nil
	}
	if trimmed != rawPath || containsControlChars(rawPath) || strings.ContainsAny(rawPath, "\\;\"'`") {
		return fmt.Errorf("%w: experimental.cache_file.path contains forbidden characters", sentinel)
	}
	for _, seg := range strings.Split(rawPath, "/") {
		if seg == ".." {
			return fmt.Errorf("%w: experimental.cache_file.path must not contain '..'", sentinel)
		}
	}
	if strings.HasPrefix(rawPath, "/") {
		clean := path.Clean(rawPath)
		if !strings.HasPrefix(clean, "/var/lib/waygate-agent/runtime/") {
			return fmt.Errorf("%w: experimental.cache_file.path must be within /var/lib/waygate-agent/runtime/", sentinel)
		}
		return nil
	}
	if strings.ContainsRune(rawPath, '/') {
		return fmt.Errorf("%w: relative experimental.cache_file.path must be a simple filename", sentinel)
	}
	return nil
}

func validateSingboxAPIPortsAgainstWireInbounds(ports singboxAPIPorts, inbs []map[string]any, sentinel error) error {
	for _, inb := range inbs {
		portVal, _, err := topology.LookupCaseInsensitiveField(inb, "listen_port")
		if err != nil {
			return fmt.Errorf("%w: inbound.listen_port: %w", sentinel, err)
		}
		port := intVal(portVal)
		if port <= 0 {
			continue
		}
		rawType, _, err := lookupSingboxString(inb, "type", "inbound.type", sentinel)
		if err != nil {
			return err
		}
		typ := strings.ToLower(strings.TrimSpace(rawType))
		if InboundNetwork(typ) == core.InboundNetworkUDP {
			continue
		}
		tag, _, err := lookupSingboxString(inb, "tag", "inbound.tag", sentinel)
		if err != nil {
			return err
		}
		if err := checkSingboxAPIPortCollision(tag, port, ports, sentinel); err != nil {
			return err
		}
	}
	return nil
}

func checkSingboxAPIPortCollision(tag string, port int, ports singboxAPIPorts, sentinel error) error {
	if ports.v2rayPort > 0 && port == ports.v2rayPort {
		return fmt.Errorf("%w: inbound %q tcp port %d collides with experimental.v2ray_api.listen port %d", sentinel, tag, port, ports.v2rayPort)
	}
	if ports.clashPort > 0 && port == ports.clashPort {
		return fmt.Errorf("%w: inbound %q tcp port %d collides with experimental.clash_api.external_controller port %d", sentinel, tag, port, ports.clashPort)
	}
	return nil
}

func validateStrictLoopbackHostPort(raw, field string, sentinel error) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw || containsControlChars(trimmed) {
		return 0, fmt.Errorf("%w: %s must be a non-empty loopback host:port", sentinel, field)
	}
	host, portStr, err := net.SplitHostPort(trimmed)
	if err != nil {
		return 0, fmt.Errorf("%w: %s must be host:port", sentinel, field)
	}
	if host == "" {
		return 0, fmt.Errorf("%w: %s must bind strictly to loopback (wildcard host forbidden)", sentinel, field)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Zone() != "" {
		return 0, fmt.Errorf("%w: %s host must be a literal loopback IP (127.0.0.1 or ::1)", sentinel, field)
	}
	if !ip.Unmap().IsLoopback() {
		return 0, fmt.Errorf("%w: %s %q must bind strictly to loopback (127.0.0.0/8 or ::1)", sentinel, field, raw)
	}
	if len(portStr) == 0 || portStr[0] == '0' {
		return 0, fmt.Errorf("%w: %s has invalid port %q", sentinel, field, portStr)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("%w: %s has invalid port %q", sentinel, field, portStr)
	}
	return port, nil
}

func containsControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func sliceOfMapsFromAny(in []any) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, item := range in {
		if m, ok := item.(map[string]any); ok && m != nil {
			out = append(out, m)
		}
	}
	return out
}

func mergeSingboxExperimental(tmplExp, managedExp map[string]any) map[string]any {
	if len(tmplExp) == 0 {
		if len(managedExp) == 0 {
			return nil
		}
		return managedExp
	}
	out := core.CloneJSONMap(tmplExp)
	if managedV2 := core.MapVal(managedExp["v2ray_api"]); managedV2 != nil {
		out["v2ray_api"] = mergeSingboxV2RayAPI(core.MapVal(tmplExp["v2ray_api"]), managedV2)
	}
	if managedClash := core.MapVal(managedExp["clash_api"]); managedClash != nil {
		out["clash_api"] = mergeSingboxClashAPI(core.MapVal(tmplExp["clash_api"]), managedClash)
	}
	return out
}

func mergeSingboxV2RayAPI(tmplV2, managedV2 map[string]any) map[string]any {
	if len(tmplV2) == 0 {
		return managedV2
	}
	merged := core.CloneJSONMap(tmplV2)
	if strVal(merged["listen"]) == "" {
		merged["listen"] = managedV2["listen"]
	}
	managedStats := core.MapVal(managedV2["stats"])
	tmplStats := core.MapVal(tmplV2["stats"])
	mergedStats := core.CloneJSONMap(tmplStats)
	if mergedStats == nil {
		mergedStats = map[string]any{}
	}
	mergedStats["enabled"] = true
	mergedStats["users"] = mergeUniqueStringSlices(tmplStats["users"], managedStats["users"])
	merged["stats"] = mergedStats
	return merged
}

func mergeSingboxClashAPI(tmplClash, managedClash map[string]any) map[string]any {
	if len(tmplClash) == 0 {
		return managedClash
	}
	merged := core.CloneJSONMap(tmplClash)
	if strVal(merged["external_controller"]) == "" {
		merged["external_controller"] = managedClash["external_controller"]
	}
	return merged
}

func mergeUniqueStringSlices(a, b any) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, src := range []any{b, a} {
		switch vals := src.(type) {
		case []string:
			for _, s := range vals {
				if _, dup := seen[s]; !dup && s != "" {
					seen[s] = struct{}{}
					out = append(out, s)
				}
			}
		case []any:
			for _, item := range vals {
				if s, ok := item.(string); ok && s != "" {
					if _, dup := seen[s]; !dup {
						seen[s] = struct{}{}
						out = append(out, s)
					}
				}
			}
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func lookupSingboxMap(m map[string]any, key, fieldDesc string, sentinel error) (map[string]any, error) {
	val, exists, err := topology.LookupCaseInsensitiveField(m, key)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", sentinel, fieldDesc, err)
	}
	if !exists || val == nil {
		return nil, nil
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: %s must be a JSON object", sentinel, fieldDesc)
	}
	return obj, nil
}

func lookupSingboxString(m map[string]any, key, fieldDesc string, sentinel error) (string, bool, error) {
	val, exists, err := topology.LookupCaseInsensitiveField(m, key)
	if err != nil {
		return "", false, fmt.Errorf("%w: %s: %w", sentinel, fieldDesc, err)
	}
	if !exists || val == nil {
		return "", false, nil
	}
	s, ok := val.(string)
	if !ok {
		return "", false, fmt.Errorf("%w: %s must be a string", sentinel, fieldDesc)
	}
	return s, true, nil
}

func validateSingboxLogSection(obj map[string]any, sentinel error) error {
	logMap, err := lookupSingboxMap(obj, "log", "log", sentinel)
	if err != nil || logMap == nil {
		return err
	}
	s, exists, err := lookupSingboxString(logMap, "output", "log.output", sentinel)
	if err != nil || !exists {
		return err
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || strings.EqualFold(trimmed, "stdout") || strings.EqualFold(trimmed, "stderr") {
		return nil
	}
	return core.ValidateCoreLogFilePath(s, "log.output", sentinel)
}
