package imu

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

func int16le(v int16) []byte {
	b := make([]byte, 2)
	binary.LittleEndian.PutUint16(b, uint16(v))
	return b
}

func accelInt16Frame(ax, ay, az int16) []byte {
	out := make([]byte, 6)
	binary.LittleEndian.PutUint16(out[0:2], uint16(ax))
	binary.LittleEndian.PutUint16(out[2:4], uint16(ay))
	binary.LittleEndian.PutUint16(out[4:6], uint16(az))
	return out
}

func TestParseBMI270Int16Scaling(t *testing.T) {
	lsbPerG := 8192.0 // range ±4g -> 8192 LSB/g

	tests := []struct {
		name      string
		raw       [3]int16
		opts      ParseOptions
		want      Vector3
		tolerance float64
	}{
		{"+1g on X at range4", [3]int16{8192, 0, 0}, ParseOptions{Format: FormatBMI270Int16, RangeG: 4}, Vector3{X: 1}, 1e-9},
		{"-1g on Z at range4", [3]int16{0, 0, -8192}, ParseOptions{Format: FormatBMI270Int16, RangeG: 4}, Vector3{Z: -1}, 1e-9},
		{"+1g on Y at range2", [3]int16{0, 16384, 0}, ParseOptions{Format: FormatBMI270Int16, RangeG: 2}, Vector3{Y: 1}, 1e-9},
		{"full scale at range16", [3]int16{2048, 0, 0}, ParseOptions{Format: FormatBMI270Int16, RangeG: 16}, Vector3{X: 1}, 1e-9},
		{"LSBPerG override", [3]int16{8192, 0, 0}, ParseOptions{Format: FormatBMI270Int16, LSBPerG: lsbPerG}, Vector3{X: 1}, 1e-9},
		{"negative saturation at range2", [3]int16{-32768, 0, 0}, ParseOptions{Format: FormatBMI270Int16, RangeG: 2}, Vector3{X: -2}, 1e-9},
		{"auto sniff raw", [3]int16{8192, 0, 0}, ParseOptions{RangeG: 4}, Vector3{X: 1}, 1e-9},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			payload := accelInt16Frame(tc.raw[0], tc.raw[1], tc.raw[2])
			got, err := ParseAccelPayload(payload, tc.opts)
			if err != nil {
				t.Fatalf("ParseAccelPayload error: %v", err)
			}
			if math.Abs(got.X-tc.want.X) > tc.tolerance ||
				math.Abs(got.Y-tc.want.Y) > tc.tolerance ||
				math.Abs(got.Z-tc.want.Z) > tc.tolerance {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}
}

func TestParseBMI270Int16ShortPayload(t *testing.T) {
	if _, err := ParseAccelPayload([]byte{1, 2, 3}, ParseOptions{Format: FormatBMI270Int16}); err == nil {
		t.Fatal("expected error for short payload")
	}
	if _, err := ParseAccelPayload(nil, ParseOptions{}); err == nil {
		t.Fatal("expected error for empty payload")
	}
}

func TestParseAccelGyroInt16(t *testing.T) {
	// accel + gyro combined 12-byte frame; accel first, scaled; gyro ignored.
	payload := accelInt16Frame(8192, 0, 0)
	payload = append(payload, accelInt16Frame(1234, -1234, 999)...) // pretend gyro
	got, err := ParseAccelPayload(payload, ParseOptions{Format: FormatAccelGyroInt16, RangeG: 4})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if math.Abs(got.X-1) > 1e-9 || got.Y != 0 || got.Z != 0 {
		t.Fatalf("got %+v want X=1", got)
	}
}

func TestParseFloat32(t *testing.T) {
	makeF32 := func(vals ...float32) []byte {
		out := make([]byte, 4*len(vals))
		for i, v := range vals {
			binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(v))
		}
		return out
	}

	// m/s² -> g conversion.
	payload := makeF32(StandardGravity, 0, StandardGravity)
	got, err := ParseAccelPayload(payload, ParseOptions{Format: FormatFloat32Ms2})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.X-1) > 1e-6 || math.Abs(got.Z-1) > 1e-6 {
		t.Fatalf("float32 m/s² got %+v", got)
	}

	got, err = ParseAccelPayload(makeF32(1, 0, 1), ParseOptions{Format: FormatFloat32G})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.X-1) > 1e-6 || math.Abs(got.Z-1) > 1e-6 {
		t.Fatalf("float32 g got %+v", got)
	}

	if _, err := ParseAccelPayload(makeF32(1, 2), ParseOptions{Format: FormatFloat32G}); err == nil {
		t.Fatal("expected short payload error")
	}
}

func TestParseJSONAccelerometer(t *testing.T) {
	tests := []struct {
		name string
		in   string
		opts ParseOptions
		want Vector3
	}{
		{"bare xyz", `{"x":0.1,"y":-0.2,"z":0.98}`, ParseOptions{}, Vector3{X: 0.1, Y: -0.2, Z: 0.98}},
		{"accel object", `{"accel":{"x":0,"y":0,"z":1}}`, ParseOptions{}, Vector3{Z: 1}},
		{"accelG object", `{"accelG":{"x":0,"y":0,"z":1},"units":"m/s2"}`, ParseOptions{Units: "m/s2"}, Vector3{Z: 1}},
		{"accelMs2 object", `{"accelMs2":{"x":0,"y":0,"z":9.80665}}`, ParseOptions{}, Vector3{Z: 1}},
		{"a array", `{"a":[1,2,3]}`, ParseOptions{}, Vector3{X: 1, Y: 2, Z: 3}},
		{"accel array", `{"accel":[1,0,0]}`, ParseOptions{}, Vector3{X: 1}},
		{"units m/s2", `{"x":0,"y":0,"z":9.80665,"units":"m/s2"}`, ParseOptions{}, Vector3{Z: 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseAccelPayload([]byte(tc.in), tc.opts)
			if err != nil {
				t.Fatalf("error: %v", err)
			}
			if math.Abs(got.X-tc.want.X) > 1e-6 || math.Abs(got.Y-tc.want.Y) > 1e-6 || math.Abs(got.Z-tc.want.Z) > 1e-6 {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}

	if _, err := ParseAccelPayload([]byte(`{"foo":1}`), ParseOptions{Format: FormatJSON}); err == nil {
		t.Fatal("expected error for JSON without acceleration")
	}
	if _, err := ParseAccelPayload([]byte(`{not json`), ParseOptions{Format: FormatJSON}); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestParseCSVAccelerometer(t *testing.T) {
	got, err := ParseAccelPayload([]byte("0.1, -0.2, 0.98"), ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.X-0.1) > 1e-9 || math.Abs(got.Y+0.2) > 1e-9 || math.Abs(got.Z-0.98) > 1e-9 {
		t.Fatalf("got %+v", got)
	}

	got, err = ParseAccelPayload([]byte("x,y,z\n1,2,3"), ParseOptions{Format: FormatCSV})
	if err != nil {
		t.Fatalf("header line: %v", err)
	}
	if got != (Vector3{X: 1, Y: 2, Z: 3}) {
		t.Fatalf("with header got %+v", got)
	}

	got, err = ParseAccelPayload([]byte("0,0,9.80665"), ParseOptions{Format: FormatCSV, Units: "m/s2"})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.Z-1) > 1e-6 {
		t.Fatalf("m/s2 units got %+v", got)
	}
}

func TestParseSFrame(t *testing.T) {
	// S,seq,t_ms,ax,ay,az,gx,gy,gz,temp   (accel in g)
	line := "S,123,45678,0.943,-0.345,0.045,-50.78,-25.94,-25.21,27.8"
	got, err := ParseAccelFrame([]byte(line), ParseOptions{})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if got.Seq != 123 {
		t.Fatalf("seq %d", got.Seq)
	}
	if !got.SensorTimeSet || got.SensorTimeMs != 45678 {
		t.Fatalf("sensor time %+v", got)
	}
	if math.Abs(got.AccelG.X-0.943) > 1e-9 || math.Abs(got.AccelG.Y+0.345) > 1e-9 || math.Abs(got.AccelG.Z-0.045) > 1e-9 {
		t.Fatalf("accel %+v", got.AccelG)
	}

	// Real line from sibling BMI270 project example.logs-style stream.
	line2 := "S,1,44352,0.943,-0.345,0.045,3.54,-6.29,7.45,27.8"
	if _, err := ParseAccelPayload([]byte(line2), ParseOptions{}); err != nil {
		t.Fatalf("realistic S, frame: %v", err)
	}
}

func TestParseVerboseBMI270LogLine(t *testing.T) {
	line := "[44352 ms] ACC x= +0.943 y= -0.345 z= +0.045 g  GYR x=   +3.54 y=   -6.29 z=   +7.45 dps  T= 27.8 C"
	got, err := ParseAccelPayload([]byte(line), ParseOptions{})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if math.Abs(got.X-0.943) > 1e-9 || math.Abs(got.Y+0.345) > 1e-9 || math.Abs(got.Z-0.045) > 1e-9 {
		t.Fatalf("got %+v", got)
	}
}

func TestSampleAccelerationUnitsAndRoundTrip(t *testing.T) {
	v := Vector3{X: 1, Y: 2, Z: 3}
	s := NewAccelSample("dev", "test", 7, v, 1234)
	if s.Type != SampleTypeAccel {
		t.Fatalf("type %q", s.Type)
	}
	if math.Abs(s.MagnitudeG-v.Norm()) > 1e-12 {
		t.Fatalf("magnitude %v want %v", s.MagnitudeG, v.Norm())
	}
	if math.Abs(s.AccelMs2.X-StandardGravity) > 1e-9 {
		t.Fatalf("m/s2 conversion %+v", s.AccelMs2)
	}
	if s.Spatial != nil {
		t.Fatal("Spatial must be nil today")
	}

	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, hasSpatial := decoded["spatial"]; hasSpatial {
		t.Fatal("spatial should be omitted when nil")
	}
	for _, key := range []string{"accelG", "accelMs2", "magnitudeG", "magnitudeMs2", "timestampMs", "seq", "deviceId", "source", "type"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing JSON key %q in %s", key, b)
		}
	}
}

func TestInt16Helper(t *testing.T) {
	b := int16le(-1234)
	if int16(binary.LittleEndian.Uint16(b)) != -1234 {
		t.Fatal("int16le helper broken")
	}
}
