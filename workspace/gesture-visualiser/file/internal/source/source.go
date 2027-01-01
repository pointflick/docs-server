// Package source produces accelerometer samples for the streaming server.
//
// Sources implement a common Source interface so a live BLE peripheral, a
// synthetic movement generator, or (later) a replay file can be swapped in
// without touching the server. A reserved future direction is attaching
// world-frame positional data to imu.Sample.Spatial; no source emits it yet.
package source

import (
	"context"

	"gesture-visualiser/internal/imu"
)

// Source produces accelerometer samples onto out until ctx is cancelled.
// Run returns when ctx is done or a fatal error occurs; transient read errors
// should be logged/retried inside Run rather than returned.
type Source interface {
	Name() string
	DeviceID() string
	Run(ctx context.Context, out chan<- imu.Sample) error
}

// ScenarioInfo describes one selectable synthetic movement.
type ScenarioInfo struct {
	Name        string  `json:"name"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	DurationS   float64 `json:"durationS"`
	// Category groups movements in the UI (e.g. "rest", "shake", "tilt").
	Category string `json:"category"`
}
