package db_test

// Restart integration (moved from internal/store_test.go): durable
// state written through AttachStore survives a full process restart —
// new ControlPlane + reopened BoltDB restores enroll devices and
// workloads. Lives in db/ beside the store it exercises.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"testing"

	controlplane "github.com/pointflick/control-plane/internal"
	cryptoutil "github.com/pointflick/control-plane/internal/crypto"
	"github.com/pointflick/control-plane/internal/db"
	"github.com/pointflick/control-plane/internal/model"
)

func TestStoreRestartRestoresState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cp.db")

	// Step 1: fresh core + store, whitelist phone, enroll keyless device.
	phoneSeed := make([]byte, 32)
	if _, err := rand.Read(phoneSeed); err != nil {
		t.Fatal(err)
	}
	phonePriv := ed25519.NewKeyFromSeed(phoneSeed)
	phonePub := phonePriv.Public().(ed25519.PublicKey)

	d := mustOpen(t, path)
	cp := controlplane.NewControlPlane("test-admin", make([]byte, 32), nil)
	if err := cp.AttachStore(d); err != nil {
		t.Fatal(err)
	}
	phoneRec, err := cp.CreateEnrollDevice("restart phone", "cred-restart",
		hex.EncodeToString(phonePub), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cp.SetEnrollDeviceInfo(phoneRec.ID, &model.DeviceInfo{
		Model: "Test Phone X",
		OS:    "Android 15",
	}); err != nil {
		t.Fatal(err)
	}
	digest := cryptoutil.EnrollmentDigest(model.KindDevice, 0, "Restart lamp",
		model.DefaultScopes[model.KindDevice], nil)
	ch, err := cp.EnrollChallenge(phoneRec.ID, model.KindDevice, hex.EncodeToString(digest))
	if err != nil {
		t.Fatal(err)
	}
	nonce, _ := hex.DecodeString(ch.Nonce)
	proof := hex.EncodeToString(ed25519.Sign(phonePriv, append(nonce, digest...)))
	resp, err := cp.SubmitEnroll(controlplane.EnrollBody{
		Kind:           model.KindDevice,
		Label:          "Restart lamp",
		Scopes:         model.DefaultScopes[model.KindDevice],
		EnrollDeviceID: phoneRec.ID,
		ProofNonce:     ch.Nonce,
		EnrollProof:    proof,
		Adapter: &model.Adapter{
			Driver:  "wiz",
			Address: "192.168.1.60",
		},
	})
	if err != nil {
		t.Fatalf("enroll: %v", err)
	}
	t.Logf("step 1: enrolled device #%d, phone=%s", resp.WorkloadID, phoneRec.ID)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	// Step 2: simulated restart — reopen store, fresh core, AttachStore.
	d2, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d2.Close() }()
	cp2 := controlplane.NewControlPlane("test-admin", make([]byte, 32), nil)
	if err := cp2.AttachStore(d2); err != nil {
		t.Fatal(err)
	}
	if got := cp2.ListEnrollDevices(); len(got) != 1 || got[0].ID != phoneRec.ID {
		t.Fatalf("step 2: enroll devices after restart: %+v", got)
	}
	if got := cp2.ListEnrollDevices()[0]; got.Source != model.EnrollSourceManual {
		t.Fatalf("step 2: enroll source after restart: %q want %q (enroll_sources bucket)",
			got.Source, model.EnrollSourceManual)
	}
	if got := cp2.ListEnrollDevices()[0]; got.Device == nil || got.Device.Model != "Test Phone X" || got.Device.OS != "Android 15" {
		t.Fatalf("step 2: device info after restart: %+v", got.Device)
	}
	w := cp2.WorkloadByNode(model.KindDevice, resp.WorkloadID)
	if w == nil || w.Label != "Restart lamp" {
		t.Fatalf("step 2: workload after restart: %+v", w)
	}
	if w.EnrollDeviceID != phoneRec.ID {
		t.Fatalf("step 2: workload enroll-device trace: %q want %q", w.EnrollDeviceID, phoneRec.ID)
	}
	t.Logf("step 2: restored device #%d (%q) and phone %s", w.ID, w.Label, phoneRec.ID)
}
