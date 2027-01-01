package controlplane_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"

	controlplane "github.com/pointflick/control-plane/internal"
	"github.com/pointflick/control-plane/internal/model"
)

// TestAdminUISimulatorFlow drives the embedded admin UI's simulator API
// end to end over HTTP: sim phone -> enroll device/rx/edge/ring ->
// link rx->device -> edge lease activation -> rx ir_select bind ->
// bound command. This is the scenario the Simulation lab tab automates.
func TestAdminUISimulatorFlow(t *testing.T) {
	device := &SimDevice{}
	core := controlplane.NewControlPlane(testAdmin, make([]byte, 32),
		map[string]model.AdapterFunc{"wiz": device.Execute})
	srv := controlplane.NewServer(core)
	ts := httptest.NewServer(srv)
	defer ts.Close()
	srv.ConfigureSimulator(ts.URL, nil)
	t.Logf("admin ui sim server at %s", ts.URL)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	httpc := &http.Client{Jar: jar}
	post := func(path string, body any, out any) {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(http.MethodPost, ts.URL+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-PilOt-Admin", "1")
		resp, err := httpc.Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode >= 300 {
			t.Fatalf("POST %s: status %d", path, resp.StatusCode)
		}
		if out != nil {
			if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
				t.Fatalf("POST %s decode: %v", path, err)
			}
		}
	}

	// Step 1: sign in (token -> httpOnly session cookie).
	var sess model.UISessionResponse
	post("/ui-api/login", model.UILoginRequest{Token: testAdmin}, &sess)
	if !sess.Authenticated || sess.Info == nil || sess.Info.IssPub == "" {
		t.Fatalf("login session: %+v", sess)
	}
	u, _ := url.Parse(ts.URL)
	_ = u
	t.Log("step 1: ui session established")

	// Step 1b: embedded assets + editable catalog endpoint (single source).
	for _, asset := range []string{"/admin/", "/admin/js/util.js", "/admin/js/icons.js", "/admin/js/monitor.js", "/admin/js/playground.js", "/admin/css/app.css"} {
		resp, err := httpc.Get(ts.URL + asset)
		if err != nil {
			t.Fatalf("GET %s: %v", asset, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: status %d", asset, resp.StatusCode)
		}
	}
	{
		resp, err := httpc.Get(ts.URL + "/ui-api/device-types")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out model.ListDeviceTypesResponse
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for _, ty := range out.Types {
			found[ty.Type] = true
		}
		for _, want := range []string{"light", "fan", "aircon", "tv", "speaker", "monitor"} {
			if !found[want] {
				t.Fatalf("device-types missing %q: %+v", want, out.Types)
			}
		}
		t.Log("step 1b: admin catalog + hierarchical UI assets served")
	}

	// Step 2: create sim phone (server-side keypair + whitelist).
	var phone model.EnrollDevice
	post("/ui-api/sim/phones", model.SimCreatePhoneRequest{Label: "sim phone"}, &phone)
	if phone.ID == "" {
		t.Fatalf("sim phone: %+v", phone)
	}
	t.Logf("step 2: sim phone %s whitelisted", phone.ID)

	enroll := func(kind, label string, ringID *int, adapter *model.Adapter) *model.SimNodeResponse {
		var node model.SimNodeResponse
		req := model.SimEnrollRequest{
			Kind:    kind,
			Label:   label,
			PhoneID: phone.ID,
			RingID:  ringID,
			Adapter: adapter,
		}
		if kind == model.KindDevice {
			req.DeviceType = "light"
		}
		post("/ui-api/sim/enroll", req, &node)
		return &node
	}

	// Step 3: enroll device + rx + edge + ring (ring stays pending).
	dev := enroll(model.KindDevice, "Hallway lamp", nil, &model.Adapter{Driver: "wiz", Address: "192.168.1.50"})
	if dev.DeviceType != "light" || dev.Position == nil {
		t.Fatalf("sim device meta: %+v", dev)
	}
	if v, ok := dev.State["power"].BoolVal(); !ok || v {
		t.Fatalf("sim device initial power: %v ok=%v", dev.State["power"].Display(), ok)
	}
	t.Logf("step 3a: sim light placed at %+v with advertised state", *dev.Position)
	rx := enroll(model.KindRx, "Hallway rx", nil, nil)
	edge := enroll(model.KindEdge, "Hallway edge", nil, nil)
	ringID := 7
	ring := enroll(model.KindRing, "Alice ring 1", &ringID, nil)
	if ring.Status != model.StatusPending {
		t.Fatalf("ring after enroll: status=%s want pending", ring.Status)
	}
	t.Logf("step 3: enrolled device=%d rx=%d edge=%d ring=%d (pending)",
		dev.WorkloadID, rx.WorkloadID, edge.WorkloadID, ring.WorkloadID)

	// Step 4: link rx -> device with on_select toggle.
	onSelect := model.ActionToggle
	post("/ui-api/sim/link", model.SimLinkRequest{
		RxID:           rx.WorkloadID,
		DeviceID:       dev.WorkloadID,
		OnSelectAction: &onSelect,
	}, nil)
	t.Log("step 4: rx linked, on_select=toggle")

	// Step 5: connect edge (reports link stats + completes ring lease proof).
	var edgeConn model.SimConnectResponse
	post("/ui-api/sim/edge/connect", model.SimConnectRequest{
		WorkloadID: edge.WorkloadID, RingID: ring.WorkloadID}, &edgeConn)
	if !edgeConn.Connected || edgeConn.LeaseID == "" {
		t.Fatalf("edge connect: %+v", edgeConn)
	}
	t.Logf("step 5: edge connected, ring lease active lease_id=%s", edgeConn.LeaseID)

	// Step 6: connect rx and run ir_select bind.
	post("/ui-api/sim/rx/connect", model.SimConnectRequest{WorkloadID: rx.WorkloadID}, nil)
	var sel model.RxSelectResponse
	post("/ui-api/sim/rx/select", model.SimSelectRequest{
		RxID: rx.WorkloadID, RingID: ring.WorkloadID}, &sel)
	if sel.Status != model.StatusBound || sel.DeviceID != dev.WorkloadID {
		t.Fatalf("select: %+v", sel)
	}
	if device.State != "on" {
		t.Fatalf("on_select toggle at bind: state=%q", device.State)
	}
	t.Logf("step 6: bound session=%s device=%d (on_select executed)", sel.SessionID, sel.DeviceID)

	// Step 7: bound command through the ring/edge (toggle off).
	var cmd model.CommandResultFrame
	post("/ui-api/sim/ring/command", model.SimCommandRequest{
		RingID: ring.WorkloadID, Action: model.ActionToggle}, &cmd)
	if cmd.Status != model.StatusAuthorized {
		t.Fatalf("command: %+v", cmd)
	}
	if device.State != "off" {
		t.Fatalf("after toggle off: state=%q", device.State)
	}
	t.Log("step 7: command authorized, device toggled off — flow complete")

	// Step 8: command effect is mirrored into the advertised workload state,
	// and out-of-range state patches are rejected by schema validation.
	var nodes model.ListSimNodesResponse
	{
		resp, err := httpc.Get(ts.URL + "/ui-api/sim/nodes")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if err := json.NewDecoder(resp.Body).Decode(&nodes); err != nil {
			t.Fatal(err)
		}
	}
	found := false
	for _, n := range nodes.Nodes {
		if n.Kind == model.KindDevice && n.WorkloadID == dev.WorkloadID {
			found = true
			if v, ok := n.State["power"].BoolVal(); !ok || !v {
				t.Fatalf("device state after toggle command: power=%q", n.State["power"].Display())
			}
			t.Logf("step 8: workload state mirrored power=true position=%+v", *n.Position)
		}
	}
	if !found {
		t.Fatal("sim device missing from nodes")
	}
	badReq, _ := http.NewRequest(http.MethodPatch,
		ts.URL+"/v1/admin/workloads/device/1",
		bytes.NewBufferString(`{"state":{"brightness":150}}`))
	badReq.Header.Set("Content-Type", "application/json")
	badReq.Header.Set("Authorization", "Bearer "+testAdmin)
	badResp, err := httpc.Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = badResp.Body.Close() }()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("out-of-range brightness: status=%d want 400", badResp.StatusCode)
	}
	t.Log("step 8: out-of-range state rejected (400)")
}
