package imu

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// BMI270 accelerometer sensitivity (LSB per g). Bosch BMI270 datasheet:
// 16384 LSB/g at ±2g, halving at each larger full-scale range:
//
//	range  sensitivity (LSB/g)
//	±2 g   16384
//	±4 g   8192
//	±8 g   4096
//	±16 g  2048
//
// i.e. sensitivity = 32768 / range_g (range_g = full-scale in g: 2/4/8/16).
const BMI270LSBPerGAt2G = 16384.0

// BMI270 accelerometer full-scale ranges in g supported by the chip.
var BMI270AccelRangesG = []float64{2, 4, 8, 16}

// AccelFormat selects how a raw BLE payload is interpreted.
type AccelFormat string

const (
	// FormatAuto sniffs the payload: JSON object, BMI270 verbose log line,
	// "S," compact frame, CSV triple, or raw binary. Raw binary of length
	// >= 12 is treated as accel(6B)+gyro(6B) int16; length 6 as accel-only.
	FormatAuto AccelFormat = "auto"

	// FormatBMI270Int16 is 6 bytes: ax,ay,az as little-endian int16 raw
	// BMI270 register output, scaled by LSBPerG to g.
	FormatBMI270Int16 AccelFormat = "bmi270-int16"

	// FormatAccelGyroInt16 is 12 bytes: accel XYZ int16 LE followed by gyro
	// XYZ int16 LE (Bosch accel+gyro combined frame). Gyro bytes are
	// ignored; accel is scaled by LSBPerG.
	FormatAccelGyroInt16 AccelFormat = "accel-gyro-int16"

	// FormatFloat32Ms2 is 12 bytes: ax,ay,az as little-endian float32 in
	// m/s^2, converted to g. (Explicit only; auto-detection cannot
	// distinguish it from accel+gyro int16.)
	FormatFloat32Ms2 AccelFormat = "float32-ms2"

	// FormatFloat32G is 12 bytes: ax,ay,az as little-endian float32 in g.
	FormatFloat32G AccelFormat = "float32-g"

	// FormatJSON expects a JSON object; see ParseAccelPayload docs.
	FormatJSON AccelFormat = "json"

	// FormatCSV expects "x,y,z" with acceleration in g.
	FormatCSV AccelFormat = "csv"

	// FormatSFrame expects a compact "S," frame:
	//   S,seq,t_ms,ax,ay,az,gx,gy,gz,temp   (accel in g)
	// as emitted by BMI270 streaming firmware; gyro/temp are ignored.
	FormatSFrame AccelFormat = "s-frame"

	// FormatVerbose expects a BMI270 verbose log line:
	//   ACC x= +0.94 y= -0.34 z= +0.04 g ...
	FormatVerbose AccelFormat = "verbose"
)

// ParseOptions configures payload parsing.
type ParseOptions struct {
	Format  AccelFormat
	RangeG  float64 // BMI270 full-scale range in g (2/4/8/16); default 4
	LSBPerG float64 // raw sensitivity override; if >0 it wins over RangeG
	Units   string  // for float/JSON/CSV inputs: "g" (default) or "m/s2"
}

// SensitivityLsbPerG returns raw counts per g implied by the options.
func (o ParseOptions) SensitivityLsbPerG() float64 {
	if o.LSBPerG > 0 {
		return o.LSBPerG
	}
	rangeG := o.RangeG
	if rangeG <= 0 {
		rangeG = 4
	}
	switch rangeG {
	case 2:
		return 16384
	case 4:
		return 8192
	case 8:
		return 4096
	case 16:
		return 2048
	}
	// General scaling: sensitivity halves as full-scale range doubles.
	return BMI270LSBPerGAt2G * 2 / rangeG
}

func (o ParseOptions) units() string {
	u := strings.ToLower(strings.TrimSpace(o.Units))
	switch u {
	case "m/s2", "m/s^2", "m/s²", "ms2", "mps2", "si":
		return "m/s2"
	default:
		return "g"
	}
}

// AccelFrame is a parsed accelerometer reading.
type AccelFrame struct {
	AccelG        Vector3
	Seq           uint32
	SensorTimeMs  uint64
	SensorTimeSet bool
}

// ErrShortPayload is returned when a binary payload is too short.
var ErrShortPayload = errors.New("imu: payload too short")

// ParseAccelPayload extracts a 3-axis acceleration vector in g from one BLE
// notification payload.
//
// Accepted payloads (FormatAuto unless ParseOptions.Format says otherwise):
//
//   - Raw BMI270 int16 little-endian XYZ accel (6 bytes; length >=12 uses
//     first 6 bytes of an accel+gyro frame; scaled by ParseOptions.LSBPerG()).
//   - JSON object, acceleration in g by default ("units":"m/s2" to convert):
//     {"x":0.01,"y":-0.02,"z":0.99}
//     {"accel":{"x":..,"y":..,"z":..}}
//     {"accelG":{"x":..,"y":..,"z":..}}
//     {"accelMs2":{"x":..,"y":..,"z":..}}   (m/s^2 converted to g)
//     {"a":[x,y,z]} / {"accel":[x,y,z]}
//   - "S," compact frame: S,seq,t_ms,ax,ay,az,gx,gy,gz,temp  (accel in g)
//   - BMI270 verbose line: ACC x= +0.94 y= -0.34 z= +0.04 g ...
//   - CSV triple: x,y,z   (g; "units" not applied; see ParseOptions.Units
//     for binary float formats; CSV m/s² can be requested with Units="m/s2")
func ParseAccelPayload(payload []byte, opts ParseOptions) (Vector3, error) {
	frame, err := ParseAccelFrame(payload, opts)
	if err != nil {
		return Vector3{}, err
	}
	return frame.AccelG, nil
}

// ParseAccelFrame is ParseAccelPayload but also returns seq/sensor-timestamp
// metadata when the payload carries it.
func ParseAccelFrame(payload []byte, opts ParseOptions) (AccelFrame, error) {
	if len(payload) == 0 {
		return AccelFrame{}, ErrShortPayload
	}

	format := opts.Format
	if format == "" {
		format = FormatAuto
	}

	if format == FormatAuto {
		format = sniffFormat(payload)
	}

	switch format {
	case FormatBMI270Int16:
		return parseBMI270Int16(payload, opts, 6)
	case FormatAccelGyroInt16:
		return parseBMI270Int16(payload, opts, 12)
	case FormatFloat32Ms2:
		return parseFloat32(payload, 1.0/StandardGravity)
	case FormatFloat32G:
		return parseFloat32(payload, 1.0)
	case FormatJSON:
		return parseJSONAccel(payload, opts)
	case FormatCSV:
		return parseCSVAccel(string(payload), opts)
	case FormatSFrame:
		return parseSFrame(string(payload))
	case FormatVerbose:
		return parseVerboseAccel(string(payload))
	default:
		return AccelFrame{}, fmt.Errorf("imu: unknown format %q", format)
	}
}

func sniffFormat(payload []byte) AccelFormat {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		return FormatBMI270Int16
	}
	switch trimmed[0] {
	case '{':
		return FormatJSON
	case 'S':
		if strings.HasPrefix(trimmed, "S,") {
			return FormatSFrame
		}
	case 'A':
		if strings.HasPrefix(trimmed, "ACC") {
			return FormatVerbose
		}
	}
	// "x= +0.94 y= ..." without ACC prefix? check for 'x=' pattern.
	if strings.Contains(trimmed, "x=") && strings.Contains(trimmed, "y=") && strings.Contains(trimmed, "z=") {
		return FormatVerbose
	}
	if isCSVTriple(trimmed) {
		return FormatCSV
	}
	// Binary fallback.
	if len(payload) >= 12 {
		return FormatAccelGyroInt16
	}
	return FormatBMI270Int16
}

func isCSVTriple(s string) bool {
	// Strip trailing newline / CR.
	line := strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
	parts := strings.Split(line, ",")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if _, err := strconv.ParseFloat(strings.TrimSpace(p), 64); err != nil {
			return false
		}
	}
	return true
}

func parseBMI270Int16(payload []byte, opts ParseOptions, need int) (AccelFrame, error) {
	if len(payload) < 6 {
		return AccelFrame{}, ErrShortPayload
	}
	if need == 12 && len(payload) < 12 {
		// Tolerate accel-only 6-byte frames when caller asked for
		// accel+gyro; accel is what we need.
		need = 6
	}
	_ = need
	lsbPerG := opts.SensitivityLsbPerG()
	rawX := int16(binary.LittleEndian.Uint16(payload[0:2]))
	rawY := int16(binary.LittleEndian.Uint16(payload[2:4]))
	rawZ := int16(binary.LittleEndian.Uint16(payload[4:6]))
	v := Vector3{
		X: float64(rawX) / lsbPerG,
		Y: float64(rawY) / lsbPerG,
		Z: float64(rawZ) / lsbPerG,
	}
	return AccelFrame{AccelG: v}, nil
}

func parseFloat32(payload []byte, scaleToG float64) (AccelFrame, error) {
	if len(payload) < 12 {
		return AccelFrame{}, ErrShortPayload
	}
	fx := math.Float32frombits(binary.LittleEndian.Uint32(payload[0:4]))
	fy := math.Float32frombits(binary.LittleEndian.Uint32(payload[4:8]))
	fz := math.Float32frombits(binary.LittleEndian.Uint32(payload[8:12]))
	v := Vector3{
		X: float64(fx) * scaleToG,
		Y: float64(fy) * scaleToG,
		Z: float64(fz) * scaleToG,
	}
	return AccelFrame{AccelG: v}, nil
}

// jsonVector accepts {"x":..,"y":..,"z":..} or [x,y,z].
type jsonVector struct {
	X *float64 `json:"x"`
	Y *float64 `json:"y"`
	Z *float64 `json:"z"`
}

func (jv jsonVector) toVector() (Vector3, bool) {
	if jv.X == nil || jv.Y == nil || jv.Z == nil {
		return Vector3{}, false
	}
	return Vector3{X: *jv.X, Y: *jv.Y, Z: *jv.Z}, true
}

func parseJSONAccel(payload []byte, opts ParseOptions) (AccelFrame, error) {
	// First try array-form vectors.
	var asArray map[string]json.RawMessage
	if err := json.Unmarshal(payload, &asArray); err != nil {
		return AccelFrame{}, fmt.Errorf("imu: invalid JSON accelerometer payload: %w", err)
	}

	unitScale := 1.0
	if opts.units() == "m/s2" {
		unitScale = 1.0 / StandardGravity
	}
	if u, ok := asArray["units"]; ok {
		var us string
		if json.Unmarshal(u, &us) == nil {
			switch strings.ToLower(strings.TrimSpace(us)) {
			case "m/s2", "m/s^2", "m/s²", "mps2", "si":
				unitScale = 1.0 / StandardGravity
			case "g":
				unitScale = 1.0
			}
		}
	}

	vectorFromRaw := func(raw json.RawMessage, scale float64) (Vector3, bool, error) {
		// Object form.
		var jv jsonVector
		if err := json.Unmarshal(raw, &jv); err == nil {
			if v, ok := jv.toVector(); ok {
				return v.Scale(scale), true, nil
			}
		}
		// Array form.
		var arr []float64
		if err := json.Unmarshal(raw, &arr); err == nil && len(arr) >= 3 {
			return Vector3{X: arr[0], Y: arr[1], Z: arr[2]}.Scale(scale), true, nil
		}
		return Vector3{}, false, nil
	}

	// accelG is explicitly in g regardless of a units hint.
	if raw, ok := asArray["accelG"]; ok {
		if v, ok, _ := vectorFromRaw(raw, 1.0); ok {
			return AccelFrame{AccelG: v}, nil
		}
	}
	// accelMs2 is explicitly in m/s² regardless of a units hint.
	if raw, ok := asArray["accelMs2"]; ok {
		if v, ok, _ := vectorFromRaw(raw, 1.0/StandardGravity); ok {
			return AccelFrame{AccelG: v}, nil
		}
	}
	// Generic keys honour the units hint (default g).
	for _, key := range []string{"accel", "a", "acc", "acceleration"} {
		if raw, ok := asArray[key]; ok {
			if v, ok, _ := vectorFromRaw(raw, unitScale); ok {
				return AccelFrame{AccelG: v}, nil
			}
		}
	}
	// Bare top-level x/y/z.
	if v, ok, _ := vectorFromRaw(json.RawMessage(payload), unitScale); ok {
		return AccelFrame{AccelG: v}, nil
	}

	return AccelFrame{}, errors.New("imu: JSON payload has no acceleration vector (want x/y/z, accel, accelG, accelMs2, or a)")
}

func parseCSVAccel(s string, opts ParseOptions) (AccelFrame, error) {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(s), "\n", 2)[0])
	line = strings.TrimSuffix(line, "\r")
	parts := strings.Split(line, ",")
	if len(parts) < 3 {
		return AccelFrame{}, fmt.Errorf("imu: CSV accelerometer payload %q: want x,y,z", s)
	}
	nums := make([]float64, 3)
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil {
			// Possibly a header line; try next line.
			rest := strings.TrimSpace(strings.Join(strings.SplitN(strings.TrimSpace(s), "\n", 2)[1:], "\n"))
			if rest != "" {
				return parseCSVAccel(rest, opts)
			}
			return AccelFrame{}, fmt.Errorf("imu: CSV accelerometer payload %q: %w", s, err)
		}
		nums[i] = v
	}
	v := Vector3{X: nums[0], Y: nums[1], Z: nums[2]}
	if opts.units() == "m/s2" {
		v = v.Scale(1.0 / StandardGravity)
	}
	return AccelFrame{AccelG: v}, nil
}

// parseSFrame parses: S,seq,t_ms,ax,ay,az,gx,gy,gz,temp   (accel in g)
func parseSFrame(s string) (AccelFrame, error) {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(s), "\n", 2)[0])
	line = strings.TrimPrefix(line, "S,")
	parts := strings.Split(line, ",")
	if len(parts) < 5 {
		return AccelFrame{}, fmt.Errorf("imu: malformed S, frame %q (want S,seq,t_ms,ax,ay,az,...)", s)
	}
	seq, _ := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 32)
	sensorT, _ := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64)
	ax, err := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	if err != nil {
		return AccelFrame{}, fmt.Errorf("imu: S, frame ax: %w", err)
	}
	ay, err := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
	if err != nil {
		return AccelFrame{}, fmt.Errorf("imu: S, frame ay: %w", err)
	}
	az, err := strconv.ParseFloat(strings.TrimSpace(parts[4]), 64)
	if err != nil {
		return AccelFrame{}, fmt.Errorf("imu: S, frame az: %w", err)
	}
	return AccelFrame{
		AccelG:        Vector3{X: ax, Y: ay, Z: az},
		Seq:           uint32(seq),
		SensorTimeMs:  sensorT,
		SensorTimeSet: true,
	}, nil
}

// parseVerboseAccel parses BMI270 verbose lines:
//
//	ACC x= +0.94 y= -0.34 z= +0.04 g  GYR ... T= 27.8 C
func parseVerboseAccel(s string) (AccelFrame, error) {
	// Find the ACC segment; scan for x= y= z= keys. Restrict scanning to the
	// accelerometer portion so a following "GYR x=... y=... z=..." (gyroscope)
	// segment in a combined log line can't overwrite accel components.
	segment := s
	if idx := strings.Index(segment, "ACC"); idx >= 0 {
		segment = segment[idx+len("ACC"):]
	}
	if end := strings.Index(segment, "GYR"); end >= 0 {
		segment = segment[:end]
	}
	fields := strings.Fields(segment)
	var vals [3]float64
	var found [3]bool
	keys := map[string]int{"x=": 0, "y=": 1, "z=": 2}
	for i, f := range fields {
		if idx, ok := keys[f]; ok && i+1 < len(fields) {
			v, err := strconv.ParseFloat(strings.TrimSpace(fields[i+1]), 64)
			if err == nil {
				vals[idx] = v
				found[idx] = true
			}
		}
		// Also handle "x=+0.94" (no space).
		for key, idx := range keys {
			if strings.HasPrefix(f, key) {
				numStr := strings.TrimPrefix(f, key)
				if numStr == "" {
					continue
				}
				v, err := strconv.ParseFloat(numStr, 64)
				if err == nil {
					vals[idx] = v
					found[idx] = true
				}
			}
		}
	}
	if !found[0] || !found[1] || !found[2] {
		return AccelFrame{}, fmt.Errorf("imu: verbose accelerometer line %q: missing x/y/z", s)
	}
	return AccelFrame{AccelG: Vector3{X: vals[0], Y: vals[1], Z: vals[2]}}, nil
}
