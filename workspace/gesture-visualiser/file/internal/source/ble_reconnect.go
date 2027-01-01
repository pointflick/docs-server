package source

import (
	"context"
	"errors"
	"log"
	"time"

	"gesture-visualiser/internal/imu"
)

// BLEReconnectInterval is how often a disconnected/failed BMI270 peripheral is
// scanned + reconnected. Retries continue until ctx is cancelled.
const BLEReconnectInterval = 30 * time.Second

var errBLEDisconnected = errors.New("ble: peripheral disconnected")

// FirmwareSensorStatus is periodic peripheral-reported MCU + BMI270 status.
// BLE `connected` only proves MCU BLE + GATT; `BMI270Ready` proves sensor
// initialized + configured; `ReceivingSamples` separately proves data frames.
type FirmwareSensorStatus struct {
	MCUConnected     bool   `json:"mcuConnected"`
	MCUName          string `json:"mcuName"`
	MCUAddress       string `json:"mcuAddress"`
	MCUNotifications bool   `json:"mcuNotifications"`

	BMI270Connected   bool   `json:"bmi270Connected"`
	BMI270Initialized bool   `json:"bmi270Initialized"`
	BMI270Ready       bool   `json:"bmi270Ready"`
	BMI270State       string `json:"bmi270State"`
	BMI270ErrorCode   int    `json:"bmi270ErrorCode"`
	BMI270ErrorName   string `json:"bmi270ErrorName"`
	BMI270Address     int    `json:"bmi270Address"`
	I2CAddress        int    `json:"i2cAddress"`
	I2CSDA            int    `json:"i2cSdaGpio"`
	I2CSCL            int    `json:"i2cSclGpio"`
	RetryEveryMS      int    `json:"retryEveryMs"`
	SampleRateHz      int    `json:"sampleRateHz"`

	ReceivedUnixMS int64 `json:"receivedUnixMs"`
}

// BLEConnectionStatus accurately separates webapp WS + BLE connection + actual
// sample reception. `receivingSamples` requires a recent peripheral sample, not
// merely Bluetooth connected. `retryInMS` counts down outer reconnect poll.
type BLEConnectionStatus struct {
	State             string `json:"state"` // receiving | connected_no_samples | connected | scanning | disconnected
	Connected         bool   `json:"connected"`
	SessionActive     bool   `json:"sessionActive"`
	Scanning          bool   `json:"scanning"`
	ReceivingSamples  bool   `json:"receivingSamples"`
	ConnectedNoSample bool   `json:"connectedNoSamples"`
	Reconnecting      bool   `json:"reconnecting"`

	LastSampleUnixMS int64 `json:"lastSampleUnixMs"`
	LastSampleAgeMS  int64 `json:"lastSampleAgeMs"` // -1 when none received
	LastSampleAge    int64 `json:"lastSampleAge"`   // deprecated alias ms; -1 when none
	RetryInMS        int64 `json:"retryInMs"`
	ReconnectInMS    int64 `json:"reconnectInMs"` // alias
	ReconnectMS      int64 `json:"reconnectIntervalMs"`

	LastError string `json:"lastError"`
}

func (b *BLESource) ConnectionStatus() BLEConnectionStatus {
	now := time.Now()
	nowMS := now.UnixMilli()

	connected := b.connected.Load()
	sessionActive := b.sessionActive.Load()
	scanning := b.scanning.Load()
	lastSampleUnixMS := b.lastSampleUnixMS.Load()
	nextRetryUnixMS := b.nextRetryUnixMS.Load()

	lastSampleAgeMS := int64(-1)
	if lastSampleUnixMS > 0 {
		lastSampleAgeMS = nowMS - lastSampleUnixMS
		if lastSampleAgeMS < 0 {
			lastSampleAgeMS = 0
		}
	}

	receivingSamples := connected && sessionActive && lastSampleUnixMS > 0 && lastSampleAgeMS >= 0 && lastSampleAgeMS < 3000
	retryInMS := int64(0)
	if nextRetryUnixMS > nowMS {
		retryInMS = nextRetryUnixMS - nowMS
	}

	reconnectInterval := BLEReconnectInterval
	if b.cfg.ReconnectInterval > 0 {
		reconnectInterval = b.cfg.ReconnectInterval
	}

	state := "disconnected"
	switch {
	case receivingSamples:
		state = "receiving"
	case connected && sessionActive && lastSampleUnixMS > 0:
		state = "connected_no_samples" // samples stopped or payloads failing
	case connected && sessionActive:
		state = "connected_no_samples"
	case connected:
		state = "connected"
	case scanning:
		state = "scanning"
	}

	lastError := ""
	if v, ok := b.LastError.Load().(string); ok {
		lastError = v
	}
	reconnecting := !receivingSamples && (scanning || nextRetryUnixMS > nowMS || lastError != "")

	return BLEConnectionStatus{
		State:             state,
		Connected:         connected,
		SessionActive:     sessionActive,
		Scanning:          scanning,
		ReceivingSamples:  receivingSamples,
		ConnectedNoSample: connected && !receivingSamples,
		Reconnecting:      reconnecting,

		LastSampleUnixMS: lastSampleUnixMS,
		LastSampleAgeMS:  lastSampleAgeMS,
		LastSampleAge:    lastSampleAgeMS,
		RetryInMS:        retryInMS,
		ReconnectInMS:    retryInMS,
		ReconnectMS:      reconnectInterval.Milliseconds(),

		LastError: lastError,
	}
}

// Run implements Source. It retries transient scan + connection + GATT +
// notification setup + peripheral disconnect every BLEReconnectInterval.
// Invalid peripheral UUID configuration also retries; correcting process flags
// requires restart, but no permanent source shutdown occurs on BMI270 absence.
func (b *BLESource) Run(ctx context.Context, out chan<- imu.Sample) error {
	reconnectInterval := BLEReconnectInterval
	if b.cfg.ReconnectInterval > 0 {
		reconnectInterval = b.cfg.ReconnectInterval
	}

	defer func() {
		b.connected.Store(false)
		b.sessionActive.Store(false)
		b.scanning.Store(false)
		b.nextRetryUnixMS.Store(0)
	}()

	wake := b.reconnectWakeChan()
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		b.drainReconnectWake()
		b.nextRetryUnixMS.Store(0)
		err := b.runOnce(ctx, out)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			err = errBLEDisconnected
		}

		b.connected.Store(false)
		b.sessionActive.Store(false)
		b.scanning.Store(false)

		b.LastError.Store(err.Error())

		// Instant-connect request sent during the failed/active session?
		// Retry right away instead of sleeping a whole interval.
		select {
		case <-wake:
			b.nextRetryUnixMS.Store(0)
			log.Printf("ble: %v; instant reconnect requested", err)
			continue
		default:
		}

		log.Printf("ble: %v; retrying in %s", err, reconnectInterval)

		b.nextRetryUnixMS.Store(time.Now().Add(reconnectInterval).UnixMilli())
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wake:
			b.nextRetryUnixMS.Store(0)
		case <-time.After(reconnectInterval):
		}
	}
}

func retryWithReconnect(ctx context.Context, interval time.Duration, attempt func(context.Context) error) error { // testable retry core; Run uses inline retry + source logging
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := attempt(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			err = errBLEDisconnected
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}
