//go:build linux

package metrics

import (
	"context"

	"github.com/prorok210/waygate/internal/proto"
)

type linuxHostInfoCollector struct {
	proc *procHostInfoCollector
}

var _ PublicIPDetector = (*linuxHostInfoCollector)(nil)

// NewHostInfoCollector constructs the Linux /proc and /sys HostInfoCollector.
func NewHostInfoCollector(cfg HostInfoConfig) HostInfoCollector {
	return &linuxHostInfoCollector{
		proc: newProcHostInfoCollector(cfg, true),
	}
}

func (c *linuxHostInfoCollector) Collect(ctx context.Context) (proto.HostInfoResponse, error) {
	return c.proc.collectFromRoots(ctx)
}

func (c *linuxHostInfoCollector) DetectPublicIPs() HostPublicIPs {
	if c == nil || c.proc == nil {
		return HostPublicIPs{}
	}
	return c.proc.DetectPublicIPs()
}
