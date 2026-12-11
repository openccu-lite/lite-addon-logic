package fakesys

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, u, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, u, strings.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

type fwView struct {
	Enabled   bool           `json:"enabled"`
	Running   *bool          `json:"running"`
	Transfers map[string]int `json:"transfers"`
	Deployed  []any          `json:"deployed"`
	Devices   []struct {
		UpdateAvailable bool            `json:"update_available"`
		NotListed       bool            `json:"not_listed"`
		Interface       string          `json:"interface"`
		Address         string          `json:"address"`
		UpdateState     string          `json:"update_state"`
		Available       string          `json:"available_firmware"`
		Updatable       *bool           `json:"updatable"`
		Latest          string          `json:"latest"`
		Transfer        json.RawMessage `json:"transfer"`
	} `json:"devices"`
}

func readFirmware(t *testing.T, base string) map[string]int {
	t.Helper()
	res, err := http.Get(base + "/api/system/v1/firmware")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var v fwView
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil || !v.Enabled {
		t.Fatal(err)
	}
	out := map[string]int{}
	for i, d := range v.Devices {
		out[d.Interface+"/"+d.Address] = i
	}
	fwLast = v
	return out
}

var fwLast fwView

// A test sets a device's update state, transfer and eQ-3's version: the firmware route and the
// interface's descriptions say it, the stream sends it; installFirmware ends it. The radio's load
// is set the same way.
func TestFirmware(t *testing.T) {
	_, srv := world(t, Options{})
	st := open(t, srv.URL+"/api/rpc/v1/events")
	scenario(t, srv.URL, "offerFirmware", `["hmip","00000000000006","2.9.0"]`)
	scenario(t, srv.URL, "offerFirmware", `["rfd","LAB0000002","2.9"]`)
	if code, _ := put(t, srv.URL+"/dev/firmware/HmIP-RF/00000000000006", `{"update_state":"DELIVER_FIRMWARE_IMAGE","transfer":{"state":"running","percent":30,"eta_seconds":600},"latest":"2.9.0"}`); code != 200 {
		t.Fatal(code)
	}
	m := st.next(t, "firmware")
	if !strings.Contains(m.data, `"update_state":"DELIVER_FIRMWARE_IMAGE"`) || !strings.Contains(m.data, `"percent":30`) {
		t.Fatalf("%+v", m)
	}
	idx := readFirmware(t, srv.URL)
	h := fwLast.Devices[idx["HmIP-RF/00000000000006"]]
	if h.UpdateState != "DELIVER_FIRMWARE_IMAGE" || h.Latest != "2.9.0" || !strings.Contains(string(h.Transfer), `"percent":30`) || h.Available != "2.9.0" || h.Updatable == nil || !*h.Updatable {
		t.Fatalf("%+v", h)
	}
	if b := fwLast.Devices[idx["BidCos-RF/LAB0000002"]]; b.Available != "2.9" || b.Transfer != nil || !b.UpdateAvailable {
		t.Fatalf("%+v", b)
	}
	// occulited's fields: the update offered, the transfers counted, the run's parts
	if !h.UpdateAvailable || fwLast.Running == nil || fwLast.Deployed == nil || fwLast.Transfers["running"] != 1 {
		t.Fatalf("%+v %+v", h, fwLast)
	}
	// the description says it too
	out := rpc(t, srv.URL, "HmIP-RF", `{"method":"getDeviceDescription","params":["00000000000006"]}`)
	if r, _ := out["result"].(map[string]any); r["FIRMWARE_UPDATE_STATE"] != "DELIVER_FIRMWARE_IMAGE" {
		t.Fatalf("%v", out)
	}
	// ready: the transfer done; a message without a transfer
	put(t, srv.URL+"/dev/firmware/HmIP-RF/00000000000006", `{"update_state":"READY_FOR_UPDATE"}`)
	if m := st.next(t, "firmware"); strings.Contains(m.data, "transfer") {
		t.Fatalf("%+v", m)
	}
	// installFirmware ends what the test set: the simulator's states follow
	if out := rpc(t, srv.URL, "HmIP-RF", `{"method":"installFirmware","params":["00000000000006"]}`); out["error"] != nil {
		t.Fatalf("%v", out)
	}
	out = rpc(t, srv.URL, "HmIP-RF", `{"method":"getDeviceDescription","params":["00000000000006"]}`)
	if r, _ := out["result"].(map[string]any); r["FIRMWARE_UPDATE_STATE"] == "READY_FOR_UPDATE" {
		t.Fatalf("%v", out)
	}
	// and the system says the new state, as its live read does
	if m := st.next(t, "firmware"); !strings.Contains(m.data, `"address":"00000000000006"`) || strings.Contains(m.data, "READY_FOR_UPDATE") {
		t.Fatalf("%+v", m)
	}
	// eQ-3's newer version is an update; a type not in eQ-3's list is said; a device that cannot
	// be updated over the air has neither
	put(t, srv.URL+"/dev/firmware/HmIP-RF/00000000000004", `{"latest":"99.0"}`)
	put(t, srv.URL+"/dev/firmware/BidCos-RF/LAB0000003", `{"latest":"99.0","not_listed":true}`)
	idx = readFirmware(t, srv.URL)
	if d := fwLast.Devices[idx["HmIP-RF/00000000000004"]]; !d.UpdateAvailable || d.Latest != "99.0" {
		t.Fatalf("%+v", d)
	}
	if d := fwLast.Devices[idx["BidCos-RF/LAB0000003"]]; d.UpdateAvailable || d.Latest != "" || d.NotListed || d.Updatable == nil || *d.Updatable {
		t.Fatalf("not updatable over the air: %+v", d)
	}
	// a body that is no JSON
	if code, _ := put(t, srv.URL+"/dev/firmware/HmIP-RF/X", `{`); code != 400 {
		t.Fatal(code)
	}
	// the radio's load
	get := func() string {
		res, err := http.Get(srv.URL + "/api/system/v1/radio/health")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	if b := get(); !strings.Contains(b, `"busy":false`) {
		t.Fatal(b)
	}
	put(t, srv.URL+"/dev/radio-busy/HmIP-RF", "")
	if b := get(); !strings.Contains(b, `"busy":true`) || !strings.Contains(b, `"busy_interface":"HmIP-RF"`) {
		t.Fatal(b)
	}
	put(t, srv.URL+"/dev/radio-busy/none", "")
	if b := get(); !strings.Contains(b, `"busy":false`) {
		t.Fatal(b)
	}
}

func TestPatchFirmware(t *testing.T) {
	s := &System{}
	s.fw.devices = map[string]*fwState{"HmIP-RF/A": {UpdateState: "READY_FOR_UPDATE"}}
	if got := string(s.patchFirmware("HmIP-RF", "listDevices", nil, json.RawMessage(`{`))); got != "{" {
		t.Fatal(got)
	}
	if got := string(s.patchFirmware("HmIP-RF", "getDeviceDescription", nil, json.RawMessage(`null`))); got != "null" {
		t.Fatal(got)
	}
	if got := string(s.patchFirmware("HmIP-RF", "listDevices", nil, json.RawMessage(`[{"ADDRESS":"A"},{"ADDRESS":"B"}]`))); got != `[{"ADDRESS":"A","FIRMWARE_UPDATE_STATE":"READY_FOR_UPDATE"},{"ADDRESS":"B"}]` {
		t.Fatal(got)
	}
	if got := string(s.patchFirmware("HmIP-RF", "ping", nil, json.RawMessage(`true`))); got != "true" {
		t.Fatal(got)
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"1.10", "1.9", 1}, {"1.4.0", "1.4", 0}, {"2.2.4", "2.9.0", -1}, {"1.0a", "1.0b", -1}, {"1.0", "1.0.1", -1}} {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("%s %s: %d", c.a, c.b, got)
		}
	}
	devs := []map[string]any{
		{"transfer": json.RawMessage(`{"state":"interrupted"}`)}, {"transfer": json.RawMessage(`{"state":"paused"}`)},
		{"update_state": "NEW_FIRMWARE_AVAILABLE"}, {"update_state": "READY_FOR_UPDATE"}, {"update_state": "PERFORMING_UPDATE"}, {},
	}
	if c := countTransfers(devs); c["interrupted"] != 1 || c["running"] != 1 || c["queued"] != 1 || c["ready"] != 1 || c["installing"] != 1 {
		t.Fatal(c)
	}
}

// The firmware messages are throttled per device as occulited's notifier does: one at once, the
// newest of those inside the window when it ends.
func TestFirmwareThrottle(t *testing.T) {
	_, srv := world(t, Options{NotifyEvery: 300 * time.Millisecond})
	st := open(t, srv.URL+"/api/rpc/v1/events")
	u := srv.URL + "/dev/firmware/HmIP-RF/00000000000006"
	put(t, u, `{"update_state":"DELIVER_FIRMWARE_IMAGE","transfer":{"state":"running","percent":10}}`)
	start := time.Now()
	if m := st.next(t, "firmware"); !strings.Contains(m.data, `"percent":10`) {
		t.Fatalf("%+v", m)
	}
	put(t, u, `{"update_state":"DELIVER_FIRMWARE_IMAGE","transfer":{"state":"running","percent":20}}`)
	put(t, u, `{"update_state":"DELIVER_FIRMWARE_IMAGE","transfer":{"state":"running","percent":30}}`)
	m := st.next(t, "firmware")
	if !strings.Contains(m.data, `"percent":30`) || time.Since(start) < 250*time.Millisecond {
		t.Fatalf("%+v after %v", m, time.Since(start))
	}
}
