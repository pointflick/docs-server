package source

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBLEReconnectIntervalDefaultsTo30Seconds(t *testing.T) {
	if BLEReconnectInterval != 30*time.Second {
		t.Fatalf("BLEReconnectInterval=%s want 30s", BLEReconnectInterval)
	}
}

func TestBLEConnectionStatusSeparatesScanningConnectedReceivingAndDisconnected(t *testing.T) {
	b := NewBLESource(BLEConfig{})
	if b.cfg.ReconnectInterval != 0 {
		t.Fatal("test setup")
	}

	status := b.ConnectionStatus()
	if status.State != "disconnected" || status.Connected || status.ReceivingSamples || status.LastSampleAgeMS != -1 {
		t.Fatalf("initial disconnected status %+v", status)
	}
	if status.ReconnectMS != 30000 {
		t.Fatalf("retry interval %d", status.ReconnectMS)
	}

	b.scanning.Store(true)
	if got := b.ConnectionStatus(); got.State != "scanning" || !got.Scanning || !got.Reconnecting {
		t.Fatalf("scanning %+v", got)
	}

	b.scanning.Store(false)
	b.connected.Store(true)
	b.sessionActive.Store(true)
	if got := b.ConnectionStatus(); got.State != "connected_no_samples" || !got.ConnectedNoSample || got.ReceivingSamples {
		t.Fatalf("connected no samples %+v", got)
	}

	b.lastSampleUnixMS.Store(time.Now().Add(-100 * time.Millisecond).UnixMilli())
	if got := b.ConnectionStatus(); got.State != "receiving" || !got.ReceivingSamples || got.LastSampleAgeMS < 0 {
		t.Fatalf("receiving %+v", got)
	}

	b.lastSampleUnixMS.Store(time.Now().Add(-5 * time.Second).UnixMilli())
	if got := b.ConnectionStatus(); got.State != "connected_no_samples" || got.ReceivingSamples {
		t.Fatalf("stale samples %+v", got)
	}

	b.connected.Store(false)
	b.sessionActive.Store(false)
	if got := b.ConnectionStatus(); got.State != "disconnected" || got.Connected || got.ReceivingSamples {
		t.Fatalf("disconnected %+v", got)
	}
}

func TestBLEConnectionStatusShowsRetryCountdownAndLastError(t *testing.T) {
	b := NewBLESource(BLEConfig{ReconnectInterval: time.Second})
	b.nextRetryUnixMS.Store(time.Now().Add(1500 * time.Millisecond).UnixMilli())
	b.LastError.Store("ble: peripheral disconnected")

	status := b.ConnectionStatus()
	if status.ReconnectMS != 1000 {
		t.Fatalf("reconnect interval %d", status.ReconnectMS)
	}
	if status.RetryInMS <= 0 || status.RetryInMS > 1500 {
		t.Fatalf("retry countdown %d", status.RetryInMS)
	}
	if !status.Reconnecting || status.LastError == "" {
		t.Fatalf("reconnecting/error %+v", status)
	}
}

func TestRequestReconnectWakesRetryAndCancelsSession(t *testing.T) {
	b := NewBLESource(BLEConfig{ReconnectInterval: time.Second})
	b.nextRetryUnixMS.Store(time.Now().Add(time.Hour).UnixMilli())

	ctx, cancel := context.WithCancel(context.Background())
	b.setSessionCancel(cancel)
	defer b.clearSessionCancel(cancel)

	if !b.RequestReconnect() {
		t.Fatal("RequestReconnect returned false")
	}
	if got := b.nextRetryUnixMS.Load(); got != 0 {
		t.Fatalf("retry countdown not cleared: %d", got)
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("active session was not cancelled")
	}
	select {
	case <-b.reconnectWakeChan():
	case <-time.After(time.Second):
		t.Fatal("reconnect wake signal not delivered")
	}

	// Repeat calls are safe / coalesced into the buffered wake channel.
	b.clearSessionCancel(cancel)
	if !b.RequestReconnect() {
		t.Fatal("second RequestReconnect returned false")
	}
}

func TestRetryWithReconnectRetriesUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	injected := errors.New("BMI270 offline")

	err := retryWithReconnect(ctx, time.Millisecond, func(context.Context) error {
		attempts++
		if attempts < 3 {
			return injected
		}
		cancel()
		return injected
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v want context.Canceled", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts=%d want 3", attempts)
	}
}
