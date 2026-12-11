package fakesys

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func getJSON(t *testing.T, url string, v any) int {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if v != nil {
		_ = json.NewDecoder(res.Body).Decode(v)
	}
	return res.StatusCode
}

// GET /state: the maintenance channels' values as the processes have them, filtered, with the
// stream's position.
func TestState(t *testing.T) {
	_, srv := world(t, Options{Watch: -1})
	ctx := context.Background()
	if _, err := sim.Scenario(ctx, "setLowBattery", "hmip", "00000000000004", true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = sim.Scenario(ctx, "setLowBattery", "hmip", "00000000000004", false) })
	type entry struct {
		Interface, Address, Datapoint string
		Value                         any
	}
	var page struct {
		Entries []entry `json:"entries"`
		Total   int     `json:"total"`
		EventID string  `json:"event_id"`
	}
	if code := getJSON(t, srv.URL+"/api/rpc/v1/state?interface=HmIP-RF&datapoint=LOW_BAT,UNREACH&address=00000000000004", &page); code != 200 {
		t.Fatal(code)
	}
	if page.Total != 2 || page.EventID == "" {
		t.Fatalf("state %+v", page)
	}
	for _, e := range page.Entries {
		if e.Address != "00000000000004:0" || (e.Datapoint == "LOW_BAT" && e.Value != true) {
			t.Fatalf("entry %+v", e)
		}
	}
	// every interface, every device
	if getJSON(t, srv.URL+"/api/rpc/v1/state", &page); page.Total < 20 {
		t.Fatalf("everything: %d", page.Total)
	}
	// an interface that is down is left out
	if _, err := sim.Scenario(ctx, "stopInterface", "wired"); err != nil {
		t.Fatal(err)
	}
	rpc(t, srv.URL, "BidCos-Wired", `{"jsonrpc":"2.0","id":1,"method":"listDevices","params":[]}`)
	if getJSON(t, srv.URL+"/api/rpc/v1/state?interface=BidCos-Wired", &page); page.Total != 0 {
		t.Fatalf("a process that is down: %d", page.Total)
	}
	if _, err := sim.Scenario(ctx, "startInterface", "wired"); err != nil {
		t.Fatal(err)
	}
	if getJSON(t, srv.URL+"/api/rpc/v1/state?address=NOPE", &page); page.Total != 0 {
		t.Fatalf("an address nobody has: %d", page.Total)
	}
}

// The watch: a process that stops is an `interface down` on the stream, its return `up` once
// the registration is made again - and its events come again.
func TestWatch(t *testing.T) {
	_, srv := world(t, Options{Watch: 50 * time.Millisecond})
	ctx := context.Background()
	st := open(t, srv.URL+"/api/rpc/v1/events?type=interface&interface=BidCos-Wired")
	st.next(t, "hello")
	if _, err := sim.Scenario(ctx, "stopInterface", "wired"); err != nil {
		t.Fatal(err)
	}
	if m := st.next(t, "interface"); !strings.Contains(m.data, `"state":"down"`) {
		t.Fatalf("down: %s", m.data)
	}
	if _, err := sim.Scenario(ctx, "startInterface", "wired"); err != nil {
		t.Fatal(err)
	}
	if m := st.next(t, "interface"); !strings.Contains(m.data, `"state":"up"`) {
		t.Fatalf("up: %s", m.data)
	}
}

// The catalogue: DEVDB.tcl, the description files, a picture for every path it names.
func TestCatalog(t *testing.T) {
	_, srv := world(t, Options{Watch: -1})
	get := func(path string) (int, string, string) {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header.Get("Content-Type"), string(b)
	}
	if code, _, body := get("/config/devdescr/DEVDB.tcl"); code != 200 || !strings.Contains(body, "array set DEV_PATHS") {
		t.Fatalf("DEVDB %d", code)
	}
	for _, lang := range []string{"de", "en"} {
		if code, _, body := get("/webui/js/lang/" + lang + "/translate.lang.deviceDescription.js"); code != 200 || !strings.Contains(body, `"HmIP-BBL"`) {
			t.Fatalf("%s %d", lang, code)
		}
	}
	code, ct, body := get("/config/img/devices/250/4_hmip-bbl.png")
	if code != 200 || ct != "image/png" || !strings.HasPrefix(body, "\x89PNG") {
		t.Fatalf("picture %d %s", code, ct)
	}
	// what is none of them is fakelite's
	if code, _, _ := get("/config/img/devices/250/../x.png"); code == 200 {
		t.Fatal("a path out of the pictures")
	}
}

// The heating group goes into VirtualDevices.
func TestHeatingGroup(t *testing.T) {
	s, _ := world(t, Options{Watch: -1})
	ctx := context.Background()
	if _, err := sim.Scenario(ctx, "addDevice", append([]any{"virtual"}, HeatingGroup("INT0000009")...)...); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = sim.Scenario(ctx, "removeDevice", "virtual", "INT0000009") })
	res, rerr := s.Call(ctx, "VirtualDevices", "listDevices")
	if rerr != nil || !strings.Contains(string(res), `"HmIP-HEATING"`) {
		t.Fatalf("%s %v", res, rerr)
	}
}
