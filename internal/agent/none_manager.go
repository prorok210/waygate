package agent

import (
	"context"
	"fmt"

	"github.com/prorok210/waygate/internal/proto"
)

// NoneCoreManager implements CoreManager for agent-first mode (core_type="none")
// when no proxy/routing core is active on the node.
type NoneCoreManager struct{}

var _ CoreManager = (*NoneCoreManager)(nil)

// NewNoneCoreManager returns a CoreManager representing an unconfigured/idle core state.
func NewNoneCoreManager() *NoneCoreManager {
	return &NoneCoreManager{}
}

// CoreType returns "none".
func (m *NoneCoreManager) CoreType() string {
	return CoreTypeNone
}

// Capabilities returns the runtime capabilities when no proxy/routing core is active.
func (m *NoneCoreManager) Capabilities() proto.CoreCapabilities {
	return proto.CoreCapabilities{
		SupportsClientTermination: false,
		SupportsL4Passthrough:     false,
		SupportsLiveUserSync:      false,
		SupportsTrafficStats:      false,
		SupportsGracefulReload:    false,
		SupportsRawConfig:         false,
		SupportsTemplateMode:      false,
		SupportsTransitProbe:      true,
	}
}

// Status returns a stopped, unconfigured core status with valid capabilities.
func (m *NoneCoreManager) Status(_ context.Context) proto.CoreStatus {
	caps := m.Capabilities()
	return proto.CoreStatus{
		CoreType:       CoreTypeNone,
		CoreVersion:    "",
		CoreRunning:    false,
		ConfigHash:     "",
		ActiveInbounds: []string{},
		Capabilities:   &caps,
	}
}

// GetConfig returns an empty configuration response in agent-first mode.
func (m *NoneCoreManager) GetConfig(_ context.Context) (proto.GetCoreConfigResponse, error) {
	return proto.GetCoreConfigResponse{
		CoreType:       CoreTypeNone,
		CoreVersion:    "",
		CoreRunning:    false,
		Config:         "",
		ConfigHash:     "",
		ActiveInbounds: []string{},
		LastGoodHash:   "",
	}, nil
}

// ApplyConfig fails closed because no active core is configured.
func (m *NoneCoreManager) ApplyConfig(_ context.Context, req proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	if err := checkTargetCoreType(req.CoreType, CoreTypeNone); err != nil {
		return proto.ApplyCoreConfigResponse{}, err
	}
	return proto.ApplyCoreConfigResponse{
		Applied:  false,
		CoreType: CoreTypeNone,
		Error:    "no active core configured",
	}, fmt.Errorf("%w: no active core configured", ErrUnsupportedCoreOperation)
}

// ValidateConfig fails closed because no active core is configured.
func (m *NoneCoreManager) ValidateConfig(_ context.Context, req proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error) {
	if err := checkTargetCoreType(req.CoreType, CoreTypeNone); err != nil {
		return proto.ValidateCoreConfigResponse{}, err
	}
	return proto.ValidateCoreConfigResponse{
		Valid:    false,
		CoreType: CoreTypeNone,
		Error:    "no active core configured",
	}, fmt.Errorf("%w: no active core configured", ErrUnsupportedCoreOperation)
}

// Restart fails closed because no active core is configured.
func (m *NoneCoreManager) Restart(_ context.Context, _ proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	return proto.RestartCoreResponse{
		Restarted: false,
		CoreType:  CoreTypeNone,
		Error:     "no active core configured",
	}, fmt.Errorf("%w: no active core configured", ErrUnsupportedCoreOperation)
}

// Reload fails closed because no active core is configured.
func (m *NoneCoreManager) Reload(_ context.Context) (proto.RestartCoreResponse, error) {
	return proto.RestartCoreResponse{
		Restarted: false,
		CoreType:  CoreTypeNone,
		Reloaded:  false,
		Error:     "no active core configured",
	}, fmt.Errorf("%w: no active core configured", ErrUnsupportedCoreOperation)
}
