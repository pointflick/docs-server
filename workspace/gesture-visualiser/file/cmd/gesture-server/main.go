// gesture-server: BMI270 accelerometer BLE -> WebSocket -> 3D web visualiser.
//
// Default (no -source/-ble-* flags): -ble-bmi270 live mode on :8080, so
// double-clicking the exe just works with the ring. Pass -source=sample
// (or -ble-bmi270=false) for the synthetic demo source. See README.md and
// docs/PROTOCOL.md.
package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	webfiles "gesture-visualiser"
	"gesture-visualiser/internal/imu"
	"gesture-visualiser/internal/mlsvc"
	"gesture-visualiser/internal/server"
	"gesture-visualiser/internal/source"
)

// Built-in BMI270 BLE contract used by test BMI270 `ble_6dof.c`.
const (
	BMI270BLEName           = "BMI270" // firmware advertises BMI270-6DOF; match substring
	BMI270BLEServiceUUID    = "FFE0"
	BMI270BLECharacteristic = "FFE1"
	BMI270BLEFormat         = imu.FormatSixDOF
	BMI270BLEAccelRangeG    = 4.0
)

func main() {
	// Print fatal startup/runtime errors instead of closing a Windows console
	// silently. `run-server.cmd` pauses on non-zero exits for double-click runs.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("PANIC: %v\n%s", r, debug.Stack())
			os.Exit(2)
		}
	}()

	var (
		addr           = flag.String("addr", ":8080", "listen address (host:port)")
		sourceKind     = flag.String("source", "sample", "data source: sample | ble")
		bleBMI270      = flag.Bool("ble-bmi270", false, "connect to test BMI270 BLE image: force source=ble, name=BMI270, service=FFE0, characteristic=FFE1, format=six-dof, range=4g; no MAC required when name/service match")
		sampleRateHz   = flag.Float64("sample-rate", 100, "sample rate in Hz (sample source; reported rate)")
		sampleScenario = flag.String("sample-scenario", source.ScenarioTour, "initial scenario for sample source; one of: "+strings.Join(source.ScenarioNames(), ", "))
		deviceID       = flag.String("device-id", "", "device id reported in samples")

		// BLE peripheral selection
		bleAddress        = flag.String("ble-address", "", "BLE peripheral MAC address (e.g. 11:22:33:AA:BB:CC); scan match if empty")
		bleName           = flag.String("ble-name", "", "BLE peripheral advertised name (case-insensitive substring); scan match if empty")
		bleService        = flag.String("ble-service", "", "BLE GATT service UUID carrying accelerometer notifications; empty = first service")
		bleCharacteristic = flag.String("ble-characteristic", "", "BLE GATT characteristic UUID for accelerometer notifications; empty = first characteristic")
		bleFormat         = flag.String("ble-format", string(imu.FormatAuto), "BLE payload format: auto | bmi270-int16 | accel-gyro-int16 | float32-ms2 | float32-g | json | csv | s-frame | verbose | six-dof")
		bleRangeG         = flag.Float64("ble-range", 4, "BMI270 accelerometer full-scale range in g: 2 | 4 | 8 | 16")
		bleLSBPerG        = flag.Float64("ble-lsb-per-g", 0, "raw BMI270 LSB-per-g sensitivity override for int16 frames; 0 = derive from -ble-range (16384 at ±2g, halving per doubling; i.e. 32768/range)")
		bleUnits          = flag.String("ble-units", "g", "units for float/JSON/CSV payloads: g | m/s2")
		bleScanTimeout    = flag.Duration("ble-scan-timeout", 30*time.Second, "BLE scan timeout")
		bleDeviceID       = flag.String("ble-device-id", "", "device id reported in samples; default peripheral address")

		// EXPERIMENTAL translation filtering; no BMI270 firmware changes.
		// Defaults are tuned for a steadier rendered velocity/grid; pass 0 to disable a stage.
		poseAccelerationNoise     = flag.Float64("ble-pose-acceleration-noise", 0.08, "residual acceleration noise floor in m/s²; 0=off")
		poseAccelerationSmoothing = flag.Float64("ble-pose-acceleration-smoothing", 8, "linear-acceleration low-pass rate in 1/s; 0=raw")
		poseVelocityNoise         = flag.Float64("ble-pose-velocity-noise", 0.02, "velocity noise floor in m/s; 0=off")
		poseVelocityDamping       = flag.Float64("ble-pose-damping", 1.2, "exponential velocity damping in 1/s; 0=off")
		poseMaxVelocity           = flag.Float64("ble-pose-max-velocity", 4, "velocity clamp in m/s; 0=off")
		poseRestAccel             = flag.Float64("ble-pose-rest-accel", 0.05, "stationary acceleration magnitude tolerance in g")
		poseRestLinear            = flag.Float64("ble-pose-rest-linear", 0.5, "stationary linear acceleration tolerance in m/s²")
		poseRestGyro              = flag.Float64("ble-pose-rest-gyro", 5, "stationary gyroscope tolerance in degrees/second")
		poseRestSamples           = flag.Int("ble-pose-rest-samples", 10, "consecutive stationary samples before ZUPT")
		poseCalibrationSecs       = flag.Float64("ble-pose-calibration-seconds", 5, "reset-button stationary calibration duration; default 5s")
		poseLeverArmMM            = flag.Float64("ble-pose-lever-arm-mm", 12.5, "BMI270 chip offset from ring centre along body +X, mm; 0 = chip at centre (no lever-arm correction)")
		mlDataDir                 = flag.String("ml-data", "data", "embedded ML gesture dataset directory (gestures/, model.json)")
		poseZuptramp              = flag.Float64("ble-pose-zupt-ramp", 3, "ZUPT velocity ramp rate in 1/s once resting; 0=instant stop, higher=faster settle (also adjustable live via webapp slider)")

		// TLS (WSS)
		tlsCert = flag.String("tls-cert", "", "TLS certificate PEM file; enables WSS + HTTPS when set with -tls-key")
		tlsKey  = flag.String("tls-key", "", "TLS private key PEM file; enables WSS + HTTPS when set with -tls-cert")
	)
	flag.Parse()

	// Bare launch (no source/ble selection flags) defaults to the BMI270
	// BLE contract below, matching how the server is actually run
	// (-ble-bmi270 -addr :8080). Any explicit -source/-ble-* flag keeps
	// the previous exact semantics.
	provided := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { provided[f.Name] = true })
	if !provided["source"] && !provided["ble-bmi270"] && !provided["ble-name"] && !provided["ble-address"] &&
		!provided["ble-service"] && !provided["ble-characteristic"] && !provided["ble-format"] {
		*bleBMI270 = true
	}

	if *bleBMI270 {
		*sourceKind = "ble"
		if *bleAddress == "" {
			*bleName = BMI270BLEName
		}
		*bleService = BMI270BLEServiceUUID
		*bleCharacteristic = BMI270BLECharacteristic
		*bleFormat = string(BMI270BLEFormat)
		*bleRangeG = BMI270BLEAccelRangeG
		*bleUnits = "g"
	}

	webRoot, err := fs.Sub(webfiles.FS, "web")
	if err != nil {
		fatalf("embedded web assets: %v", err)
	}

	var src source.Source
	var sampleSrc *source.SampleSource

	switch strings.ToLower(strings.TrimSpace(*sourceKind)) {
	case "sample", "synthetic", "demo":
		sampleDev := *deviceID
		if sampleDev == "" {
			sampleDev = "sample-bmi270"
		}
		sampleSrc = source.NewSampleSource(*sampleRateHz, *sampleScenario, sampleDev)
		src = sampleSrc
	case "ble", "bluetooth":
		bleDev := *bleDeviceID
		if bleDev == "" {
			bleDev = *deviceID
		}
		bleSource := source.NewBLESource(source.BLEConfig{
			Address:            *bleAddress,
			Name:               *bleName,
			ServiceUUID:        *bleService,
			CharacteristicUUID: *bleCharacteristic,
			Format:             imu.AccelFormat(*bleFormat),
			RangeG:             *bleRangeG,
			LSBPerG:            *bleLSBPerG,
			Units:              *bleUnits,
			ScanTimeout:        *bleScanTimeout,
			DeviceID:           bleDev,
		})
		if *bleBMI270 {
			// EXPERIMENTAL pure-Go acceleration integration. Reset via
			// POST /api/pose/reset. Drift + calibration errors are expected.
			poseCfg := source.DefaultDeadReckoningConfig()
			poseCfg.AccelerationNoiseFloorMs2 = *poseAccelerationNoise
			poseCfg.AccelerationSmoothingPerS = *poseAccelerationSmoothing
			poseCfg.VelocityNoiseFloorMps = *poseVelocityNoise
			poseCfg.VelocityDampingPerS = *poseVelocityDamping
			poseCfg.MaxVelocityMps = *poseMaxVelocity
			poseCfg.RestAccelerationToleranceG = *poseRestAccel
			poseCfg.RestLinearAccelerationMs2 = *poseRestLinear
			poseCfg.RestGyroToleranceDps = *poseRestGyro
			poseCfg.RestConsecutiveSamples = *poseRestSamples
			poseCfg.LeverArmBody = imu.Vector3{X: *poseLeverArmMM / 1000}
			poseCfg.ZUPTRampPerS = *poseZuptramp
			poseCfg.CalibrationDurationMS = 5000
			if *poseCalibrationSecs > 0 {
				poseCfg.CalibrationDurationMS = uint64(*poseCalibrationSecs * 1000)
			}
			src = source.NewDeadReckoningSourceWithConfig(bleSource, poseCfg)
		} else {
			src = bleSource
		}
	default:
		fatalf("unknown -source %q (want sample|ble)", *sourceKind)
	}

	mlDataDirResolved := resolveMLDataDir(*mlDataDir)
	log.Printf("ml data dir: %s", mlDataDirResolved)
	mlService := mlsvc.New(mlDataDirResolved)

	srv := server.New(src, webRoot, server.Options{
		SampleSource: sampleSrc,
		SampleRateHz: *sampleRateHz,
		SourceLabel:  src.Name(),
		ML:           mlService,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv.Start(ctx)

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	useTLS := *tlsCert != "" || *tlsKey != ""

	if useTLS && (*tlsCert == "" || *tlsKey == "") {
		fatalf("both -tls-cert and -tls-key are required for WSS")
	}

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		fatalf("server: %v", err)
	}

	scheme := "ws"
	if useTLS {
		scheme = "wss"
	}
	// Human-readable stream URL for the log line. The listener is bound;
	// Serve/ServeTLS starts in the next goroutine.
	host := *addr
	if strings.HasPrefix(host, ":") {
		host = "localhost" + host
	} else if strings.HasPrefix(host, "0.0.0.0:") {
		host = "localhost" + strings.TrimPrefix(host, "0.0.0.0")
	}
	log.Printf("gesture-visualiser listening on %s  source=%s  stream=%s://%s/ws", *addr, src.Name(), scheme, host)

	go func() {
		if useTLS {
			errCh <- httpServer.ServeTLS(listener, *tlsCert, *tlsKey)
		} else {
			errCh <- httpServer.Serve(listener)
		}
	}()

	select {
	case <-ctx.Done():
		log.Println("shutting down")
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			// Attempt graceful shutdown before exiting; `fatalf` prints the
			// exact bind/TLS/etc. error first.
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = httpServer.Shutdown(shutdownCtx)
			cancel()
			fatalf("server: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}

// resolveMLDataDir finds the ML dataset directory for the default
// relative "data" path: when the exe is double-clicked from bin\ the
// working directory is bin\, so cwd-relative "data" would wrongly create
// an empty store at bin\data (no gestures/model -> everything UNKNOWN).
// Prefer a cwd-relative data dir that actually contains gestures/;
// otherwise look beside the exe (../data for bin\, ./data at project
// root). Explicit non-default -ml-data values are respected as-is.
func resolveMLDataDir(p string) string {
	if p != "data" || filepath.IsAbs(p) {
		return p
	}
	hasGestures := func(dir string) bool {
		st, err := os.Stat(filepath.Join(dir, "gestures"))
		return err == nil && st.IsDir()
	}
	if hasGestures(p) {
		return p
	}
	exe, err := os.Executable()
	if err != nil {
		return p
	}
	exeDir := filepath.Dir(exe)
	for _, cand := range []string{filepath.Join(exeDir, "..", "data"), filepath.Join(exeDir, "data")} {
		if hasGestures(cand) {
			return filepath.Clean(cand)
		}
	}
	if filepath.Base(exeDir) == "bin" {
		return filepath.Join(exeDir, "..", "data")
	}
	return p
}

// fatalf reports startup/runtime errors with a clear prefix. On Windows,
// run-server.cmd keeps the console open when this exits non-zero.
func fatalf(format string, args ...any) {
	log.Printf("FATAL: "+format, args...)
	os.Exit(1)
}
