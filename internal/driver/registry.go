package driver

import (
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/haproxy"
	"github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/driver/xray"
)

// RegisterDefaultDrivers explicitly registers the built-in "xray", "haproxy", and "singbox"
// drivers into r without relying on package init() side effects.
func RegisterDefaultDrivers(r *core.Registry) error {
	for _, drv := range []core.CoreDriver{
		xray.New(),
		haproxy.New(),
		singbox.New(),
	} {
		if err := r.Register(drv); err != nil {
			return err
		}
	}
	return nil
}

// DefaultRegistry returns a fresh Registry explicitly populated with built-in
// "xray", "haproxy", and "singbox" drivers.
func DefaultRegistry() *core.Registry {
	r := core.NewRegistry()
	if err := RegisterDefaultDrivers(r); err != nil {
		panic(err)
	}
	return r
}
