package model_test

import (
	"encoding/json"
	"testing"

	"github.com/pointflick/control-plane/internal/model"
)

func TestStateValueJSONRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   model.StateValue
		json string
	}{
		{name: "number", in: model.NumState(21.5), json: "21.5"},
		{name: "string", in: model.StrState("cool"), json: `"cool"`},
		{name: "bool", in: model.BoolState(true), json: "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != tc.json {
				t.Fatalf("marshal=%s want %s", data, tc.json)
			}
			var out model.StateValue
			if err := json.Unmarshal(data, &out); err != nil {
				t.Fatal(err)
			}
			if out.Display() != tc.in.Display() {
				t.Fatalf("roundtrip display=%q want %q", out.Display(), tc.in.Display())
			}
		})
	}
}

func TestValidateStateAgainstSchema(t *testing.T) {
	// Schema validation itself is covered against the admin catalog in
	// internal/admin/device_types_test.go; here a hand-built schema.
	min, max := 16.0, 30.0
	schema := []model.StateProperty{
		{Name: "power", Kind: model.StateKindBool, Writable: true},
		{Name: "setpoint_c", Kind: model.StateKindNumber, Min: &min, Max: &max, Writable: true},
		{Name: "mode", Kind: model.StateKindString, Enum: []string{"cool", "heat"}, Writable: true},
	}
	good := map[string]model.StateValue{
		"power":      model.BoolState(true),
		"setpoint_c": model.NumState(22),
		"mode":       model.StrState("cool"),
	}
	if msg := model.ValidateState(schema, good); msg != "" {
		t.Fatalf("valid state rejected: %s", msg)
	}
	for name, bad := range map[string]map[string]model.StateValue{
		"out of range": {"setpoint_c": model.NumState(40)},
		"bad enum":     {"mode": model.StrState("swamp")},
		"wrong kind":   {"power": model.NumState(1)},
		"unknown":      {"warp": model.NumState(1)},
	} {
		if msg := model.ValidateState(schema, bad); msg == "" {
			t.Fatalf("%s: invalid state accepted", name)
		}
	}
}

func TestPositionValid(t *testing.T) {
	p := &model.Position{X: 1, Y: 2, Z: 0.5}
	if !p.Valid() {
		t.Fatal("finite position rejected")
	}
	var nilPos *model.Position
	if nilPos.Valid() {
		t.Fatal("nil position accepted")
	}
}
