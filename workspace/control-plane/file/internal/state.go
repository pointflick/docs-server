// Internal registry bookkeeping types (not wire records, see model/).
package controlplane

type proofNonce struct {
	DeviceID string
	Kind     string
	Digest   string
	Expires  int64
}

type linkRec struct {
	RSSI      int
	Connected bool
	TS        int64
}

// model.ActionRecord is one executed device action (audit + tests).

// model.ActionRecord is one executed device action (audit + tests).
