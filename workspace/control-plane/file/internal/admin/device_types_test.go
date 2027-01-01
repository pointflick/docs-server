package admin_test

import (
	"testing"

	"github.com/pointflick/control-plane/internal/admin"
	"github.com/pointflick/control-plane/internal/model"
)

// TestCatalogIntegrity checks every editable template is self-consistent:
// unique property names, valid kinds, sane ranges/enums, and defaults
// that validate against their own schema.
func TestCatalogIntegrity(t *testing.T) {
	want := []string{"aircon", "device", "edge", "fan", "light", "monitor", "ring", "rx", "speaker", "tv"}
	got := admin.Types()
	if len(got) != len(want) {
		t.Fatalf("catalog types=%v want %v", got, want)
	}
	for i, name := range want {
		if got[i] != name {
			t.Fatalf("Types()[%d]=%q want %q (sorted)", i, got[i], name)
		}
	}
	for typ, spec := range admin.DeviceTypes {
		if spec.Type != typ {
			t.Fatalf("%s: spec.Type=%q", typ, spec.Type)
		}
		if spec.Label == "" || spec.Icon == "" {
			t.Fatalf("%s: missing label/icon", typ)
		}
		if spec.HeightZ < 0 {
			t.Fatalf("%s: negative default height %v", typ, spec.HeightZ)
		}
		seen := map[string]bool{}
		for _, p := range spec.Schema {
			if seen[p.Name] {
				t.Fatalf("%s: duplicate property %q", typ, p.Name)
			}
			seen[p.Name] = true
			switch p.Kind {
			case model.StateKindBool:
			case model.StateKindNumber:
				if p.Min != nil && p.Max != nil && *p.Min > *p.Max {
					t.Fatalf("%s.%s: min > max", typ, p.Name)
				}
			case model.StateKindString:
				if len(p.Enum) > 0 {
					dup := map[string]bool{}
					for _, e := range p.Enum {
						if dup[e] {
							t.Fatalf("%s.%s: duplicate enum %q", typ, p.Name, e)
						}
						dup[e] = true
					}
				}
			default:
				t.Fatalf("%s.%s: unknown kind %q", typ, p.Name, p.Kind)
			}
		}
		// Defaults must validate against the advertised schema and may
		// only use advertised properties.
		if msg := model.ValidateState(spec.Schema, spec.Defaults); msg != "" {
			t.Fatalf("%s: defaults invalid: %s", typ, msg)
		}
		for k := range spec.Defaults {
			if !seen[k] && len(spec.Schema) > 0 {
				t.Fatalf("%s: default for unadvertised property %q", typ, k)
			}
		}
		t.Logf("catalog %s: %d properties, %d defaults", typ, len(spec.Schema), len(spec.Defaults))
	}
}

func TestSpecForResolution(t *testing.T) {
	cases := []struct {
		kind, deviceType, want string
		ok                     bool
	}{
		{kind: model.KindDevice, deviceType: "fan", want: "fan", ok: true},
		{kind: model.KindDevice, deviceType: "aircon", want: "aircon", ok: true},
		{kind: model.KindDevice, deviceType: "", want: "device", ok: true},
		{kind: model.KindRx, deviceType: "", want: "rx", ok: true},
		{kind: model.KindEdge, deviceType: "", want: "edge", ok: true},
		{kind: model.KindRing, deviceType: "", want: "ring", ok: true},
		{kind: model.KindDevice, deviceType: "nope", want: "", ok: false},
	}
	for _, tc := range cases {
		spec, ok := admin.SpecFor(tc.kind, tc.deviceType)
		if ok != tc.ok || (ok && spec.Type != tc.want) {
			t.Fatalf("SpecFor(%q,%q)=(%q,%v) want (%q,%v)", tc.kind, tc.deviceType, spec.Type, ok, tc.want, tc.ok)
		}
	}
}

func TestDefaultStateMergesOverrides(t *testing.T) {
	spec, _ := admin.SpecFor(model.KindDevice, "light")
	out := admin.DefaultState(spec, map[string]model.StateValue{
		"power":      model.BoolState(true),
		"brightness": model.NumState(42),
	})
	if v, ok := out["power"].BoolVal(); !ok || !v {
		t.Fatalf("override power not applied: %v", out["power"].Display())
	}
	if v, ok := out["brightness"].Float(); !ok || v != 42 {
		t.Fatalf("override brightness not applied: %v", out["brightness"].Display())
	}
	// Catalog defaults must not be mutated by overrides.
	if v, _ := spec.Defaults["power"].BoolVal(); v {
		t.Fatal("catalog default mutated by override")
	}
	if msg := model.ValidateState(spec.Schema, out); msg != "" {
		t.Fatalf("merged state invalid: %s", msg)
	}
}

func TestDefaultPositionGrid(t *testing.T) {
	spec, _ := admin.SpecFor(model.KindDevice, "light")
	if p := admin.DefaultPosition(model.KindRing, 0, spec); p != nil {
		t.Fatalf("ring must be unplaced, got %+v", p)
	}
	p0 := admin.DefaultPosition(model.KindDevice, 0, spec)
	p1 := admin.DefaultPosition(model.KindDevice, 1, spec)
	p4 := admin.DefaultPosition(model.KindDevice, 4, spec)
	if p0 == nil || p1 == nil || p4 == nil {
		t.Fatal("device placement must not be nil")
	}
	if p0.X == p1.X || p4.Y <= p0.Y {
		t.Fatalf("grid placements must spread: p0=%+v p1=%+v p4=%+v", p0, p1, p4)
	}
	if p0.Z != spec.HeightZ {
		t.Fatalf("z=%v want catalog height %v", p0.Z, spec.HeightZ)
	}
	if !p0.Valid() {
		t.Fatalf("placement invalid: %+v", p0)
	}
}
