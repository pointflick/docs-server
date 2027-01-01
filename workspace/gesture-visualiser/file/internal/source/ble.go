package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tinygo.org/x/bluetooth"

	"gesture-visualiser/internal/imu"
)

// BLESourceName identifies Bluetooth LE accelerometer input.
const BLESourceName = "ble"

// BLEConfig configures BLESource.
type BLEConfig struct {
	// Peripheral selection: match any one. If all are empty, the first
	// advertising peripheral is connected.
	Address string // peripheral MAC address, e.g. 11:22:33:AA:BB:CC
	Name    string // advertised local name (case-insensitive substring match)

	// ServiceUUID / CharacteristicUUID select the GATT service/characteristic
	// carrying accelerometer notifications. ServiceUUID may also filter
	// advertisements. If CharacteristicUUID is empty, the first characteristic
	// of the (first) discovered service is used. If ServiceUUID is empty, all
	// services are searched.
	ServiceUUID        string
	CharacteristicUUID string

	// Payload interpretation (see imu.ParseAccelFrame).
	Format  imu.AccelFormat
	RangeG  float64 // BMI270 full-scale accelerometer range in g (2/4/8/16); default 4
	LSBPerG float64 // raw LSB-per-g override for int16 frames
	Units   string  // units for float/JSON/CSV payloads: "g" (default) or "m/s2"

	ScanTimeout time.Duration // default 30 s
	DeviceID    string        // reported device id; default: peripheral address

	ReconnectInterval time.Duration // retry disconnected peripheral; default 30 s
}

// BLESource receives accelerometer frames from a BMI270-equipped MCU over
// Bluetooth Low Energy notifications/indications.
//
// The peripheral must expose a characteristic that notifies one accelerometer
// frame per update. Accepted payloads are those documented for
// imu.ParseAccelFrame; the simplest contract is 6 bytes of little-endian
// int16 X/Y/Z accelerometer output straight from the BMI270 (accel registers
// or FIFO accel frames) with the accelerometer full-scale range set to match
// BLEConfig.RangeG; alternatively the peripheral may send scaled
// "S,seq,t_ms,ax,ay,az,gx,gy,gz,temp" text frames, JSON {"x","y","z"} in g,
// or CSV "x,y,z" in g.
type BLESource struct {
	cfg BLEConfig

	seq atomic.Uint32

	// ParseErrors counts payloads that failed to parse (for status).
	ParseErrors atomic.Uint64

	// LastError holds the most recent payload parse error message.
	LastError atomic.Value // string

	// Runtime BLE connection + sample status. `connected` is peripheral BLE
	// link, `sessionActive` means GATT notifications enabled, `scanning` means
	// rescanning for peripheral. `receivingSamples` derives from lastSampleUnixMS.
	connected        atomic.Bool
	sessionActive    atomic.Bool
	scanning         atomic.Bool
	lastSampleUnixMS atomic.Int64
	nextRetryUnixMS  atomic.Int64

	// Separate MCU BLE vs BMI270 I2C + sample stream status. Firmware emits
	// periodic `mcu_status` frames; last BLE disconnect reset + stale status can
	// remain for diagnosis but `Connected` in outer `mcu` reflects live BLE.
	firmwareStatus atomic.Value // FirmwareSensorStatus
	peripheralName atomic.Value // string
	peripheralAddr atomic.Value // string

	// Instant-connect: wakes the 30 s retry sleep and/or cancels the active
	// scan/session so Run immediately rescans + reconnects + resubscribes.
	reconnectMu   sync.Mutex
	reconnectWake chan struct{}
	cancelSession context.CancelFunc
}

// NewBLESource creates a BLESource.
func NewBLESource(cfg BLEConfig) *BLESource {
	if cfg.Format == "" {
		cfg.Format = imu.FormatAuto
	}
	if cfg.RangeG <= 0 {
		cfg.RangeG = 4
	}
	if cfg.ScanTimeout <= 0 {
		cfg.ScanTimeout = 30 * time.Second
	}
	return &BLESource{cfg: cfg, reconnectWake: make(chan struct{}, 1)}
}

func (b *BLESource) reconnectWakeChan() chan struct{} {
	b.reconnectMu.Lock()
	defer b.reconnectMu.Unlock()
	if b.reconnectWake == nil {
		b.reconnectWake = make(chan struct{}, 1)
	}
	return b.reconnectWake
}

func (b *BLESource) drainReconnectWake() {
	select {
	case <-b.reconnectWakeChan():
	default:
	}
}

func (b *BLESource) setSessionCancel(cancel context.CancelFunc) {
	b.reconnectMu.Lock()
	b.cancelSession = cancel
	b.reconnectMu.Unlock()
}

func (b *BLESource) clearSessionCancel(cancel context.CancelFunc) {
	b.reconnectMu.Lock()
	// context.WithCancel returns a comparable func value; only clear our own.
	if b.cancelSession != nil {
		b.cancelSession = nil
	}
	b.reconnectMu.Unlock()
}

// RequestReconnect asks the BLE loop to reconnect immediately instead of
// waiting for the current scan timeout / 30 s retry sleep. If a session is
// active (scanning, connecting, subscribing, streaming, or stalled), it is
// cancelled so Run rescans + reconnects + resubscribes now. Safe to call
// repeatedly; returns true when the request was accepted.
func (b *BLESource) RequestReconnect() bool {
	ch := b.reconnectWakeChan()
	select {
	case ch <- struct{}{}:
	default:
	}
	b.nextRetryUnixMS.Store(0)

	b.reconnectMu.Lock()
	cancel := b.cancelSession
	b.reconnectMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return true
}

// Name implements Source.
func (b *BLESource) Name() string { return BLESourceName }

// DeviceID implements Source.
func (b *BLESource) DeviceID() string {
	if b.cfg.DeviceID != "" {
		return b.cfg.DeviceID
	}
	if b.cfg.Address != "" {
		return b.cfg.Address
	}
	if b.cfg.Name != "" {
		return b.cfg.Name
	}
	return "ble-bmi270"
}

func (b *BLESource) FirmwareStatus() FirmwareSensorStatus {
	if status, ok := b.firmwareStatus.Load().(FirmwareSensorStatus); ok {
		return status
	}
	return FirmwareSensorStatus{}
}

func (b *BLESource) PeripheralName() string {
	if name, ok := b.peripheralName.Load().(string); ok {
		return name
	}
	return ""
}

func (b *BLESource) PeripheralAddress() string {
	if address, ok := b.peripheralAddr.Load().(string); ok {
		return address
	}
	return ""
}

func (b *BLESource) parseOptions() imu.ParseOptions {
	return imu.ParseOptions{
		Format:  b.cfg.Format,
		RangeG:  b.cfg.RangeG,
		LSBPerG: b.cfg.LSBPerG,
		Units:   b.cfg.Units,
	}
}

func (b *BLESource) runOnce(ctx context.Context, out chan<- imu.Sample) error {
	rootCtx := ctx
	ctx, cancelSession := context.WithCancel(ctx)
	b.setSessionCancel(cancelSession)
	defer b.clearSessionCancel(cancelSession)
	defer cancelSession()
	defer func() {
		b.scanning.Store(false)
		b.sessionActive.Store(false)
		b.connected.Store(false)
	}()

	adapter := bluetooth.DefaultAdapter
	if err := adapter.Enable(); err != nil {
		return fmt.Errorf("ble: enable adapter: %w", err)
	}

	// Reconnect on peripheral disconnect as well as scan/connect/discover/
	// notification setup failure. `cancelSession` ends current session; outer
	// Run retries. We can't infer disconnection solely from missing frames;
	// this uses the Bluetooth adapter connection-state handler when available.
	adapter.SetConnectionStateHandler(func(_ bluetooth.Device, state bluetooth.ConnectionState) {
		if state.Connected {
			b.connected.Store(true)
			b.scanning.Store(false)
		} else {
			b.connected.Store(false)
			b.sessionActive.Store(false)
			b.scanning.Store(false)
			cancelSession()
		}
	})

	var serviceUUID bluetooth.UUID
	var serviceFilter []bluetooth.UUID
	if strings.TrimSpace(b.cfg.ServiceUUID) != "" {
		u, err := bluetooth.ParseUUID(strings.TrimSpace(b.cfg.ServiceUUID))
		if err != nil {
			return fmt.Errorf("ble: invalid service UUID %q: %w", b.cfg.ServiceUUID, err)
		}
		serviceUUID = u
		serviceFilter = []bluetooth.UUID{u}
	}

	var charUUID bluetooth.UUID
	wantChar := strings.TrimSpace(b.cfg.CharacteristicUUID) != ""
	if wantChar {
		u, err := bluetooth.ParseUUID(strings.TrimSpace(b.cfg.CharacteristicUUID))
		if err != nil {
			return fmt.Errorf("ble: invalid characteristic UUID %q: %w", b.cfg.CharacteristicUUID, err)
		}
		charUUID = u
	}

	// --- Scan for the peripheral -----------------------------------------
	b.scanning.Store(true)
	found := make(chan bluetooth.ScanResult, 1)
	scanErr := make(chan error, 1)

	match := func(r bluetooth.ScanResult) bool {
		if a := strings.TrimSpace(b.cfg.Address); a != "" {
			if !strings.EqualFold(r.Address.String(), a) {
				return false
			}
		}
		if n := strings.TrimSpace(b.cfg.Name); n != "" {
			name := strings.ToLower(r.LocalName())
			if !strings.Contains(name, strings.ToLower(n)) {
				return false
			}
		}
		if len(serviceFilter) > 0 {
			if !r.HasServiceUUID(serviceUUID) {
				// Some peripherals don't advertise service UUIDs; only
				// reject when advertisements carry any service list.
				if len(r.ServiceUUIDs()) > 0 {
					return false
				}
			}
		}
		return true
	}

	scanCtx, cancelScan := context.WithTimeout(ctx, b.cfg.ScanTimeout)
	defer cancelScan()

	go func() {
		scanErr <- adapter.Scan(func(adapter *bluetooth.Adapter, result bluetooth.ScanResult) {
			if match(result) {
				select {
				case found <- result:
					_ = adapter.StopScan()
				default:
				}
			}
		})
	}()

	// stopAndDrainScan: StopScan alone doesn't mean adapter.Scan() has
	// returned. Instant-connect cancelling mid-scan otherwise lets the next
	// attempt Enable/Scan while the old watcher is still alive
	// ("a scan is already in progress"). Wait (briefly) for it to finish.
	stopAndDrainScan := func() {
		_ = adapter.StopScan()
		select {
		case <-scanErr:
		case <-time.After(2 * time.Second):
		}
	}

	var result bluetooth.ScanResult
	select {
	case result = <-found:
		b.scanning.Store(false)
		stopAndDrainScan()
	case err := <-scanErr:
		b.scanning.Store(false)
		if err != nil {
			return fmt.Errorf("ble: scan: %w", err)
		}
		return errors.New("ble: scan ended before a matching peripheral was found")
	case <-scanCtx.Done():
		b.scanning.Store(false)
		stopAndDrainScan()
		if rootCtx.Err() != nil {
			return rootCtx.Err()
		}
		if ctx.Err() != nil && ctx.Err() != context.Canceled {
			return ctx.Err()
		}
		if ctx.Err() != nil {
			return errBLEDisconnected
		}
		return fmt.Errorf("ble: timed out scanning for peripheral (address=%q name=%q service=%q)", b.cfg.Address, b.cfg.Name, b.cfg.ServiceUUID)
	}
	_ = adapter.StopScan()

	// --- Connect -----------------------------------------------------------
	device, err := adapter.Connect(result.Address, bluetooth.ConnectionParams{})
	if err != nil {
		return fmt.Errorf("ble: connect %s: %w", result.Address.String(), err)
	}
	b.connected.Store(true)
	b.scanning.Store(false)
	peripheralName := result.LocalName()
	if peripheralName == "" {
		peripheralName = "BMI270-6DOF"
	}
	b.peripheralName.Store(peripheralName)
	b.peripheralAddr.Store(result.Address.String())
	defer func() { _ = device.Disconnect() }()

	deviceID := b.DeviceID()
	if deviceID == "" || deviceID == result.Address.String() {
		deviceID = result.Address.String()
	}

	// --- Discover GATT ------------------------------------------------------
	services, err := device.DiscoverServices(serviceFilter)
	if err != nil {
		return fmt.Errorf("ble: discover services: %w", err)
	}
	if len(services) == 0 {
		return errors.New("ble: no matching GATT services on peripheral")
	}

	var char bluetooth.DeviceCharacteristic
	var haveChar bool
	var discovered []string

	if wantChar {
		for _, svc := range services {
			chars, err := svc.DiscoverCharacteristics([]bluetooth.UUID{charUUID})
			if err != nil {
				continue
			}
			for _, c := range chars {
				if c.UUID().String() == charUUID.String() {
					char = c
					haveChar = true
					break
				}
			}
			if haveChar {
				break
			}
		}
		if !haveChar {
			// Fall back to scanning all characteristics and matching locally;
			// some stacks return an error when a filtered UUID is absent.
			for _, svc := range services {
				chars, _ := svc.DiscoverCharacteristics(nil)
				for _, c := range chars {
					discovered = append(discovered, c.UUID().String())
					if strings.EqualFold(c.UUID().String(), charUUID.String()) {
						char = c
						haveChar = true
						break
					}
				}
				if haveChar {
					break
				}
			}
		}
		if !haveChar {
			return fmt.Errorf("ble: characteristic %q not found (discovered: %s)", b.cfg.CharacteristicUUID, strings.Join(discovered, ", "))
		}
	} else {
		for _, svc := range services {
			chars, err := svc.DiscoverCharacteristics(nil)
			if err != nil {
				continue
			}
			for _, c := range chars {
				discovered = append(discovered, c.UUID().String())
			}
			if len(chars) > 0 && !haveChar {
				char = chars[0]
				haveChar = true
				break
			}
		}
		if !haveChar {
			return fmt.Errorf("ble: no characteristics discovered (services: %d)", len(services))
		}
	}

	// --- Notifications -------------------------------------------------------
	err = char.EnableNotifications(func(buf []byte) {
		// Payload may only be valid during the callback; parse it now.
		now := time.Now()
		localSeq := b.seq.Add(1) - 1

		if strings.EqualFold(strings.TrimSpace(string(b.cfg.Format)), imu.FormatSixDOF) {
			var messageType struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal(buf, &messageType); err == nil && messageType.Type == "mcu_status" {
				var status FirmwareSensorStatus
				if err := json.Unmarshal(buf, &status); err != nil {
					b.ParseErrors.Add(1)
					b.LastError.Store(err.Error())
					return
				}
				status.ReceivedUnixMS = time.Now().UnixMilli()
				b.firmwareStatus.Store(status)
				return
			}

			six, err := imu.ParseSixDOFPayload(buf, b.parseOptions())
			if err != nil {
				b.ParseErrors.Add(1)
				b.LastError.Store(err.Error())
				return
			}

			seq := localSeq
			if six.Seq != 0 {
				seq = six.Seq
			}
			sample := imu.NewAccelSample(deviceID, BLESourceName, seq, six.AccelG, now.UnixMilli())
			sample.Source = BLESourceName
			b.lastSampleUnixMS.Store(now.UnixMilli())

			gyro := six.GyroDps
			sample.GyroDps = &gyro
			sample.Gravity = six.Gravity
			sample.TemperatureC = six.TemperatureC

			if six.Orientation != nil {
				sample.Spatial = &imu.SpatialState{
					Orientation: six.Orientation,
					Frame:       "world",
				}
			}
			if six.SensorTimeSet {
				sample.SensorTimeMs = six.SensorTimeMs
				sample.SensorTimeSet = true
			}

			select {
			case out <- sample:
			case <-ctx.Done():
			}
			return
		}

		frame, err := imu.ParseAccelFrame(buf, b.parseOptions())
		if err != nil {
			b.ParseErrors.Add(1)
			b.LastError.Store(err.Error())
			return
		}

		seq := localSeq
		if frame.SensorTimeSet && frame.Seq != 0 {
			// Prefer peripheral seq when the frame carries one (e.g. S,
			// frames); harmless for raw payloads which leave it zero.
			seq = frame.Seq
		}

		sample := imu.NewAccelSample(deviceID, BLESourceName, seq, frame.AccelG, now.UnixMilli())
		b.lastSampleUnixMS.Store(now.UnixMilli())
		if frame.SensorTimeSet {
			sample.SensorTimeMs = frame.SensorTimeMs
			sample.SensorTimeSet = true
		}

		select {
		case out <- sample:
		case <-ctx.Done():
		}
	})
	if err != nil {
		return fmt.Errorf("ble: enable notifications on %s: %w", char.UUID().String(), err)
	}

	b.sessionActive.Store(true)
	b.connected.Store(true)
	b.LastError.Store("") // clear stale connection/payload error after reconnect

	// Block until user cancellation or peripheral disconnect, then disable
	// notifications implicitly via disconnect in the deferred call. `runOnce`
	// returns transient disconnect; `Run` retries every reconnect interval.
	reconnectInterval := BLEReconnectInterval
	if b.cfg.ReconnectInterval > 0 {
		reconnectInterval = b.cfg.ReconnectInterval
	}
	reconnectIntervalMS := reconnectInterval.Milliseconds()
	if reconnectIntervalMS <= 0 {
		reconnectIntervalMS = BLEReconnectInterval.Milliseconds()
	}

	sessionStartedMS := time.Now().UnixMilli()
	watchdog := time.NewTicker(time.Second)
	defer watchdog.Stop()

	for {
		select {
		case <-rootCtx.Done():
			return rootCtx.Err()
		case <-ctx.Done():
			if rootCtx.Err() != nil {
				return rootCtx.Err()
			}
			return errBLEDisconnected
		case <-watchdog.C:
			// Disconnected peripherals are handled above; this also recovers
			// `connected_no_samples`, stalled streams, + missed disconnect events.
			// Require fresh samples once per reconnect interval; otherwise tear
			// down + rescan + re-subscribe. Notifications disabled/missed or a
			// silently dead peripheral can't remain stuck forever.
			nowMS := time.Now().UnixMilli()
			lastSampleMS := b.lastSampleUnixMS.Load()
			activityReferenceMS := sessionStartedMS
			if lastSampleMS > activityReferenceMS {
				activityReferenceMS = lastSampleMS
			}
			if nowMS-activityReferenceMS >= reconnectIntervalMS {
				cancelSession() // next outer attempt scans + reconnects + re-subscribes
			}
		}
	}
}
