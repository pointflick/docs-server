package server

import (
	"net/http"
	"time"

	"gesture-visualiser/internal/source"
)

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	status := map[string]any{
		"ok":               true,
		"source":           s.opts.SourceLabel,
		"deviceId":         s.src.DeviceID(),
		"clients":          s.hub.clientCount(),
		"samplesTotal":     s.samplesTotal.Load(),
		"uptimeMs":         time.Since(s.startedAt).Milliseconds(),
		"sourceError":      s.SourceError(),
		"spatialSupported": true,  // protocol + rendering; synthetic `six_dof` source
		"spatialMeasured":  false, // no real measured-pose producer yet
		"protocolVersion":  ProtocolVersion,
	}
	if bleStatusProvider, ok := s.src.(interface {
		ConnectionStatus() source.BLEConnectionStatus
	}); ok {
		bleStatus := bleStatusProvider.ConnectionStatus()
		status["ble"] = bleStatus
		status["mcuConnected"] = bleStatus.Connected

		mcuName := "BMI270-6DOF"
		if named, ok := s.src.(interface{ PeripheralName() string }); ok && named.PeripheralName() != "" {
			mcuName = named.PeripheralName()
		}
		mcuAddressString := ""
		if addressed, ok := s.src.(interface{ PeripheralAddress() string }); ok {
			mcuAddressString = addressed.PeripheralAddress()
		}

		firmware := source.FirmwareSensorStatus{}
		if firmwareProvider, ok := s.src.(interface {
			FirmwareStatus() source.FirmwareSensorStatus
		}); ok {
			firmware = firmwareProvider.FirmwareStatus()
		}

		mcuState := "disconnected"
		if bleStatus.Connected && bleStatus.SessionActive {
			mcuState = "connected_no_samples"
		}
		if bleStatus.ReceivingSamples {
			mcuState = "receiving"
		}
		if bleStatus.Scanning && !bleStatus.Connected {
			mcuState = "scanning"
		}

		mcuMap := map[string]any{
			"connected":        bleStatus.Connected,
			"sessionActive":    bleStatus.SessionActive,
			"scanning":         bleStatus.Scanning,
			"receivingSamples": bleStatus.ReceivingSamples,
			"state":            mcuState,
			"name":             mcuName,
			"address":          mcuAddressString,
			"lastSampleAgeMs":  bleStatus.LastSampleAgeMS,
			"lastError":        bleStatus.LastError,
			"retryInMs":        bleStatus.RetryInMS,
		}
		if firmware.MCUName != "" {
			mcuMap["name"] = firmware.MCUName
		}
		if firmware.MCUAddress != "" {
			mcuMap["address"] = firmware.MCUAddress
		}
		if mcuAddressString != "" {
			mcuMap["address"] = mcuAddressString
		}

		status["mcu"] = mcuMap
		status["bmi270"] = firmware
		status["bmi270Connected"] = bleStatus.Connected && firmware.BMI270Connected
		status["i2cConnected"] = firmware.BMI270Initialized
		if calibrationProvider, ok := s.src.(interface {
			CalibrationStatus() source.CalibrationStatus
		}); ok {
			status["calibration"] = calibrationProvider.CalibrationStatus()
		}
	} else {
		status["mcuConnected"] = false
		status["bmi270Connected"] = false
		status["i2cConnected"] = false
		status["ble"] = map[string]any{
			"state":            "not_applicable",
			"connected":        false,
			"receivingSamples": false,
			"lastSampleAgeMs":  -1,
			"lastError":        "",
		}
		status["mcu"] = map[string]any{"connected": false, "state": "not_applicable", "name": "", "address": "", "lastError": ""}
		status["bmi270"] = source.FirmwareSensorStatus{BMI270State: "not_applicable"}
	}
	if s.opts.ML != nil {
		status["ml"] = s.opts.ML.Status()
	}
	if s.opts.SampleSource != nil {
		status["scenario"] = s.opts.SampleSource.CurrentScenario()
		status["scenarios"] = source.ScenarioNames()
		status["sampleRateHz"] = s.opts.SampleSource.RateHz
		status["scenarioPaused"] = s.opts.SampleSource.ScenarioPaused()
	}
	writeJSON(w, status)
}
