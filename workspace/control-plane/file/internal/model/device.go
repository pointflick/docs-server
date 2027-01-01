// Device placement and advertised state (docs/14): a workload may carry a
// room position and a property state map advertised by the device itself
// at enrollment (schema + initial values). Values are numbers (continuous
// or stepped), strings (discrete/enum or free text) or bools.
package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

// Position is a workload location in metres in room coordinates:
// X east, Y north/depth, Z up (object centre height).
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// Valid reports whether the position is finite.
func (p *Position) Valid() bool {
	if p == nil {
		return false
	}
	for _, v := range []float64{p.X, p.Y, p.Z} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// StateValue is one device state value: exactly one of number, string or
// bool is set. JSON encodes as the bare value.
type StateValue struct {
	Num  *float64
	Str  *string
	Bool *bool
}

// NumState builds a numeric state value.
func NumState(v float64) StateValue { return StateValue{Num: &v} }

// StrState builds a string state value.
func StrState(v string) StateValue { return StateValue{Str: &v} }

// BoolState builds a boolean state value.
func BoolState(v bool) StateValue { return StateValue{Bool: &v} }

// IsSet reports whether any alternative is set.
func (v StateValue) IsSet() bool { return v.Num != nil || v.Str != nil || v.Bool != nil }

// Float returns the numeric value and whether the value is numeric.
func (v StateValue) Float() (float64, bool) {
	if v.Num == nil {
		return 0, false
	}
	return *v.Num, true
}

// BoolVal returns the boolean value and whether the value is boolean.
func (v StateValue) BoolVal() (bool, bool) {
	if v.Bool == nil {
		return false, false
	}
	return *v.Bool, true
}

// StringVal returns the string value and whether the value is a string.
func (v StateValue) StringVal() (string, bool) {
	if v.Str == nil {
		return "", false
	}
	return *v.Str, true
}

// Display renders the value for UI/audit text.
func (v StateValue) Display() string {
	switch {
	case v.Bool != nil:
		if *v.Bool {
			return "true"
		}
		return "false"
	case v.Num != nil:
		return strconv.FormatFloat(*v.Num, 'g', -1, 64)
	case v.Str != nil:
		return *v.Str
	default:
		return ""
	}
}

// MarshalJSON encodes the set alternative as a bare JSON value.
func (v StateValue) MarshalJSON() ([]byte, error) {
	switch {
	case v.Bool != nil:
		return json.Marshal(*v.Bool)
	case v.Num != nil:
		return json.Marshal(*v.Num)
	case v.Str != nil:
		return json.Marshal(*v.Str)
	default:
		return []byte("null"), nil
	}
}

// UnmarshalJSON decodes a bare JSON bool/number/string.
func (v *StateValue) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		*v = StateValue{}
		return nil
	}
	switch data[0] {
	case '"':
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*v = StrState(s)
		return nil
	case 't', 'f':
		var b bool
		if err := json.Unmarshal(data, &b); err != nil {
			return err
		}
		*v = BoolState(b)
		return nil
	default:
		var f float64
		if err := json.Unmarshal(data, &f); err != nil {
			return err
		}
		*v = NumState(f)
		return nil
	}
}

// State property kinds (advertised schema vocabulary).
const (
	StateKindNumber = "number"
	StateKindString = "string"
	StateKindBool   = "bool"
)

// StateProperty advertises one state property a device exposes.
type StateProperty struct {
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Unit        string   `json:"unit,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Writable    bool     `json:"writable"`
	Description string   `json:"description,omitempty"`
}

// CopyState deep-copies a state map.
func CopyState(in map[string]StateValue) map[string]StateValue {
	if in == nil {
		return nil
	}
	out := make(map[string]StateValue, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// ValidateState checks values against an advertised schema (empty schema
// allows any well-formed values). Returns "" when valid.
func ValidateState(schema []StateProperty, state map[string]StateValue) string {
	byName := make(map[string]StateProperty, len(schema))
	for _, p := range schema {
		byName[p.Name] = p
	}
	keys := make([]string, 0, len(state))
	for k := range state {
		keys = append(keys, k)
	}
	// deterministic order for stable errors
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	for _, k := range keys {
		v := state[k]
		if !v.IsSet() {
			return fmt.Sprintf("state %q has no value", k)
		}
		if len(schema) == 0 {
			continue
		}
		prop, ok := byName[k]
		if !ok {
			return fmt.Sprintf("unknown state property %q", k)
		}
		switch prop.Kind {
		case StateKindBool:
			if _, ok := v.BoolVal(); !ok {
				return fmt.Sprintf("state %q must be bool", k)
			}
		case StateKindNumber:
			f, ok := v.Float()
			if !ok {
				return fmt.Sprintf("state %q must be a number", k)
			}
			if prop.Min != nil && f < *prop.Min {
				return fmt.Sprintf("state %q below min %v", k, *prop.Min)
			}
			if prop.Max != nil && f > *prop.Max {
				return fmt.Sprintf("state %q above max %v", k, *prop.Max)
			}
		case StateKindString:
			s, ok := v.StringVal()
			if !ok {
				return fmt.Sprintf("state %q must be a string", k)
			}
			if len(prop.Enum) > 0 {
				found := false
				for _, e := range prop.Enum {
					if e == s {
						found = true
						break
					}
				}
				if !found {
					return fmt.Sprintf("state %q=%q not in enum %v", k, s, prop.Enum)
				}
			}
		default:
			return fmt.Sprintf("state %q has unknown kind %q", k, prop.Kind)
		}
	}
	return ""
}
