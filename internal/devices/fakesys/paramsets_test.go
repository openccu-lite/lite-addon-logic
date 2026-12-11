package fakesys

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestParamsetsFor(t *testing.T) {
	_, srv := world(t, Options{})
	post := func(iface, body string) (int, map[string]json.RawMessage) {
		res, err := http.Post(srv.URL+"/api/rpc/v1/paramsets/"+iface, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		var out map[string]json.RawMessage
		_ = json.Unmarshal(b, &out)
		return res.StatusCode, out
	}
	code, out := post("HmIP-RF", `{"addresses":["00000000000004","00000000000004:1","00000000000004:2","NOPE"],"paramset":"MASTER"}`)
	if code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	var keys map[string]string
	var sets map[string]map[string]any
	var errs map[string]string
	_ = json.Unmarshal(out["keys"], &keys)
	_ = json.Unmarshal(out["paramsets"], &sets)
	_ = json.Unmarshal(out["errors"], &errs)
	// two channels of one type share their key, as in the system's cache
	if keys["00000000000004:1"] != keys["00000000000004:2"] || !strings.HasSuffix(keys["00000000000004:1"], "/KEY_TRANSCEIVER/MASTER") || !strings.HasPrefix(keys["00000000000004"], "HmIP-RF/HmIP-BBL/") {
		t.Fatalf("keys %v", keys)
	}
	if _, ok := sets[keys["00000000000004:1"]]["LONG_PRESS_TIME"]; !ok || errs["NOPE"] == "" {
		t.Fatalf("sets %v errs %v", sets, errs)
	}
	// VALUES by default; a group without a description; a bad request; an unknown interface
	if code, out := post("HmIP-RF", `{"addresses":["00000000000004:1"]}`); code != 200 || !strings.Contains(string(out["keys"]), "/VALUES") {
		t.Fatalf("values %d %s", code, out["keys"])
	}
	if _, out := post("VirtualDevices", `{"addresses":["INT0000001:1"],"paramset":"MASTER"}`); !strings.Contains(string(out["errors"]), "INT0000001:1") && len(out["keys"]) > 2 {
		t.Fatalf("group %v", out)
	}
	if code, _ := post("HmIP-RF", `{"addresses":[]}`); code != 400 {
		t.Fatalf("empty %d", code)
	}
	if code, _ := post("Nope", `{"addresses":["x"]}`); code != 404 {
		t.Fatalf("unknown interface %d", code)
	}
}
