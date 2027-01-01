// Device adapters: the seam between authorized actions and vendor
// devices (docs/09: the control-plane checks the action byte against
// the device allowed set; the adapter maps it to the vendor call).
//
// Current wiring is the model.AdapterFunc registry in core.go
// (driver name -> func(action, arg)). The DeviceAdapter interface below
// is the planned expansion point: one file per driver
// (adapters_wiz.go, adapters_lifx.go, adapters_http.go) implementing
// Execute, registered by Driver() at startup. No driver adapters ship
// in the workshop implementation; tests inject fakes via model.AdapterFunc.
package controlplane

import (
	"github.com/pointflick/control-plane/internal/model"
)

// DeviceAdapter executes one authorized action on one device family.
type DeviceAdapter interface {
	// Driver returns the adapter.driver name used at enrollment
	// ("wiz" | "lifx" | "http", see docs/09 adapter schema).
	Driver() string
	// Execute performs action (v0 action byte) with its opaque arg.
	// Errors are logged by the caller; execution is otherwise fire-and-forget.
	Execute(action int, arg []byte) error
}

// FuncAdapter adapts an model.AdapterFunc to DeviceAdapter (test/legacy wiring).
type FuncAdapter struct {
	Name string
	Fn   model.AdapterFunc
}

// Driver implements DeviceAdapter.
func (a FuncAdapter) Driver() string { return a.Name }

// Execute implements DeviceAdapter.
func (a FuncAdapter) Execute(action int, arg []byte) error {
	if a.Fn != nil {
		a.Fn(action, arg)
	}
	return nil
}
