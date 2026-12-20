package ipmgmt

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// PluginProtocolVersion is the supported JSON-over-stdio plugin protocol version.
	PluginProtocolVersion = 1

	// DefaultManifestTimeout bounds plugin manifest discovery invocations.
	DefaultManifestTimeout = 5 * time.Second
	// DefaultPluginOpTimeout bounds runtime plugin action invocations when no tighter deadline exists.
	DefaultPluginOpTimeout = 15 * time.Second

	// MaxPluginFields limits the number of config fields a plugin manifest may declare.
	MaxPluginFields = 32
	// MaxPluginRotationFlowSteps limits the number of rotation_flow steps a VM plugin may declare.
	MaxPluginRotationFlowSteps = 16
	// MaxPluginStdoutBytes caps plugin stdout reads (1 MiB).
	MaxPluginStdoutBytes int64 = 1 << 20
	// MaxPluginStderrBytes caps plugin stderr reads (64 KiB).
	MaxPluginStderrBytes int64 = 64 << 10
)

var (
	pluginKindRe     = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)
	pluginFieldKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

type pluginManifest struct {
	ProtocolVersion int               `json:"protocol_version"`
	Kind            string            `json:"kind"`
	Category        string            `json:"category"`
	DisplayName     string            `json:"display_name"`
	Description     string            `json:"description"`
	Capabilities    Capabilities      `json:"capabilities"`
	Fields          []FieldDescriptor `json:"fields"`
	NodeFields      []FieldDescriptor `json:"node_fields,omitempty"`
}

// LoadPluginsDir validates dir fail-closed (no symlinks on dir, ancestors, or entries;
// non-world-writable directory and executables), probes each executable plugin's
// manifest, and registers valid plugins into r.
func (r *Registry) LoadPluginsDir(ctx context.Context, dir string) error {
	if r == nil {
		return fmt.Errorf("%w: registry is nil", ErrInvalidConfig)
	}
	cleaned, exists, err := validatePluginDir(dir)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	binaries, err := discoverPluginBinaries(cleaned)
	if err != nil {
		return err
	}

	for _, execPath := range binaries {
		manifest, err := probePluginManifest(ctx, execPath)
		if err != nil {
			return fmt.Errorf("load plugin %q: %w", filepath.Base(execPath), err)
		}
		entry := buildRegisteredPlugin(execPath, manifest)
		if err := r.registerPluginEntry(entry); err != nil {
			return err
		}
	}
	return nil
}

func isDarwinSystemRootSymlink(path string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	var expected string
	switch path {
	case "/var":
		expected = "private/var"
	case "/tmp":
		expected = "private/tmp"
	case "/etc":
		expected = "private/etc"
	default:
		return false
	}
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	return target == expected || target == "/"+expected
}

func checkNoSymlinkAncestors(path string) error {
	if strings.ContainsRune(path, '\x00') || hasControlChars(path) {
		return fmt.Errorf("%w: path contains invalid control characters", ErrInvalidConfig)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("%w: resolve path: %w", ErrInvalidConfig, err)
	}
	cleaned := filepath.Clean(absPath)
	parts := strings.Split(strings.TrimPrefix(cleaned, string(filepath.Separator)), string(filepath.Separator))

	cur := string(filepath.Separator)
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("%w: stat path component: %w", ErrInvalidConfig, err)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			if isDarwinSystemRootSymlink(cur) {
				continue
			}
			return fmt.Errorf("%w: symlink path %q is not permitted", ErrInvalidConfig, cur)
		}
	}
	return nil
}

func validatePluginDir(dir string) (string, bool, error) {
	if dir == "" {
		return "", false, nil
	}
	if strings.TrimSpace(dir) != dir || hasControlChars(dir) || strings.ContainsRune(dir, '\x00') {
		return "", false, fmt.Errorf("%w: invalid providers_dir", ErrInvalidConfig)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", false, fmt.Errorf("%w: resolve providers_dir: %w", ErrInvalidConfig, err)
	}
	cleaned := filepath.Clean(absDir)
	if err := checkNoSymlinkAncestors(cleaned); err != nil {
		return "", false, err
	}

	fi, err := os.Lstat(cleaned)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("%w: stat providers_dir: %w", ErrInvalidConfig, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return "", false, fmt.Errorf("%w: providers_dir must not be a symlink", ErrInvalidConfig)
	}
	if !fi.IsDir() {
		return "", false, fmt.Errorf("%w: providers_dir is not a directory", ErrInvalidConfig)
	}
	if fi.Mode().Perm()&0o002 != 0 {
		return "", false, fmt.Errorf("%w: providers_dir must not be world-writable", ErrInvalidConfig)
	}
	return cleaned, true, nil
}

func discoverPluginBinaries(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: read providers_dir: %w", ErrInvalidConfig, err)
	}
	binaries := make([]string, 0, len(entries))
	for _, entry := range entries {
		entryPath := filepath.Join(dir, entry.Name())
		fi, err := os.Lstat(entryPath)
		if err != nil {
			return nil, fmt.Errorf("%w: lstat plugin entry %q: %w", ErrInvalidConfig, entry.Name(), err)
		}
		if err := classifyPluginEntry(entry.Name(), fi); err != nil {
			return nil, err
		}
		if fi.IsDir() || fi.Mode().Perm()&0o111 == 0 {
			continue
		}
		binaries = append(binaries, entryPath)
	}
	return binaries, nil
}

func classifyPluginEntry(name string, fi fs.FileInfo) error {
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: plugin entry %q must not be a symlink", ErrInvalidConfig, name)
	}
	if fi.IsDir() {
		return nil
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: plugin entry %q must be a regular file", ErrInvalidConfig, name)
	}
	if fi.Mode().Perm()&0o111 == 0 {
		return nil
	}
	if fi.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("%w: plugin executable %q must not be world-writable", ErrInvalidConfig, name)
	}
	return nil
}

func verifyExecutableNoSymlink(execPath string) error {
	if err := checkNoSymlinkAncestors(execPath); err != nil {
		return err
	}
	fi, err := os.Lstat(execPath)
	if err != nil {
		return fmt.Errorf("%w: stat plugin executable: %w", ErrInvalidConfig, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: plugin executable must be a regular non-symlink file", ErrInvalidConfig)
	}
	if fi.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("%w: plugin executable is not executable", ErrInvalidConfig)
	}
	if fi.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("%w: plugin executable must not be world-writable", ErrInvalidConfig)
	}
	return nil
}

func probePluginManifest(ctx context.Context, execPath string) (pluginManifest, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(ctx, DefaultManifestTimeout)
	defer cancel()

	runner := &pluginRunner{
		execPath:  execPath,
		timeout:   DefaultManifestTimeout,
		maxStdout: MaxPluginStdoutBytes,
		maxStderr: MaxPluginStderrBytes,
	}
	var manifest pluginManifest
	if err := runner.runAction(probeCtx, "manifest", nil, nil, &manifest, nil); err != nil {
		return pluginManifest{}, err
	}
	if err := validatePluginManifest(&manifest); err != nil {
		return pluginManifest{}, err
	}
	return manifest, nil
}

func validatePluginManifest(m *pluginManifest) error {
	if m == nil {
		return fmt.Errorf("%w: empty plugin manifest", ErrInvalidConfig)
	}
	if m.ProtocolVersion != PluginProtocolVersion {
		return fmt.Errorf("%w: unsupported plugin protocol_version %d", ErrInvalidConfig, m.ProtocolVersion)
	}
	m.Kind = strings.ToLower(strings.TrimSpace(m.Kind))
	if !pluginKindRe.MatchString(m.Kind) {
		return fmt.Errorf("%w: invalid plugin kind %q", ErrInvalidConfig, m.Kind)
	}
	if isBuiltinProviderKind(m.Kind) {
		return fmt.Errorf("%w: plugin kind %q collides with built-in provider", ErrInvalidConfig, m.Kind)
	}
	m.Category = strings.ToLower(strings.TrimSpace(m.Category))
	if err := validatePluginCategoryAndCaps(m.Category, &m.Capabilities); err != nil {
		return err
	}
	m.DisplayName = strings.TrimSpace(m.DisplayName)
	if m.DisplayName == "" || utf8.RuneCountInString(m.DisplayName) > 64 || hasControlChars(m.DisplayName) {
		return fmt.Errorf("%w: invalid plugin display_name", ErrInvalidConfig)
	}
	m.Description = strings.TrimSpace(m.Description)
	if utf8.RuneCountInString(m.Description) > 256 || hasControlChars(m.Description) {
		return fmt.Errorf("%w: invalid plugin description", ErrInvalidConfig)
	}
	if err := validatePluginFields(m.Fields, true, "field"); err != nil {
		return err
	}
	return validatePluginFields(m.NodeFields, false, "node_field")
}

func validatePluginCategoryAndCaps(category string, caps *Capabilities) error {
	switch ProviderCategory(category) {
	case CategoryVM:
		if caps.CanManageDNS || caps.CanManageTXT {
			return fmt.Errorf("%w: vm plugin must not set can_manage_dns or can_manage_txt", ErrInvalidConfig)
		}
		if !caps.CanAllocateIP && !caps.RequiresManualIP {
			return fmt.Errorf("%w: vm plugin must set can_allocate_ip or requires_manual_ip", ErrInvalidConfig)
		}
		return validatePluginRotationFlow(caps)
	case CategoryDNS:
		if !caps.CanManageDNS || caps.CanAllocateIP || caps.RequiresManualIP ||
			caps.CanRotateIP || caps.CanRebootServer || caps.CanDiscoverServers || len(caps.RotationFlow) > 0 {
			return fmt.Errorf("%w: dns plugin must only set can_manage_dns (and optional can_manage_txt)", ErrInvalidConfig)
		}
		return nil
	default:
		return fmt.Errorf("%w: invalid plugin category %q", ErrInvalidConfig, category)
	}
}

func validatePluginRotationFlow(caps *Capabilities) error {
	if len(caps.RotationFlow) == 0 {
		return nil
	}
	if !caps.CanRotateIP {
		return fmt.Errorf("%w: vm plugin must not define rotation_flow without can_rotate_ip", ErrInvalidConfig)
	}
	if len(caps.RotationFlow) > MaxPluginRotationFlowSteps {
		return fmt.Errorf("%w: plugin rotation_flow declares %d steps (max %d)", ErrInvalidConfig, len(caps.RotationFlow), MaxPluginRotationFlowSteps)
	}
	for i, step := range caps.RotationFlow {
		trimmed := strings.TrimSpace(step)
		if trimmed == "" || utf8.RuneCountInString(trimmed) > 128 || hasControlChars(trimmed) {
			return fmt.Errorf("%w: invalid step in plugin rotation_flow", ErrInvalidConfig)
		}
		caps.RotationFlow[i] = trimmed
	}
	return nil
}

func validatePluginFields(fields []FieldDescriptor, allowSecrets bool, role string) error {
	if len(fields) > MaxPluginFields {
		return fmt.Errorf("%w: plugin declares %d %s items (max %d)", ErrInvalidConfig, len(fields), role, MaxPluginFields)
	}
	seen := make(map[string]struct{}, len(fields))
	for i := range fields {
		if err := validateSingleField(&fields[i], seen, allowSecrets, role); err != nil {
			return err
		}
	}
	return nil
}

func validateSingleField(f *FieldDescriptor, seen map[string]struct{}, allowSecrets bool, role string) error {
	f.Key = strings.TrimSpace(f.Key)
	if !pluginFieldKeyRe.MatchString(f.Key) {
		return fmt.Errorf("%w: invalid plugin %s key %q", ErrInvalidConfig, role, f.Key)
	}
	if _, dup := seen[f.Key]; dup {
		return fmt.Errorf("%w: duplicate plugin %s key %q", ErrInvalidConfig, role, f.Key)
	}
	seen[f.Key] = struct{}{}

	if !allowSecrets && (f.Secret || f.Type == FieldTypePassword) {
		return fmt.Errorf("%w: plugin %s %q must not be secret or password", ErrInvalidConfig, role, f.Key)
	}

	f.Label = strings.TrimSpace(f.Label)
	if f.Label == "" || utf8.RuneCountInString(f.Label) > 64 || hasControlChars(f.Label) {
		return fmt.Errorf("%w: invalid label for plugin %s %q", ErrInvalidConfig, role, f.Key)
	}
	if utf8.RuneCountInString(f.Placeholder) > 128 || hasControlChars(f.Placeholder) {
		return fmt.Errorf("%w: invalid placeholder for plugin %s %q", ErrInvalidConfig, role, f.Key)
	}
	return validateFieldTypeAndOptions(f)
}

func validateFieldTypeAndOptions(f *FieldDescriptor) error {
	switch f.Type {
	case FieldTypeText:
		if len(f.Options) > 0 {
			return fmt.Errorf("%w: text field %q must not define options", ErrInvalidConfig, f.Key)
		}
	case FieldTypePassword:
		f.Secret = true
		if len(f.Options) > 0 {
			return fmt.Errorf("%w: password field %q must not define options", ErrInvalidConfig, f.Key)
		}
	case FieldTypeSelect:
		if len(f.Options) == 0 || len(f.Options) > 64 {
			return fmt.Errorf("%w: select field %q must define 1..64 options", ErrInvalidConfig, f.Key)
		}
		optSeen := make(map[string]struct{}, len(f.Options))
		for _, opt := range f.Options {
			if strings.TrimSpace(opt) == "" || len(opt) > 128 || hasControlChars(opt) {
				return fmt.Errorf("%w: invalid option in select field %q", ErrInvalidConfig, f.Key)
			}
			if _, dup := optSeen[opt]; dup {
				return fmt.Errorf("%w: duplicate option %q in select field %q", ErrInvalidConfig, opt, f.Key)
			}
			optSeen[opt] = struct{}{}
		}
	default:
		return fmt.Errorf("%w: unsupported field type %q for %q", ErrInvalidConfig, f.Type, f.Key)
	}
	return nil
}

func buildRegisteredPlugin(execPath string, m pluginManifest) registeredPlugin {
	secretKeys := make(map[string]bool)
	for _, f := range m.Fields {
		if f.Secret || f.Type == FieldTypePassword {
			secretKeys[f.Key] = true
		}
	}
	desc := ProviderDescriptor{
		Kind:         m.Kind,
		Category:     ProviderCategory(m.Category),
		DisplayName:  m.DisplayName,
		Description:  m.Description,
		Source:       SourcePlugin,
		Capabilities: m.Capabilities,
		Fields:       m.Fields,
		NodeFields:   m.NodeFields,
	}
	return registeredPlugin{
		descriptor: cloneDescriptor(desc),
		execPath:   execPath,
		secretKeys: secretKeys,
	}
}

func isBuiltinProviderKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case ProviderKindManual, ProviderKindHetzner, ProviderKindSprintbox, ProviderKindWebdock, ProviderKindCloudflare:
		return true
	default:
		return false
	}
}
