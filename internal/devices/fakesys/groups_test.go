package fakesys

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func gdo(t *testing.T, method, u, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, u, strings.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var v map[string]any
	_ = json.Unmarshal(b, &v)
	return res.StatusCode, v
}

// The groups: the types take the thermostats; a group is created with its device on
// VirtualDevices and its names, renamed where the names are still the generated ones, and
// deleted with them; what the real API refuses the fake refuses.
func TestGroups(t *testing.T) {
	sys, srv := world(t, Options{})
	base := srv.URL + "/api/system/v1/groups"
	sys.SeedGroup("Seed", "hmip.heating.group", "INT0000009")
	_, types := gdo(t, "GET", base+"/types", "")
	if b, _ := json.Marshal(types); !strings.Contains(string(b), `"id":"LAB0000001"`) || !strings.Contains(string(b), `"HomeMatic.heating"`) {
		t.Fatalf("%s", b)
	}
	// occulited's order: the body, its shape, the type hmipserver offers, then hmipserver's save
	for body, want := range map[string]string{
		`{`: "422 invalid-body", `{"name":"x","type":"HomeMatic.heating","extra":1}`: "422 invalid-body",
		`{"type":"HomeMatic.heating"}`: "422 invalid", `{"name":"x","type":"nope"}`: "422 invalid",
		`{"name":" ","type":"HomeMatic.heating"}`: "422 invalid", `{"name":"x"}`: "422 invalid",
		`{"name":"x","type":"HomeMatic.heating","members":["a\"b"]}`:       "422 invalid",
		`{"name":"x","type":"HomeMatic.heating","members":["LAB0000002"]}`: "502 hmipserver",
	} {
		if code, v := gdo(t, "POST", base, body); fmt.Sprintf("%d %v", code, v["error"]) != want {
			t.Errorf("%s: %d %v, want %s", body, code, v, want)
		}
	}
	code, g := gdo(t, "POST", base, `{"name":" Bad ","type":"HomeMatic.heating","members":["LAB0000001"]}`)
	if code != 200 || g["device"] != "INT0000002" || g["name"] != "Bad" || len(g["members"].([]any)) != 1 || len(g["devices_to_configure"].([]any)) != 1 {
		t.Fatalf("%d %v", code, g)
	}
	for _, ref := range []string{"INT0000002", "INT0000002:1", "INT0000002:5"} {
		if o, _ := sys.Meta.Object("VirtualDevices." + ref); o.Name != "Bad "+ref {
			t.Fatalf("%s: %+v", ref, o)
		}
	}
	// a member another group holds: hmipserver refuses, and nothing is left behind
	if code, _ := gdo(t, "POST", base, `{"name":"Zwei","type":"HomeMatic.heating","members":["LAB0000001"]}`); code != 502 {
		t.Fatal(code)
	}
	_, list := gdo(t, "GET", base, "")
	if len(list["groups"].([]any)) != 2 {
		t.Fatalf("%v", list)
	}
	// a channel the user named keeps its name
	sys.Meta.SetObject("VirtualDevices.INT0000002:0", "Mine")
	if code, g := gdo(t, "PUT", base+"/2", `{"name":"Bad oben","forbid_single_operation":true,"members":[]}`); code != 200 || g["name"] != "Bad oben" || g["forbid_single_operation"] != true {
		t.Fatalf("%d %v", code, g)
	}
	if o, _ := sys.Meta.Object("VirtualDevices.INT0000002"); o.Name != "Bad oben INT0000002" {
		t.Fatalf("%+v", o)
	}
	if o, _ := sys.Meta.Object("VirtualDevices.INT0000002:0"); o.Name != "Mine" {
		t.Fatalf("%+v", o)
	}
	for _, c := range []struct{ method, path, body string }{{"GET", "/7", ""}, {"PUT", "/7", "{}"}, {"DELETE", "/7", ""}} {
		if code, _ := gdo(t, c.method, base+c.path, c.body); code != 404 {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
	}
	if code, _ := gdo(t, "PUT", base+"/2", `{`); code != 422 {
		t.Fatal(code)
	}
	if code, _ := gdo(t, "PUT", base+"/2", `{"members":["LAB0000002"]}`); code != 502 {
		t.Fatal(code)
	}
	if code, _ := gdo(t, "PUT", base+"/2", `{"type":"nope"}`); code != 502 {
		t.Fatal(code)
	}
	// a body that leaves everything out keeps the group; members given back are pending again
	if code, g := gdo(t, "PUT", base+"/2", `{"members":["LAB0000001"]}`); code != 200 || g["name"] != "Bad oben" || len(g["devices_to_configure"].([]any)) != 1 {
		t.Fatalf("%d %v", code, g)
	}
	if code, g := gdo(t, "PUT", base+"/2", `{}`); code != 200 || len(g["members"].([]any)) != 1 || len(g["devices_to_configure"].([]any)) != 0 {
		t.Fatalf("%d %v", code, g)
	}
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		if code, _ := gdo(t, m, base+"/x", "{}"); code != 400 {
			t.Errorf("%s a non-numeric id: %d", m, code)
		}
	}
	if code, g := gdo(t, "GET", base+"/1", ""); code != 200 || g["name"] != "Seed" {
		t.Fatalf("%d %v", code, g)
	}
	if code, d := gdo(t, "DELETE", base+"/2", ""); code != 200 || d["deleted"] != float64(2) {
		t.Fatalf("%d %v", code, d)
	}
	if _, ok := sys.Meta.Object("VirtualDevices.INT0000002"); ok {
		t.Fatal("the names stay")
	}
	sys.Meta.DeleteObject("VirtualDevices.nothing")
	// the simulator's group device is gone: deleting again fails
	sys.SeedGroup("Ghost", "hmip.heating.group", "INT0000077", "X")
	if code, _ := gdo(t, "DELETE", base+"/2", ""); code != 502 {
		t.Fatal(code)
	}
}

// A system without the groups' API answers 501 on every route, as occulited does.
func TestNoGroups(t *testing.T) {
	_, srv := world(t, Options{NoGroups: true})
	base := srv.URL + "/api/system/v1/groups"
	for _, c := range []struct{ method, path string }{{"GET", ""}, {"GET", "/types"}, {"GET", "/1"}, {"POST", ""}, {"PUT", "/1"}, {"DELETE", "/1"}} {
		if code, v := gdo(t, c.method, base+c.path, "{}"); code != 501 || v["error"] != "unsupported" {
			t.Errorf("%s %s: %d %v", c.method, c.path, code, v)
		}
	}
}
