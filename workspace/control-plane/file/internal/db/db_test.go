package db_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pointflick/control-plane/internal/db"
	"github.com/pointflick/control-plane/internal/model"
)

func mustOpen(t *testing.T, path string) *db.DB {
	t.Helper()
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRoundTripAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "cp.db")
	d := mustOpen(t, path)
	w := &model.Workload{Kind: "rx", ID: 3, Label: "Hallway rx", Status: "active",
		IDPub: "aabbcc", Scopes: []string{"ir_select"}}
	if err := d.SaveWorkload(w); err != nil {
		t.Fatal(err)
	}
	dev := &model.EnrollDevice{ID: "edv_test", Label: "phone", CredID: "cred",
		PubKey: "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff", Status: "active"}
	if err := d.SaveEnrollDevice(dev); err != nil {
		t.Fatal(err)
	}
	lease := &model.Lease{RingID: 7, LeaseID: 42, Epoch: 1, Exp: 9999999999,
		EphPub: "pub", IrKey: []byte{1, 2, 3}, LastCounter: 5, CounterReserve: 1029}
	if err := d.SaveLease(lease); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMeta("next_ids", []byte(`{"ring":8}`)); err != nil {
		t.Fatal(err)
	}
	frame := model.CommandResultFrame{Type: "command_result", SessionID: "ses_x", Seq: 3, Status: "authorized"}
	if err := d.SaveCommandResult("ses_x", 3, frame); err != nil {
		t.Fatal(err)
	}
	// online backup snapshot must be openable as its own db file
	var buf bytes.Buffer
	if err := d.BackupTo(&buf); err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(t.TempDir(), "backup.db")
	if err := os.WriteFile(backupPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	// reopen: everything survives, incl. id_pub (shadow encoding)
	d2 := mustOpen(t, path)
	defer func() { _ = d2.Close() }()
	ws, err := d2.LoadWorkloads()
	if err != nil || len(ws) != 1 || ws[0].IDPub != "aabbcc" || ws[0].Label != "Hallway rx" {
		t.Fatalf("workloads: %v %+v", err, ws)
	}
	devs, _ := d2.LoadEnrollDevices()
	if len(devs) != 1 || devs[0].ID != "edv_test" {
		t.Fatalf("enroll devices: %+v", devs)
	}
	leases, _ := d2.LoadLeases()
	if len(leases) != 1 || leases[0].CounterReserve != 1029 || leases[0].LastCounter != 5 {
		t.Fatalf("leases: %+v", leases)
	}
	meta, ok, _ := d2.GetMeta("next_ids")
	if !ok || string(meta) != `{"ring":8}` {
		t.Fatalf("meta: %q ok=%v", meta, ok)
	}
	results, _ := d2.LoadCommandResults()
	if results["ses_x|3"].Status != "authorized" {
		t.Fatalf("command results: %v", results)
	}

	// backup file opens standalone with the same data
	bd := mustOpen(t, backupPath)
	defer func() { _ = bd.Close() }()
	bws, err := bd.LoadWorkloads()
	if err != nil || len(bws) != 1 {
		t.Fatalf("backup workloads: %v %v", err, bws)
	}
}
