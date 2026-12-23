package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/certs"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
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

// WithMirrorACMETestOptions overrides ACME directory URL, HTTP client, and DNS propagation wait in tests.
func WithMirrorACMETestOptions(dirURL string, httpClient *http.Client, dnsWait time.Duration) AppOption {
	return func(o *appOptions) {
		o.acmeDirectoryURL = strings.TrimSpace(dirURL)
		o.acmeHTTPClient = httpClient
		o.acmeDNSWait = dnsWait
	}
}

type mirrorProviderResolverAdapter struct {
	inner *ipProviderResolverAdapter
}

func (a *mirrorProviderResolverAdapter) ResolveDNSProvider(ctx context.Context, providerID int64) (ipmgmt.DNSProvider, error) {
	if a == nil || a.inner == nil {
		return nil, errors.New("waygated: provider resolver is not configured")
	}
	prov, err := a.inner.ResolveProviderByID(ctx, providerID)
	if err != nil {
		return nil, err
	}
	dnsProv, ok := prov.(ipmgmt.DNSProvider)
	if !ok {
		return nil, fmt.Errorf("%w: provider %d (%s) does not manage DNS records", ipmgmt.ErrInvalidConfig, providerID, prov.Kind())
	}
	return dnsProv, nil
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
		Registry:            a.coreRegistry,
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
	a.registerSubProvider(subProvider)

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
	trustedProxies, err := a.cfg.ParsedTrustedProxies()
	if err != nil {
		return nil, fmt.Errorf("waygated: parse trusted_proxies for mirror sub proxy: %w", err)
	}
	return func(nodeID int64) http.Handler {
		return server.NewMirrorSubProxyHandler(
			nodeID,
			a.store,
			subHandler,
			a.settingsMgr.CurrentDynamicHandlerConfig,
			trustedProxies...,
		)
	}, nil
}

func newHardenedACMEHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return ipmgmt.NewHTTPClient(timeout)
}

func (a *App) initMirrorACME(o *appOptions) (*certs.Manager, *http.Client, error) {
	var acmeDirURL string
	var acmeHTTPClient *http.Client
	var acmeDNSWait time.Duration
	var ownACMEClient *http.Client
	if o != nil {
		acmeDirURL = o.acmeDirectoryURL
		acmeHTTPClient = o.acmeHTTPClient
		acmeDNSWait = o.acmeDNSWait
	}
	if acmeHTTPClient == nil {
		ownACMEClient = newHardenedACMEHTTPClient(30 * time.Second)
		acmeHTTPClient = ownACMEClient
	}
	acmeMgr, err := certs.NewManager(certs.Config{
		Store:              a.store,
		Box:                a.box,
		DirectoryURL:       acmeDirURL,
		HTTPClient:         acmeHTTPClient,
		DNSPropagationWait: acmeDNSWait,
		Clock:              a.clock,
	})
	if err != nil {
		if ownACMEClient != nil {
			ownACMEClient.CloseIdleConnections()
		}
		return nil, nil, fmt.Errorf("waygated: init ACME manager: %w", err)
	}
	return acmeMgr, ownACMEClient, nil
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
	acmeMgr, ownACMEClient, err := a.initMirrorACME(o)
	if err != nil {
		return err
	}
	a.acmeHTTPClient = ownACMEClient

	var providerResolver clustersync.MirrorProviderResolver
	if a.providerResolver != nil {
		providerResolver = &mirrorProviderResolverAdapter{inner: a.providerResolver}
	}

	mgr, err := clustersync.NewMirrorManager(clustersync.MirrorManagerConfig{
		Store:     a.store,
		Box:       a.box,
		Clients:   a.agentClientFactory,
		Registry:  a.coreRegistry,
		Providers: providerResolver,
		ACME:      acmeMgr,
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
			a.invalidateSubTopologyCache()
		},
		OnMirrorsUpdated: func() {
			a.invalidateSubTopologyCache()
			if a.sseHub != nil {
				a.sseHub.PublishMirrorsUpdated(a.clock().Unix())
			}
		},
		SyncNodeCore: func(callCtx context.Context, nodeID int64) error {
			if a.syncer == nil {
				return nil
			}
			_, syncErr := a.syncer.SyncNode(callCtx, nodeID)
			return syncErr
		},
		CheckInterval:           checkInterval,
		AllowPrivateHealthcheck: allowPrivate,
		ResolveIPs:              resolveIPs,
		ProbeDialFn:             probeDialFn,
		Clock:                   a.clock,
		Logger:                  a.logger,
	})
	if err != nil {
		if ownACMEClient != nil {
			ownACMEClient.CloseIdleConnections()
		}
		return fmt.Errorf("waygated: init mirror manager: %w", err)
	}
	a.acmeMgr = acmeMgr
	a.mirrorMgr = mgr
	a.settingsMgr.SetOnSubPrefixChanged(mgr.OnSubPrefixChanged)
	if a.syncer != nil {
		a.syncer.SetOnTokenDeactivated(mgr.InvalidateTokenCache)
	}
	mgr.RefreshEffectiveMirrors(ctx)
	return a.initNodeTLSCerts(providerResolver, acmeMgr)
}

func (a *App) initNodeTLSCerts(providerResolver clustersync.MirrorProviderResolver, acmeMgr *certs.Manager) error {
	tlsMgr, err := clustersync.NewNodeTLSCertManager(clustersync.NodeTLSCertManagerConfig{
		Store:     a.store,
		Box:       a.box,
		Clients:   a.agentClientFactory,
		Providers: providerResolver,
		ACME:      acmeMgr,
		Registry:  a.coreRegistry,
		OnCertsUpdated: func(nodeID int64) {
			if a.sseHub != nil {
				a.sseHub.PublishNodeTLSCertsUpdated(nodeID, a.clock().Unix())
			}
		},
		Clock:  a.clock,
		Logger: a.logger,
	})
	if err != nil {
		return fmt.Errorf("waygated: init node tls cert manager: %w", err)
	}
	a.tlsCertMgr = tlsMgr
	if a.syncer != nil {
		a.syncer.SetTLSCertManager(tlsMgr)
	}
	return nil
}

// Verify store interface satisfaction explicitly at compile time.
var _ certs.AccountStore = (*store.Store)(nil)
