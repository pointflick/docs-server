// Package admin holds editable simulator/admin defaults: the device-type
// catalog (advertised state schemas + default values + placement) used by
// the simulation lab. Wire types (StateValue/Position/StateProperty) stay
// in internal/model; templates live here so operators can tune defaults
// without touching the protocol model.
package admin

import "github.com/pointflick/control-plane/internal/model"

func numProp(name, unit string, min, max float64, desc string) model.StateProperty {
	return model.StateProperty{Name: name, Kind: model.StateKindNumber, Unit: unit, Min: &min, Max: &max,
		Writable: true, Description: desc}
}

func boolProp(name, desc string) model.StateProperty {
	return model.StateProperty{Name: name, Kind: model.StateKindBool, Writable: true, Description: desc}
}

func enumProp(name string, values []string, desc string) model.StateProperty {
	return model.StateProperty{Name: name, Kind: model.StateKindString, Enum: values, Writable: true, Description: desc}
}

func strProp(name, desc string, writable bool) model.StateProperty {
	return model.StateProperty{Name: name, Kind: model.StateKindString, Writable: writable, Description: desc}
}

// DeviceTypeSpec is a catalog entry for a simulator/device archetype.
type DeviceTypeSpec struct {
	Type     string                      `json:"type"`
	Label    string                      `json:"label"`
	Icon     string                      `json:"icon"`
	HeightZ  float64                     `json:"height_z"`
	Schema   []model.StateProperty       `json:"state_schema"`
	Defaults map[string]model.StateValue `json:"state"`
}

// DeviceTypes is the simulator archetype catalog (fan/light/aircon/tv/
// speaker/monitor plus stream-node and ring defaults).
var DeviceTypes = map[string]DeviceTypeSpec{
	"light": {
		Type: "light", Label: "Light", Icon: "light", HeightZ: 0.8,
		Schema: []model.StateProperty{
			boolProp("power", "on/off"),
			numProp("brightness", "%", 0, 100, "brightness 0-100"),
			numProp("color_temp_k", "K", 1800, 6500, "white temperature"),
			enumProp("mode", []string{"white", "color", "scene"}, "lighting mode"),
		},
		Defaults: map[string]model.StateValue{
			"power": model.BoolState(false), "brightness": model.NumState(80),
			"color_temp_k": model.NumState(3000), "mode": model.StrState("white"),
		},
	},
	"fan": {
		Type: "fan", Label: "Fan", Icon: "fan", HeightZ: 0.6,
		Schema: []model.StateProperty{
			boolProp("power", "on/off"),
			numProp("speed", "", 0, 3, "speed step 0-3"),
			boolProp("oscillation", "oscillate"),
			enumProp("direction", []string{"cw", "ccw"}, "rotation direction"),
		},
		Defaults: map[string]model.StateValue{
			"power": model.BoolState(false), "speed": model.NumState(1),
			"oscillation": model.BoolState(false), "direction": model.StrState("cw"),
		},
	},
	"aircon": {
		Type: "aircon", Label: "Air conditioner", Icon: "aircon", HeightZ: 2.2,
		Schema: []model.StateProperty{
			boolProp("power", "on/off"),
			enumProp("mode", []string{"cool", "heat", "fan", "dry", "auto"}, "HVAC mode"),
			numProp("setpoint_c", "°C", 16, 30, "target temperature"),
			numProp("fan_speed", "", 0, 3, "fan speed step 0-3"),
			boolProp("swing", "louver swing"),
		},
		Defaults: map[string]model.StateValue{
			"power": model.BoolState(false), "mode": model.StrState("cool"),
			"setpoint_c": model.NumState(24), "fan_speed": model.NumState(1), "swing": model.BoolState(false),
		},
	},
	"tv": {
		Type: "tv", Label: "TV", Icon: "tv", HeightZ: 1.2,
		Schema: []model.StateProperty{
			boolProp("power", "on/off"),
			enumProp("input", []string{"hdmi1", "hdmi2", "cast", "tuner"}, "active input"),
			numProp("volume", "%", 0, 100, "volume 0-100"),
			boolProp("muted", "muted"),
			numProp("brightness", "%", 0, 100, "screen brightness"),
		},
		Defaults: map[string]model.StateValue{
			"power": model.BoolState(false), "input": model.StrState("hdmi1"),
			"volume": model.NumState(30), "muted": model.BoolState(false), "brightness": model.NumState(70),
		},
	},
	"speaker": {
		Type: "speaker", Label: "Speaker", Icon: "speaker", HeightZ: 0.5,
		Schema: []model.StateProperty{
			boolProp("power", "on/off"),
			numProp("volume", "%", 0, 100, "volume 0-100"),
			enumProp("source", []string{"wifi", "bt", "line-in"}, "audio source"),
			boolProp("muted", "muted"),
			boolProp("playing", "currently playing"),
		},
		Defaults: map[string]model.StateValue{
			"power": model.BoolState(false), "volume": model.NumState(40),
			"source": model.StrState("wifi"), "muted": model.BoolState(false), "playing": model.BoolState(false),
		},
	},
	"monitor": {
		Type: "monitor", Label: "Monitor", Icon: "monitor", HeightZ: 1.1,
		Schema: []model.StateProperty{
			boolProp("power", "on/off"),
			numProp("brightness", "%", 0, 100, "brightness 0-100"),
			enumProp("input", []string{"hdmi1", "hdmi2", "dp", "usb-c"}, "active input"),
		},
		Defaults: map[string]model.StateValue{
			"power": model.BoolState(false), "brightness": model.NumState(75), "input": model.StrState("hdmi1"),
		},
	},
	"rx": {
		Type: "rx", Label: "Rx receiver", Icon: "rx", HeightZ: 1.5,
		Schema: []model.StateProperty{
			boolProp("connected", "stream connected"),
			numProp("rssi_dbm", "dBm", -120, 0, "last reported signal"),
			strProp("firmware", "reported firmware", false),
		},
		Defaults: map[string]model.StateValue{
			"connected": model.BoolState(false), "rssi_dbm": model.NumState(0), "firmware": model.StrState("sim-1"),
		},
	},
	"edge": {
		Type: "edge", Label: "Edge relay", Icon: "edge", HeightZ: 1.5,
		Schema: []model.StateProperty{
			boolProp("connected", "stream connected"),
			numProp("rssi_dbm", "dBm", -120, 0, "last relayed RSSI"),
			strProp("firmware", "reported firmware", false),
		},
		Defaults: map[string]model.StateValue{
			"connected": model.BoolState(false), "rssi_dbm": model.NumState(0), "firmware": model.StrState("sim-1"),
		},
	},
	"ring": {
		Type: "ring", Label: "Ring", Icon: "ring", HeightZ: 0,
		Schema: []model.StateProperty{
			numProp("battery_pct", "%", 0, 100, "ring battery (advertised when known)"),
			boolProp("charging", "charging"),
		},
		Defaults: map[string]model.StateValue{},
	},
	"device": {
		Type: "device", Label: "Generic device", Icon: "device", HeightZ: 0.5,
		Schema: []model.StateProperty{
			boolProp("power", "on/off"),
			numProp("level", "%", 0, 100, "generic level 0-100"),
		},
		Defaults: map[string]model.StateValue{
			"power": model.BoolState(false), "level": model.NumState(50),
		},
	},
}

// SpecFor resolves a catalog spec: explicit type first, then the
// workload-kind default (`device` generic for keyless devices).
func SpecFor(kind, deviceType string) (DeviceTypeSpec, bool) {
	if deviceType != "" {
		if spec, ok := DeviceTypes[deviceType]; ok {
			return spec, true
		}
	}
	switch kind {
	case model.KindRx:
		return DeviceTypes[model.KindRx], true
	case model.KindEdge:
		return DeviceTypes[model.KindEdge], true
	case model.KindRing:
		return DeviceTypes[model.KindRing], true
	default:
		return DeviceTypes["device"], deviceType == ""
	}
}

// Types returns the sorted catalog type names.
func Types() []string {
	out := make([]string, 0, len(DeviceTypes))
	for name := range DeviceTypes {
		out = append(out, name)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// DefaultState merges catalog defaults with caller overrides (fresh map).
func DefaultState(spec DeviceTypeSpec, overrides map[string]model.StateValue) map[string]model.StateValue {
	out := model.CopyState(spec.Defaults)
	if out == nil {
		out = map[string]model.StateValue{}
	}
	for k, v := range overrides {
		out[k] = v
	}
	return out
}

// DefaultPosition returns the grid placement for the index-th node of a
// kind (rings are unplaced and return nil).
func DefaultPosition(kind string, index int, spec DeviceTypeSpec) *model.Position {
	if kind == model.KindRing {
		return nil
	}
	z := spec.HeightZ
	if index < 0 {
		index = 0
	}
	return &model.Position{
		X: 1.0 + float64(index%4)*1.9,
		Y: 1.0 + float64(index/4)*1.7,
		Z: z,
	}
}
