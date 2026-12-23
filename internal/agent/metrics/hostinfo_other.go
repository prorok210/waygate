//go:build !linux

package metrics

import (
	"context"
	"runtime"
	"strings"

	"github.com/prorok210/waygate/internal/proto"
)

type otherHostInfoCollector struct {
	proc        *procHostInfoCollector
	fixtureMode bool
	hasIfacesFn bool
}

var _ PublicIPDetector = (*otherHostInfoCollector)(nil)

// NewHostInfoCollector constructs a HostInfoCollector for non-Linux platforms.
// When fixture roots are supplied, it executes the /proc and /sys collectors
// directly; otherwise it returns a deterministic platform fallback.
func NewHostInfoCollector(cfg HostInfoConfig) HostInfoCollector {
	fixtureMode := strings.TrimSpace(cfg.ProcRoot) != "" ||
		strings.TrimSpace(cfg.SysRoot) != "" ||
		len(cfg.OSReleasePaths) > 0
	return &otherHostInfoCollector{
		proc:        newProcHostInfoCollector(cfg, false),
		fixtureMode: fixtureMode,
		hasIfacesFn: cfg.InterfacesFn != nil,
	}
}

func (c *otherHostInfoCollector) Collect(ctx context.Context) (proto.HostInfoResponse, error) {
	if c.fixtureMode {
		return c.proc.collectFromRoots(ctx)
	}
	return c.collectDeterministicFallback(ctx)
}

func (c *otherHostInfoCollector) DetectPublicIPs() HostPublicIPs {
	if c == nil || c.proc == nil {
		return HostPublicIPs{}
	}
	return c.proc.DetectPublicIPs()
}

func (c *otherHostInfoCollector) collectDeterministicFallback(ctx context.Context) (proto.HostInfoResponse, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return proto.HostInfoResponse{}, err
		}
	}

	hostname, err := c.proc.readHostname()
	if err != nil {
		return proto.HostInfoResponse{}, err
	}

	ifaces := []proto.HostInterfaceInfo{}
	if c.hasIfacesFn {
		ifaces, err = c.proc.readNetInterfaces()
		if err != nil {
			return proto.HostInfoResponse{}, err
		}
	}

	return proto.HostInfoResponse{
		Timestamp: c.proc.clock().UTC().Unix(),
		Hostname:  hostname,
		OS:        c.proc.osName,
		Distro:    c.proc.osName,
		DistroID:  c.proc.osName,
		Kernel:    c.proc.osName,
		Arch:      c.proc.arch,
		UptimeSec: 0,
		CPU: proto.HostCPUInfo{
			Model: c.proc.arch,
			Cores: max(1, runtime.NumCPU()),
		},
		Memory:        proto.HostMemoryInfo{},
		Disks:         []proto.HostDiskInfo{},
		Interfaces:    ifaces,
		TCPCongestion: "",
		Connections:   proto.HostConnectionsInfo{},
	}, nil
}
