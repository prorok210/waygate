package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/tunnel"
)

// WithMirrorHealthTestOptions customizes mirror healthcheck probing in in-process Go E2E tests.
func WithMirrorHealthTestOptions(
	allowPrivate bool,
	checkInterval time.Duration,
	probeDialFn func(ctx context.Context, network, addr string) (net.Conn, error),
) AppOption {
	return func(o *appOptions) {
		o.allowPrivateMirrorHealth = allowPrivate
		o.mirrorCheckInterval = checkInterval
		o.mirrorProbeDialFn = probeDialFn
	}
}

func (a *App) buildSubHandler(o *appOptions, subPrefix string, trustedProxies []netip.Prefix, trustProxy bool) (http.Handler, error) {
	prefix := strings.Trim(strings.TrimSpace(subPrefix), "/")
	if prefix == "" {
		prefix = strings.Trim(strings.TrimSpace(a.settingsMgr.CurrentDynamicHandlerConfig().Prefix), "/")
	}
	if prefix == "" {
		prefix = "sub"
	}

	subProvider, err := clustersync.NewSubProvider(clustersync.SubProviderConfig{
		Store:               a.store,
		SubBaseURL:          a.cfg.SubBaseURL,
		SubMirrorURLs:       append([]string(nil), a.cfg.SubMirrorURLs...),
		SubPrefix:           prefix,
		ProfileTitle:        a.cfg.ProfileTitle,
		ProfileUpdateHours:  a.cfg.ProfileUpdateHours,
		GeneralSettingsFunc: a.settingsMgr.CurrentEffectiveGeneralSettings,
		PageConfigFunc:      a.settingsMgr.CurrentPageConfig,
		XrayOptionsFunc:     a.settingsMgr.CurrentXraySubscriptionOptions,
		RenderOptionsFunc:   a.settingsMgr.CurrentRenderOptions,
		Clock:               a.clock,
	})
	if err != nil {
		return nil, fmt.Errorf("waygated: init subscription provider: %w", err)
	}

	subOpts := []sub.Option{
		sub.WithClock(a.clock),
		sub.WithLogger(a.logger),
		sub.WithTrustProxy(trustProxy),
		sub.WithTrustedProxies(trustedProxies),
		sub.WithDynamicConfig(a.settingsMgr.CurrentDynamicHandlerConfig),
	}
	if o != nil && o.strictSingBoxTransport {
		subOpts = append(subOpts, sub.WithStrictSingBoxTransport(true))
	}
	if a.cfg.SubBaseURL != "" {
		subOpts = append(subOpts, sub.WithBaseURL(a.cfg.SubBaseURL))
	}
	if len(a.cfg.SubMirrorURLs) > 0 {
		subOpts = append(subOpts, sub.WithMirrorURLs(a.cfg.SubMirrorURLs))
	}
	h, err := sub.NewHandler(prefix, subProvider, subOpts...)
	if err != nil {
		return nil, fmt.Errorf("waygated: init subscription handler: %w", err)
	}
	return h, nil
}

func (a *App) buildMirrorSubProxyFactory(o *appOptions) (tunnel.SubProxyHandlerFactory, error) {
	// Reverse mirror sub proxy trusts only loopback because MirrorSubProxyHandler
	// strips untrusted proxy headers and sets RemoteAddr=127.0.0.1:0 from the
	// verified agent connection.
	subHandler, err := a.buildSubHandler(o, "", nil, true)
	if err != nil {
		return nil, err
	}
	return func(nodeID int64) http.Handler {
		return server.NewMirrorSubProxyHandler(
			nodeID,
			a.store,
			subHandler,
			a.settingsMgr.CurrentDynamicHandlerConfig,
		)
	}, nil
}

func (a *App) initMirrors(ctx context.Context, o *appOptions, resolveIPs func(context.Context, string) ([]netip.Addr, error)) error {
	var checkInterval time.Duration
	var allowPrivate bool
	var probeDialFn func(ctx context.Context, network, addr string) (net.Conn, error)
	if o != nil {
		checkInterval = o.mirrorCheckInterval
		allowPrivate = o.allowPrivateMirrorHealth
		probeDialFn = o.mirrorProbeDialFn
	}
	mgr, err := clustersync.NewMirrorManager(clustersync.MirrorManagerConfig{
		Store:   a.store,
		Box:     a.box,
		Clients: a.agentClientFactory,
		HasTunnelSession: func(nodeID int64) bool {
			if a.tunnelRegistry == nil {
				return false
			}
			_, ok := a.tunnelRegistry.GetSessionInfo(nodeID)
			return ok
		},
		SubPrefixFunc: func() string {
			return a.settingsMgr.CurrentDynamicHandlerConfig().Prefix
		},
		OnEffectiveMirrorsChanged: func(urls []string) {
			a.settingsMgr.SetManagedMirrorURLs(urls)
		},
		OnMirrorsUpdated: func() {
			if a.sseHub != nil {
				a.sseHub.PublishMirrorsUpdated(a.clock().Unix())
			}
		},
		CheckInterval:           checkInterval,
		AllowPrivateHealthcheck: allowPrivate,
		ResolveIPs:              resolveIPs,
		ProbeDialFn:             probeDialFn,
		Clock:                   a.clock,
		Logger:                  a.logger,
	})
	if err != nil {
		return fmt.Errorf("waygated: init mirror manager: %w", err)
	}
	a.mirrorMgr = mgr
	a.settingsMgr.SetOnSubPrefixChanged(mgr.OnSubPrefixChanged)
	mgr.RefreshEffectiveMirrors(ctx)
	return nil
}
