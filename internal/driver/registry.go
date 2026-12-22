package driver

import (
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/haproxy"
	"github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/driver/xray"
)

func init() {
	core.RegisterDefaultDriver(core.CoreTypeXray, func() core.CoreDriver { return xray.New() })
	core.RegisterDefaultDriver(core.CoreTypeHAProxy, func() core.CoreDriver { return haproxy.New() })
	core.RegisterDefaultDriver(core.CoreTypeSingbox, func() core.CoreDriver { return singbox.New() })
}

// DefaultRegistry returns a Registry pre-populated with built-in "xray", "haproxy", and "singbox" drivers.
func DefaultRegistry() *core.Registry {
	return core.DefaultRegistry()
}
