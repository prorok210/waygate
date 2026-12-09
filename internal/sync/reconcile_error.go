package sync

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/proto"
)

// ReconcileStage identifies which phase of cluster reconciliation failed.
type ReconcileStage string

const (
	// ReconcileStageValidate indicates config generation, graph validation, or agent dry-run validation failed.
	ReconcileStageValidate ReconcileStage = "validate"
	// ReconcileStageApply indicates transport/mTLS communication, config push, hash verification, or live sync failed.
	ReconcileStageApply ReconcileStage = "apply"
	// ReconcileStageRestart indicates core service restart/reload or post-restart readiness verification failed.
	ReconcileStageRestart ReconcileStage = "restart"
	// ReconcileStageRollback indicates automatic rollback (on an agent or in control plane) failed.
	ReconcileStageRollback ReconcileStage = "rollback"
)

const (
	maxReconcileReasonRunes   = 256
	maxReconcileLogErrRunes   = 512
	maxReconcileNodeNameRunes = 128
	redactedPlaceholder       = "[redacted]"
)

// ValidReconcileStage reports whether stage is one of the canonical ReconcileStage values.
func ValidReconcileStage(stage ReconcileStage) bool {
	switch stage {
	case ReconcileStageValidate, ReconcileStageApply, ReconcileStageRestart, ReconcileStageRollback:
		return true
	default:
		return false
	}
}

// ReconcileError carries structured, secret-safe diagnostics for a failed cluster reconciliation.
type ReconcileError struct {
	NodeID     int64
	NodeName   string
	Stage      ReconcileStage
	Reason     string
	RolledBack bool
	Err        error

	loggedTo *slog.Logger
}

// Error returns a concise, sanitized description of the reconciliation failure.
func (e *ReconcileError) Error() string {
	if e == nil {
		return "sync: cluster reconcile failed"
	}
	stage := e.effectiveStage()
	nodeName := SanitizeReconcileTextMax(e.NodeName, maxReconcileNodeNameRunes)
	reason := e.effectiveReason(maxReconcileReasonRunes)

	switch {
	case nodeName != "" && reason != "":
		return fmt.Sprintf("sync: reconcile failed on node %q (stage=%s): %s", nodeName, stage, reason)
	case nodeName != "":
		return fmt.Sprintf("sync: reconcile failed on node %q (stage=%s)", nodeName, stage)
	case reason != "":
		return fmt.Sprintf("sync: reconcile failed (stage=%s): %s", stage, reason)
	default:
		return fmt.Sprintf("sync: reconcile failed (stage=%s)", stage)
	}
}

// Unwrap returns the underlying cause so errors.Is and errors.As preserve sentinel matching.
func (e *ReconcileError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// LogError returns the sanitized error string suitable for structured waygated ERROR logs.
func (e *ReconcileError) LogError() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		if msg := SanitizeReconcileTextMax(e.Err.Error(), maxReconcileLogErrRunes); msg != "" {
			return msg
		}
	}
	return e.effectiveReason(maxReconcileLogErrRunes)
}

// LogValue implements slog.LogValuer with guaranteed secret redaction.
func (e *ReconcileError) LogValue() slog.Value {
	if e == nil {
		return slog.StringValue("ReconcileError<nil>")
	}
	return slog.GroupValue(
		slog.Int64("node_id", e.NodeID),
		slog.String("node_name", SanitizeReconcileTextMax(e.NodeName, maxReconcileNodeNameRunes)),
		slog.String("stage", string(e.effectiveStage())),
		slog.String("err", e.LogError()),
	)
}

// SetLoggedBy records the logger instance that has already emitted a structured error log
// for this ReconcileError so higher layers sharing the same logger avoid duplicate log lines.
func (e *ReconcileError) SetLoggedBy(logger *slog.Logger) {
	if e == nil {
		return
	}
	e.loggedTo = logger
}

// LoggedBy reports whether this ReconcileError was already logged to logger.
func (e *ReconcileError) LoggedBy(logger *slog.Logger) bool {
	return e != nil && logger != nil && e.loggedTo == logger
}

func (e *ReconcileError) effectiveStage() ReconcileStage {
	if ValidReconcileStage(e.Stage) {
		return e.Stage
	}
	return ReconcileStageApply
}

func (e *ReconcileError) effectiveReason(maxRunes int) string {
	if r := SanitizeReconcileTextMax(e.Reason, maxRunes); r != "" {
		return r
	}
	if e.Err != nil {
		return SanitizeReconcileTextMax(e.Err.Error(), maxRunes)
	}
	return ""
}

var reconcileSecretPrefixes = []string{
	"bearer ",
	"basic ",
	"$argon2id$",
	"$argon2i$",
	"v1:",
	"otpauth://",
	"vless://",
	"vmess://",
	"trojan://",
	"ss://",
	"socks://",
	"socks5://",
	"socks5h://",
	"wireguard://",
	"wg://",
}

var reconcileSecretSubstrings = []string{
	"-----begin ",
	"-----end ",
	"private key",
	"private_key",
	"privatekey",
	"presharedkey",
	"preshared_key",
	"secretkey",
	"secret_key",
	"bearer ",
	"basic ",
	"authorization:",
	"cookie:",
	"set-cookie:",
	"$argon2id$",
	"$argon2i$",
	"otpauth://",
	"vless://",
	"vmess://",
	"trojan://",
	"ss://",
	"socks://",
	"socks5://",
	"socks5h://",
	"wireguard://",
	"wg://",
	"api_key=",
	"apikey=",
	"access_key=",
	"accesskey=",
	"secret=",
	"token=",
	"password=",
	"passwd=",
	"auth=",
	"totp=",
	"seed=",
	`"privatekey"`,
	`"private_key"`,
	`"password"`,
	`"pass":`,
	`"token"`,
	`"secret"`,
	`"clients":`,
	" v1:",
	"=v1:",
	`"v1:`,
}

// SanitizeReconcileText normalizes control characters, redacts secrets/credentials/raw configs,
// and clamps the output to maxReconcileReasonRunes.
func SanitizeReconcileText(s string) string {
	return SanitizeReconcileTextMax(s, maxReconcileReasonRunes)
}

// SanitizeReconcileTextMax normalizes control characters, redacts secrets/credentials/raw configs,
// and clamps the output to maxRunes.
func SanitizeReconcileTextMax(s string, maxRunes int) string {
	if s == "" {
		return ""
	}
	if containsReconcileSecret(s) {
		return redactedPlaceholder
	}
	var b strings.Builder
	prevSpace := false
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if r == ' ' {
			if prevSpace {
				continue
			}
			prevSpace = true
		} else {
			prevSpace = false
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" {
		return ""
	}
	if containsReconcileSecret(cleaned) {
		return redactedPlaceholder
	}
	if maxRunes <= 0 {
		maxRunes = maxReconcileReasonRunes
	}
	if utf8.RuneCountInString(cleaned) > maxRunes {
		runes := []rune(cleaned)
		cleaned = strings.TrimSpace(string(runes[:maxRunes]))
	}
	return cleaned
}

func containsReconcileSecret(val string) bool {
	if matchesReconcileSecretRaw(val) {
		return true
	}
	if unescaped, err := url.QueryUnescape(val); err == nil && unescaped != val && matchesReconcileSecretRaw(unescaped) {
		return true
	}
	if unescaped, err := url.PathUnescape(val); err == nil && unescaped != val && matchesReconcileSecretRaw(unescaped) {
		return true
	}
	return false
}

func matchesReconcileSecretRaw(val string) bool {
	if strings.Contains(val, "goroutine ") || strings.Contains(val, "\n\t/") {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(val))
	if lower == "" {
		return false
	}
	for _, pfx := range reconcileSecretPrefixes {
		if strings.HasPrefix(lower, pfx) {
			return true
		}
	}
	for _, sub := range reconcileSecretSubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return strings.Contains(lower, "://") && strings.Contains(lower, "@")
}

var validateStageMarkers = []string{
	"config test failed",
	"config check failed",
	"validation failed",
	"invalid xray config",
	"invalid core config",
	"invalid haproxy config",
	"not valid json",
	"syntax error",
}

var restartStageMarkers = []string{
	"restart failed",
	"reload failed",
	"service restart",
	"service reload",
	"is not running",
	"grpc api not ready",
	"address already in use",
	"bind:",
}

func containsAnySubstring(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// ClassifyAgentApplyStage infers the canonical ReconcileStage from an agent apply error string
// and rolled_back flag returned by PUT /agent/v1/core/config or PUT /agent/v1/xray/config.
func ClassifyAgentApplyStage(respErr string, rolledBack bool) ReconcileStage {
	lower := strings.ToLower(strings.TrimSpace(respErr))
	if strings.Contains(lower, "rollback failed") {
		return ReconcileStageRollback
	}
	if strings.HasPrefix(lower, "no_restart apply refused") {
		return ReconcileStageApply
	}
	if containsAnySubstring(lower, validateStageMarkers) {
		return ReconcileStageValidate
	}
	if rolledBack || strings.HasPrefix(lower, "apply failed:") || containsAnySubstring(lower, restartStageMarkers) {
		return ReconcileStageRestart
	}
	return ReconcileStageApply
}

// ConciseAgentApplyReason sanitizes an agent apply error string and strips redundant leading
// "apply failed: " boilerplate when a more specific cause follows.
func ConciseAgentApplyReason(respErr, coreType string) string {
	cleaned := SanitizeReconcileText(respErr)
	if cleaned == "" {
		if strings.TrimSpace(coreType) == "" {
			return "agent rejected config"
		}
		return fmt.Sprintf("agent rejected %s config", strings.TrimSpace(coreType))
	}
	if cleaned == redactedPlaceholder {
		return cleaned
	}
	if strings.HasPrefix(strings.ToLower(cleaned), "apply failed:") {
		if rest := strings.TrimSpace(cleaned[len("apply failed:"):]); rest != "" {
			return rest
		}
	}
	return cleaned
}

// ConciseTransportReason returns a concise, sanitized reason from an agent transport/API error.
func ConciseTransportReason(err error) string {
	if err == nil {
		return ""
	}
	var apiErr *proto.APIError
	if errors.As(err, &apiErr) && apiErr != nil {
		if msg := SanitizeReconcileText(apiErr.Message); msg != "" {
			return msg
		}
		if apiErr.Code != "" {
			return SanitizeReconcileText(fmt.Sprintf("agent returned HTTP %d (%s)", apiErr.StatusCode, apiErr.Code))
		}
		return fmt.Sprintf("agent returned HTTP %d", apiErr.StatusCode)
	}
	raw := SanitizeReconcileText(err.Error())
	if raw == "" || raw == redactedPlaceholder {
		return raw
	}
	// Strip verbose proto transport wrapper prefix while preserving the underlying cause (e.g. dial/TLS error).
	if strings.HasPrefix(raw, "proto: agent request ") {
		if idx := strings.Index(raw, " failed: "); idx >= 0 {
			if rest := strings.TrimSpace(raw[idx+len(" failed: "):]); rest != "" {
				return rest
			}
		}
		return strings.TrimPrefix(raw, "proto: ")
	}
	return raw
}

func classifyTransportErrorStage(err error) ReconcileStage {
	var apiErr *proto.APIError
	if errors.As(err, &apiErr) && apiErr != nil && apiErr.StatusCode == http.StatusBadRequest {
		return ReconcileStageValidate
	}
	return ReconcileStageApply
}

func ensureReconcileError(err error) *ReconcileError {
	if err == nil {
		return nil
	}
	var recErr *ReconcileError
	if errors.As(err, &recErr) && recErr != nil {
		return recErr
	}
	return &ReconcileError{
		Stage:  ReconcileStageValidate,
		Reason: SanitizeReconcileText(err.Error()),
		Err:    err,
	}
}
