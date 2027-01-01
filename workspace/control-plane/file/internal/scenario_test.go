package controlplane_test

// Scenario: enroll a ring, then connect an rx (docs/09 Example flows).
// End-to-end over HTTP + WS against a test HTTP server, driven by the
// shared client/ package: whitelist phone -> enroll device/rx/edge ->
// link rx->device -> ring lease via edge -> signed handshakes ->
// ir_select bind -> bound command -> replay served from record ->
// revoke mid-session. t.Logf traces each flow step (go test -v).

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pointflick/control-plane/client"
	controlplane "github.com/pointflick/control-plane/internal"
	"github.com/pointflick/control-plane/internal/model"
)

const testAdmin = "test-admin-token"

func TestEnrollRingThenConnectRx(t *testing.T) {
	device := &SimDevice{}
	core := controlplane.NewControlPlane(testAdmin, make([]byte, 32),
		map[string]model.AdapterFunc{"wiz": device.Execute})
	srv := httptest.NewServer(controlplane.NewServer(core))
	defer srv.Close()
	base := srv.URL
	api := client.New(base, testAdmin)
	t.Logf("control-plane test server at %s", base)

	// 1. whitelist the enrollment phone via the operator API
	phone := NewPhone(t, base, testAdmin, "sim phone")
	t.Logf("step 1: phone whitelisted as %s", phone.DeviceID)

	// 2. enroll device 1 (keyless, wiz) and rx + edge (signed)
	_, dev := enrollNode(t, phone, model.KindDevice, "Hallway lamp",
		&model.Adapter{Driver: "wiz", Address: "192.168.1.50"})
	if dev.Status != model.StatusRegistered {
		t.Fatalf("device enroll: %+v", dev)
	}
	deviceID := dev.WorkloadID
	rxSeed, rx := enrollNode(t, phone, model.KindRx, "Hallway rx", nil)
	edgeSeed, edge := enrollNode(t, phone, model.KindEdge, "Hallway edge", nil)
	rxID, edgeID := rx.WorkloadID, edge.WorkloadID
	t.Logf("step 2: enrolled device=%d rx=%d edge=%d", deviceID, rxID, edgeID)

	// 3. link rx -> device 1; on_select = toggle (3)
	if _, err := api.PatchWorkload(model.KindRx, rxID, model.PatchWorkloadRequest{
		DeviceID: &deviceID}); err != nil {
		t.Fatalf("patch rx link: %v", err)
	}
	onSelect := 3
	if _, err := api.PatchWorkload(model.KindDevice, deviceID, model.PatchWorkloadRequest{
		OnSelectAction: &onSelect}); err != nil {
		t.Fatalf("patch device on_select: %v", err)
	}
	t.Logf("step 3: rx linked to device %d, on_select=toggle", deviceID)

	// 4. ring lease via edge (request -> BLE -> proof)
	ring := NewRing(core.IssPub)
	edgeSim := NewSimEdge(t, base, edgeSeed, edgeID, ring)
	defer edgeSim.Close()
	edgeSim.LinkStats(7, -52, true)
	ack := edgeSim.LeaseRequest(t, phone, ring, 7, "Alice ring 1")
	if ack.Status != model.StatusActive {
		t.Fatalf("lease ack: %+v", ack)
	}
	ringW, err := api.GetWorkload(model.KindRing, 7)
	if err != nil || ringW.Status != model.StatusActive {
		t.Fatalf("ring workload: %v %+v", err, ringW)
	}
	t.Logf("step 4: ring 7 lease active (lease_id=%s)", ack.LeaseID)

	// 5. rx stream + ir_select bind (challenge via edge->BLE->ring)
	rxSim := NewSimRx(t, base, rxSeed, rxID)
	defer rxSim.Close()
	res := rxSim.IrSelect(t, ring.IrID())
	if res.Status != model.StatusBound {
		t.Fatalf("ir_select bind: %+v", res)
	}
	if res.DeviceID != deviceID {
		t.Fatalf("bound device: %+v", res)
	}
	sessionID := res.SessionID
	if device.State != "on" {
		t.Fatalf("on_select toggle at bind: state=%q calls=%d", device.State, device.Calls)
	}
	t.Logf("step 5: bound session=%s, on_select executed (device on)", sessionID)

	// 6. bound command from ring via edge -> device
	out := edgeSim.Command(t, ring, sessionID, 1, 3, nil)
	if out.Status != model.StatusAuthorized {
		t.Fatalf("command: %+v", out)
	}
	if device.State != "off" {
		t.Fatalf("after toggle off: state=%q", device.State)
	}
	calls := device.Calls
	// duplicate seq replays the recorded result, never re-executes
	out2 := edgeSim.Command(t, ring, sessionID, 1, 3, nil)
	if out2.Status != model.StatusAuthorized || device.Calls != calls {
		t.Fatalf("duplicate replay: %+v calls=%d want %d", out2, device.Calls, calls)
	}
	t.Logf("step 6: command authorized, duplicate replayed from record (calls=%d)", device.Calls)

	// 7. revoke ring mid-session -> binding ends, commands denied
	if _, err := api.RevokeWorkload(model.KindRing, 7); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	t.Logf("step 7: ring revoked; expecting session_expired on rx")
	expired := rxSim.NextExpired(t, 5*time.Second)
	if expired.Type != model.FrameSessionExpired || expired.Reason != model.StatusRevoked {
		t.Fatalf("expected session_expired/revoked, got %+v", expired)
	}
	out3 := edgeSim.Command(t, ring, sessionID, 2, 3, nil)
	if out3.Status != model.StatusDenied {
		t.Fatalf("post-revoke command: %+v", out3)
	}
	t.Logf("step 7: post-revoke command denied (%s) — flow complete", out3.Reason)

	// health reflects the registry (revoked ring not counted)
	health, err := api.Health()
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if health.Workloads.Rings != 0 || health.Workloads.Rx != 1 {
		t.Fatalf("health workloads: %+v", health.Workloads)
	}
}

func TestUnwhitelistedEnrollmentRejected(t *testing.T) {
	core := controlplane.NewControlPlane(testAdmin, make([]byte, 32), nil)
	srv := httptest.NewServer(controlplane.NewServer(core))
	defer srv.Close()
	api := client.New(srv.URL, "")
	_, err := api.EnrollChallenge(model.EnrollChallengeRequest{
		EnrollDeviceID: "edv_0000000000000000", Kind: model.KindRx,
		SubmissionDigest: repeatedHex("00", 32)})
	if err == nil {
		t.Fatal("expected device_not_whitelisted error")
	}
	var he *client.HTTPError
	if !asHTTPError(err, &he) || he.Status != http.StatusForbidden {
		t.Fatalf("want HTTP 403, got %v", err)
	}
	t.Logf("unwhitelisted challenge correctly rejected: %v", err)
}

func asHTTPError(err error, target **client.HTTPError) bool {
	for err != nil {
		if he, ok := err.(*client.HTTPError); ok {
			*target = he
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

func repeatedHex(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

func TestHealthAndOperatorAuth(t *testing.T) {
	core := controlplane.NewControlPlane(testAdmin, make([]byte, 32), nil)
	srv := httptest.NewServer(controlplane.NewServer(core))
	defer srv.Close()
	api := client.New(srv.URL, "")
	health, err := api.Health()
	if err != nil || !health.OK {
		t.Fatalf("health: %v %+v", err, health)
	}
	// workloads list without admin token must be 401
	anon := client.New(srv.URL, "")
	if _, err := anon.ListWorkloads(""); err == nil {
		t.Fatal("workloads without admin token should fail")
	} else {
		var he *client.HTTPError
		if !asHTTPError(err, &he) || he.Status != http.StatusUnauthorized {
			t.Fatalf("want 401, got %v", err)
		}
		t.Logf("unauthenticated workloads correctly 401: %v", err)
	}
}
