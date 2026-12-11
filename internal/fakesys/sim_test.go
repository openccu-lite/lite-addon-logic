package fakesys

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// The fake system with hm-simulator behind it: the doors the direct-link specs use. Skipped where
// the simulator is not installed (npm ci in ui/ installs it).

func TestSimulator(t *testing.T) {
	script, err := FindSimulator(".")
	if errors.Is(err, ErrNoSimulator) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	sim, err := StartSim(ctx, SimOptions{Script: script})
	if err != nil {
		t.Fatal(err)
	}
	defer sim.Close()
	if got := sim.Interfaces(); !strings.HasSuffix(got["VirtualDevices"], "/groups") || got["HmIP-RF"] == "" {
		t.Errorf("interfaces %v", got)
	}
	s := newFake(t)
	if err := s.UseSim(ctx, sim, sim.Devices); err != nil {
		t.Fatal(err)
	}
	if err := s.SeedLinks(ctx); err != nil {
		t.Fatal(err)
	}
	if s.Lite.Interfaces[0] != "HmIP-RF" || len(s.Lite.Devices["HmIP-RF"]) == 0 || len(s.Lite.State) == 0 {
		t.Fatalf("interfaces %v, %d devices, %d states", s.Lite.Interfaces, len(s.Lite.Devices["HmIP-RF"]), len(s.Lite.State))
	}
	pending := false
	for _, e := range s.Lite.State {
		if e["address"] == "00000000000009:0" && e["datapoint"] == "CONFIG_PENDING" {
			pending = e["value"] == true
		}
	}
	if !pending {
		t.Error("the office's wall switch is not pending")
	}
	h := s.Handler()

	for _, c := range []struct {
		name, path, body string
		code             int
		want             string
	}{
		{"a call", "/dev/sim/HmIP-RF/getParamset", `["00000000000014:3","MASTER"]`, 200, `"LOGIC_COMBINATION":2`},
		{"no parameters", "/dev/sim/HmIP-RF/listDevices", "", 200, `"00000000000014"`},
		{"init is not remote", "/dev/sim/HmIP-RF/init", `["http://x","y"]`, 502, "not available remotely"},
		{"a fault", "/dev/sim/HmIP-RF/getParamset", `["NOPE:1","MASTER"]`, 502, `"code"`},
		{"no such interface", "/dev/sim/VirtualDevices/listDevices", "", 404, "no simulator"},
		{"a scenario", "/dev/scenario/clearFaults", "", 200, ""},
		{"an unknown scenario", "/dev/scenario/nope", "[]", 0, ""},
	} {
		code, body := call(t, h, "POST", c.path, c.body)
		if (c.code != 0 && code != c.code) || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d %s", c.name, code, body)
		}
	}

	// a link that changes sends updateDevice with hint 1
	before := s.Lite.EventID
	if code, body := call(t, h, "POST", "/dev/sim/HmIP-RF/addLink", `["00000000000011:1","00000000000006:3","t","t"]`); code != 200 {
		t.Fatalf("addLink: %d %s", code, body)
	}
	if s.Lite.EventID == before {
		t.Error("no updateDevice after addLink")
	}
	// over lite-rpc: the simulator answers, a late call is carried out and answered with a timeout
	if out := rpc(t, h, "HmIP-RF", "getLinks", "00000000000011:1", 0); out["error"] != nil {
		t.Errorf("getLinks: %v", out)
	}
	call(t, h, "POST", "/dev/late", `{"iface":"HmIP-RF","method":"removeLink","times":1}`)
	if e, _ := rpc(t, h, "HmIP-RF", "removeLink", "00000000000011:1", "00000000000006:3")["error"].(map[string]any); e == nil || !strings.Contains(e["message"].(string), "timeout") {
		t.Errorf("removeLink late: %v", e)
	}
	if out := rpc(t, h, "HmIP-RF", "nope"); out["error"] == nil {
		t.Errorf("an unknown method answered %v", out)
	}

	// a setValue of a virtual receiver's LEVEL is recorded and goes on to the simulator
	var receiver string
	for _, d := range s.Lite.Devices["HmIP-RF"] {
		if typ, _ := d["TYPE"].(string); strings.HasSuffix(typ, "_VIRTUAL_RECEIVER") {
			if a := d["ADDRESS"].(string); s.virtualReceiver("HmIP-RF", a) {
				receiver = a
				break
			}
		}
	}
	if receiver == "" {
		t.Fatal("no virtual receiver")
	}
	if s.virtualReceiver("HmIP-RF", "NOPE:1") {
		t.Error("an unknown channel is a virtual receiver")
	}
	rpc(t, h, "HmIP-RF", "setValue", receiver, "STATE", true)
	if w := s.Writes(); len(w) != 1 || w[0].Address != receiver {
		t.Errorf("writes %v", w)
	}

	if _, err := sim.Scenario(ctx, "clearFaults"); err != nil {
		t.Fatalf("scenario: %v", err)
	}
	if _, err := sim.Scenario(ctx, "nope"); err == nil {
		t.Error("an unknown scenario answered")
	}
	if _, err := sim.Scenario(ctx, "x", func() {}); err == nil {
		t.Error("an argument JSON cannot carry")
	}

	if err := sim.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sim.Done():
	default:
		t.Error("not ended")
	}
	if err := sim.Close(); err != nil {
		t.Error(err)
	}
	if _, err := sim.Scenario(ctx, "clearFaults"); err == nil {
		t.Error("a scenario after the end answered")
	}
}

func TestStartSimFails(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		o    SimOptions
	}{
		{"no node", SimOptions{Node: "/nonexistent/node", Script: "x.js"}},
		// a program that says no ports
		{"no ports", SimOptions{Node: "/bin/echo", Script: "x.js"}},
		// a program that says nothing in time
		{"too slow", SimOptions{Node: "/bin/sleep", Script: "5", Timeout: 100 * time.Millisecond}},
	} {
		if _, err := StartSim(ctx, c.o); err == nil {
			t.Errorf("%s: started", c.name)
		}
	}
}
