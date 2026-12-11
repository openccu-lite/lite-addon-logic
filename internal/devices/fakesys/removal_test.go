package fakesys

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// copyDevice adds a copy of a simulated device under another address (with its channels).
func copyDevice(t *testing.T, s *System, from, to string) {
	t.Helper()
	all, rerr := s.Call(context.Background(), "BidCos-RF", "listDevices")
	if rerr != nil {
		t.Fatal(rerr)
	}
	var descs []map[string]any
	_ = json.Unmarshal(all, &descs)
	args := []any{"rfd"}
	for _, d := range descs {
		a, _ := d["ADDRESS"].(string)
		if a != from && !strings.HasPrefix(a, from+":") {
			continue
		}
		c := map[string]any{}
		for k, v := range d {
			c[k] = v
		}
		c["ADDRESS"] = strings.Replace(a, from, to, 1)
		if p, _ := d["PARENT"].(string); p != "" {
			c["PARENT"] = to
		}
		if ch, ok := d["CHILDREN"].([]any); ok {
			out := []any{}
			for _, x := range ch {
				out = append(out, strings.Replace(x.(string), from, to, 1))
			}
			c["CHILDREN"] = out
		}
		args = append(args, c)
	}
	if _, err := sim.Scenario(context.Background(), "addDevice", args...); err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal(what)
}

func TestMetadataFollowsDeleteAndReplace(t *testing.T) {
	s, srv := world(t, Options{})
	copyDevice(t, s, "LAB0000002", "RPL0000001")
	copyDevice(t, s, "LAB0000002", "RPL0000002")
	t.Cleanup(func() {
		for _, a := range []string{"RPL0000001", "RPL0000002"} {
			_, _ = sim.Scenario(context.Background(), "removeDevice", "rfd", a)
		}
	})
	s.Meta.SetObject("BidCos-RF.RPL0000001", "Alte Steckdose", "room/flur")
	s.Meta.SetObject("BidCos-RF.RPL0000001:1", "Alte Steckdose:1")
	s.Meta.SetObject("BidCos-RF.RPL0000002", "")
	if _, err := sim.Scenario(context.Background(), "setReachable", "rfd", "RPL0000001", false); err != nil {
		t.Fatal(err)
	}
	// the exchange: the old device's names and rooms go to the new one, nothing is left behind
	if e := rpc(t, srv.URL, "BidCos-RF", `{"jsonrpc":"2.0","id":1,"method":"replaceDevice","params":["RPL0000001","RPL0000002"]}`)["error"]; e != nil {
		t.Fatalf("replaceDevice: %v", e)
	}
	if o, ok := s.Meta.Object("BidCos-RF.RPL0000002"); !ok || o.Name != "Alte Steckdose" || len(o.Enums) != 1 {
		t.Fatalf("moved: %+v", o)
	}
	if o, ok := s.Meta.Object("BidCos-RF.RPL0000002:1"); !ok || o.Name != "Alte Steckdose:1" {
		t.Fatalf("the channel moved: %+v", o)
	}
	time.Sleep(200 * time.Millisecond)
	if _, ok := s.Meta.Object("BidCos-RF.RPL0000001"); ok {
		t.Fatal("the old object stayed")
	}
	if _, ok := s.Meta.Object("BidCos-RF.RPL0000002"); !ok {
		t.Fatal("the old device's deleteDevices took the moved names")
	}
	// a delete: the device's metadata goes with it
	if e := rpc(t, srv.URL, "BidCos-RF", `{"jsonrpc":"2.0","id":1,"method":"deleteDevice","params":["RPL0000002",1]}`)["error"]; e != nil {
		t.Fatalf("deleteDevice: %v", e)
	}
	eventually(t, "the names of a deleted device go", func() bool {
		_, a := s.Meta.Object("BidCos-RF.RPL0000002")
		_, b := s.Meta.Object("BidCos-RF.RPL0000002:1")
		return !a && !b
	})
	// a failed exchange moves nothing
	s.Meta.SetObject("BidCos-RF.LAB0000003", "Kontakt")
	if e := rpc(t, srv.URL, "BidCos-RF", `{"jsonrpc":"2.0","id":1,"method":"replaceDevice","params":["LAB0000003","NOPE"]}`)["error"]; e == nil {
		t.Fatal("an exchange with an unknown device")
	}
	if _, ok := s.Meta.Object("BidCos-RF.LAB0000003"); !ok {
		t.Fatal("moved on a failure")
	}
}
