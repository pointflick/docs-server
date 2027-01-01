package imu

import (
	"math"
	"testing"
)

func TestParseSixDOFPayloadFull(t *testing.T) {
	payload := []byte(`{
		"seq": 42,
		"t": 123456,
		"acc": [0.01, -0.02, 0.99],
		"gyro": [1.5, -2.5, 3.5],
		"gravity": [0, 0, 1.0001],
		"quat": [1, 0, 0, 0],
		"temp": 27.8
	}`)

	got, err := ParseSixDOFPayload(payload, ParseOptions{Format: FormatSixDOF})
	if err != nil {
		t.Fatalf("ParseSixDOFPayload: %v", err)
	}
	if got.Seq != 42 || got.SensorTimeMs != 123456 || !got.SensorTimeSet {
		t.Fatalf("metadata %+v", got)
	}
	if math.Abs(got.AccelG.X-0.01) > 1e-9 || math.Abs(got.AccelG.Y+0.02) > 1e-9 || math.Abs(got.AccelG.Z-0.99) > 1e-9 {
		t.Fatalf("accel %+v", got.AccelG)
	}
	if got.GyroDps.X != 1.5 || got.GyroDps.Y != -2.5 || got.GyroDps.Z != 3.5 {
		t.Fatalf("gyro %+v", got.GyroDps)
	}
	if got.Gravity == nil || math.Abs(got.Gravity.Z-1) > 1e-9 {
		t.Fatalf("gravity %+v", got.Gravity)
	}
	if got.Orientation == nil || got.Orientation.W != 1 {
		t.Fatalf("orientation %+v", got.Orientation)
	}
	if got.TemperatureC == nil || math.Abs(*got.TemperatureC-27.8) > 1e-9 {
		t.Fatalf("temp %+v", got.TemperatureC)
	}
}

func TestParseSixDOFPayloadAccelerationOnly(t *testing.T) {
	got, err := ParseSixDOFPayload([]byte(`{"acc":[0,0,0]}`), ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.AccelG != (Vector3{}) { // zero acceleration (free fall) is valid
		t.Fatalf("accel %+v", got.AccelG)
	}
	if got.Gravity != nil || got.Orientation != nil || got.TemperatureC != nil {
		t.Fatalf("optional fields not omitted: %+v", got)
	}
}

func TestParseSixDOFPayloadBareAccelerationAndAliases(t *testing.T) {
	got, err := ParseSixDOFPayload([]byte(`{"x":0.1,"y":0.2,"z":0.3}`), ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.AccelG.X-0.1) > 1e-9 || math.Abs(got.AccelG.Y-0.2) > 1e-9 || math.Abs(got.AccelG.Z-0.3) > 1e-9 {
		t.Fatalf("bare accel %+v", got.AccelG)
	}

	got, err = ParseSixDOFPayload([]byte(`{"accelG":[1,2,3],"gyroDps":[4,5,6],"orientation":{"w":1,"x":0,"y":0,"z":0}}`), ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.AccelG != (Vector3{X: 1, Y: 2, Z: 3}) {
		t.Fatalf("accel alias %+v", got.AccelG)
	}
	if got.GyroDps != (Vector3{X: 4, Y: 5, Z: 6}) {
		t.Fatalf("gyro alias %+v", got.GyroDps)
	}
	if got.Orientation == nil || got.Orientation.W != 1 {
		t.Fatalf("orientation alias %+v", got.Orientation)
	}
}

func TestParseSixDOFPayloadRejectsMissingOrBad(t *testing.T) {
	for _, in := range []string{``, `{}`, `{"foo":1}`, `{not-json`, `{"acc":[1,2]}`, `{"acc":[1,2,"x"]}`} {
		if _, err := ParseSixDOFPayload([]byte(in), ParseOptions{}); err == nil {
			t.Fatalf("expected error for %q", in)
		}
	}
	if _, err := ParseSixDOFPayload(nil, ParseOptions{}); err == nil {
		t.Fatal("expected nil error")
	}
}

func TestParseSixDOFPayloadNormalisesOrientationAndOmitsInvalidOptional(t *testing.T) {
	got, err := ParseSixDOFPayload([]byte(`{"acc":[0,0,1],"quat":[2,0,0,0]}`), ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Orientation == nil || math.Abs(got.Orientation.W-1) > 1e-9 {
		t.Fatalf("not normalised %+v", got.Orientation)
	}

	got, err = ParseSixDOFPayload([]byte(`{"acc":[0,0,1],"quat":[0,0,0,0]}`), ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Orientation != nil {
		t.Fatalf("invalid optional orientation retained %+v", got.Orientation)
	}
}
