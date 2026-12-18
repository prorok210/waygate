package main

import (
	"context"
	"log"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/tunnel"
)

type tunnelSubProxyBridge struct {
	client atomic.Pointer[tunnel.Client]
}

func (b *tunnelSubProxyBridge) Dial(ctx context.Context) (net.Conn, error) {
	cli := b.client.Load()
	if cli == nil {
		return nil, tunnel.ErrNodeTunnelOffline
	}
	return cli.DialSubProxy(ctx)
}

func (b *tunnelSubProxyBridge) SetClient(cli *tunnel.Client) {
	b.client.Store(cli)
}

func newReverseMirrorServer(cfg AgentConfig, bridge *tunnelSubProxyBridge, errLog *log.Logger) *agent.MirrorServer {
	return agent.NewMirrorServer(agent.MirrorServerConfig{
		StateDir:     mirrorStateDirFromAgentConfig(cfg),
		ListenHost:   cfg.MirrorListenHost,
		DialSubProxy: bridge.Dial,
		ErrorLog:     errLog,
		StaleCache: &agent.MirrorStaleCacheConfig{
			Enabled:    cfg.MirrorCacheEnabled,
			StaleTTL:   time.Duration(cfg.MirrorCacheStaleTTLSec) * time.Second,
			MaxEntries: cfg.MirrorCacheMaxEntries,
			MaxBytes:   int64(cfg.MirrorCacheMaxBytes),
		},
	})
}

func closeReverseMirrorServer(srv *agent.MirrorServer) {
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Close(ctx)
}

func mirrorStateDirFromAgentConfig(cfg AgentConfig) string {
	if p := strings.TrimSpace(cfg.DataDir); p != "" {
		return filepath.Join(filepath.Clean(p), "mirrors")
	}
	if p := strings.TrimSpace(cfg.StatePath); p != "" {
		return filepath.Join(filepath.Dir(p), "mirrors")
	}
	if p := strings.TrimSpace(cfg.CoresDir); p != "" {
		return filepath.Join(filepath.Dir(p), "mirrors")
	}
	return ""
}
