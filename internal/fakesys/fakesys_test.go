package fakesys

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The fake system's own tests: its routes, its recorders and the conversion of lite-rpc's
// JSON-RPC into XML-RPC values. The simulator behind it is in sim_test.go.

// call sends a request to the fake's handler and answers the status and the body.
func call(t *testing.T, h http.Handler, method, path, body string) (int, string) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

// rpc sends a JSON-RPC request to lite-rpc's route and answers its decoded answer.
func rpc(t *testing.T, h http.Handler, iface, method string, params ...any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 7, "method": method, "params": params})
	code, body := call(t, h, "POST", "/api/rpc/v1/json/"+iface, string(b))
	if code != 200 {
		t.Fatalf("%s %s: %d %s", iface, method, code, body)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("%s %s: %v: %s", iface, method, err, body)
	}
	return out
}

func newFake(t *testing.T) *Server {
	t.Helper()
	s := New()
	t.Cleanup(s.Close)
	return s
}

func TestDecodeRequest(t *testing.T) {
	for _, c := range []struct {
		name, body string
		method     string
		params     []any
		err        string
	}{
		{"no params", `{"method":"listDevices","id":1}`, "listDevices", nil, ""},
		{"whole numbers are i4", `{"method":"m","params":[1,-2147483648,2147483647]}`, "m", []any{1, -2147483648, 2147483647}, ""},
		{"a fraction or exponent is a double", `{"method":"m","params":[1.5,1e2]}`, "m", []any{1.5, 100.0}, ""},
		{"double object", `{"method":"m","params":[{"double":1}]}`, "m", []any{1.0}, ""},
		{"struct and array", `{"method":"m","params":[{"A":[1,"x",true,null]}]}`, "m", []any{map[string]any{"A": []any{1, "x", true, nil}}}, ""},
		{"a double object with more keys is a struct", `{"method":"m","params":[{"double":1,"x":2}]}`, "m", []any{map[string]any{"double": 1, "x": 2}}, ""},
		{"outside an i4", `{"method":"m","params":[2147483648]}`, "", nil, "outside an i4"},
		{"below an i4", `{"method":"m","params":[-2147483649]}`, "", nil, "outside an i4"},
		{"outside an i4 in a struct", `{"method":"m","params":[{"a":9999999999}]}`, "", nil, "outside an i4"},
		{"outside an i4 in an array", `{"method":"m","params":[[9999999999]]}`, "", nil, "outside an i4"},
		{"double needs a number", `{"method":"m","params":[{"double":"x"}]}`, "", nil, "needs a number"},
		{"params not an array", `{"method":"m","params":{"a":1}}`, "", nil, "must be an array"},
		{"not JSON", `{`, "", nil, "unexpected EOF"},
	} {
		t.Run(c.name, func(t *testing.T) {
			method, _, params, err := decodeRequest([]byte(c.body))
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("err %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if method != c.method || !reflect.DeepEqual(params, c.params) {
				t.Fatalf("got %q %#v, want %q %#v", method, params, c.method, c.params)
			}
		})
	}
}

func TestPlain(t *testing.T) {
	for _, c := range []struct {
		in, want any
	}{
		{map[string]any{"double": 0.5}, 0.5},
		{map[string]any{"double": 0.5, "x": 1}, map[string]any{"double": 0.5, "x": 1}},
		{map[string]any{"x": 1}, map[string]any{"x": 1}},
		{true, true},
		{"x", "x"},
	} {
		if got := plain(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("plain(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestDescription(t *testing.T) {
	entries, err := descriptions.ReadDir("descriptions")
	if err != nil || len(entries) == 0 {
		t.Fatalf("descriptions: %v %d", err, len(entries))
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".json")
		if d := Description(name); len(d) == 0 {
			t.Errorf("%s: no VALUES", name)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("an unknown description did not panic")
		}
	}()
	Description("nope")
}

func TestSeedDevices(t *testing.T) {
	s := newFake(t)
	s.SeedDevices()
	l := s.Lite
	if !reflect.DeepEqual(l.Interfaces, []string{"HmIP-RF", "BidCos-RF"}) {
		t.Fatalf("interfaces %v", l.Interfaces)
	}
	byAddr := map[string]map[string]any{}
	for _, list := range l.Devices {
		for _, d := range list {
			byAddr[d["ADDRESS"].(string)] = d
		}
	}
	for _, c := range []struct {
		addr, typ string
		children  []string
	}{
		{"000A1B2C3D4E01", "HmIP-BROLL", []string{"000A1B2C3D4E01:0", "000A1B2C3D4E01:1", "000A1B2C3D4E01:2"}},
		// the displays whose channels are not numbered from 0 on
		{"NEQ0000003", "HM-Dis-EP-WM55", []string{"NEQ0000003:0", "NEQ0000003:3"}},
		{"JPDIS00001", "HB-DIS-EP-42BW", []string{"JPDIS00001:0", "JPDIS00001:11"}},
	} {
		d := byAddr[c.addr]
		if d == nil || d["TYPE"] != c.typ || !reflect.DeepEqual(d["CHILDREN"], c.children) {
			t.Errorf("%s: %v", c.addr, d)
		}
		for _, ch := range c.children {
			if byAddr[ch] == nil || byAddr[ch]["PARENT"] != c.addr {
				t.Errorf("%s: channel %s missing", c.addr, ch)
			}
		}
	}
	// every maintenance channel is described, also those of the devices with a form of their own
	for iface, list := range l.Devices {
		for _, d := range list {
			if d["TYPE"] != "MAINTENANCE" {
				continue
			}
			key := iface + "/" + d["PARENT_TYPE"].(string) + "/1.0.0/1/MAINTENANCE/VALUES"
			if l.Paramsets[key] == nil {
				t.Errorf("no description %s", key)
			}
		}
	}
	if l.Paramsets["HmIP-RF/HmIP-ASIR/1.0.0/1/ALARM_SWITCH_VIRTUAL_RECEIVER/VALUES"] == nil {
		t.Error("the siren's description is missing")
	}
	snap, _ := json.Marshal(l.Meta)
	for _, want := range []string{"Rollladen Wohnzimmer", "Infotafel Wohnzimmer Anzeige", "room/kueche", "Gewerke"} {
		if !strings.Contains(string(snap), want) {
			t.Errorf("the metadata lacks %q", want)
		}
	}
}

func TestStatus(t *testing.T) {
	s := newFake(t)
	s.Lite.Interfaces = []string{"HmIP-RF", "BidCos-RF", "VirtualDevices"}
	h := s.Handler()
	type want struct {
		result any
		code   float64 // the fault's code, 0 for a result
	}
	check := func(iface, method string, w want) {
		t.Helper()
		out := rpc(t, h, iface, method)
		if w.code != 0 {
			e, _ := out["error"].(map[string]any)
			if e == nil || e["code"] != w.code {
				t.Errorf("%s %s: %v, want fault %v", iface, method, out, w.code)
			}
			return
		}
		if out["error"] != nil || !reflect.DeepEqual(out["result"], w.result) {
			t.Errorf("%s %s: %v, want %v", iface, method, out, w.result)
		}
	}
	// no status yet: the radio's process does not answer
	check("HmIP-RF", "getServiceMessages", want{code: -32000})
	check("BidCos-RF", "getServiceMessages", want{code: -1})
	check("VirtualDevices", "listBidcosInterfaces", want{code: -32000})

	if code, body := call(t, h, "PUT", "/dev/status", `{"messages":2,"duty_cycle":12.5}`); code != 200 {
		t.Fatalf("PUT /dev/status: %d %s", code, body)
	}
	check("HmIP-RF", "getServiceMessages", want{result: []any{[]any{"FAKE0000000:0", "UNREACH", true}, []any{"FAKE0000001:0", "UNREACH", true}}})
	check("HmIP-RF", "listBidcosInterfaces", want{result: []any{map[string]any{"ADDRESS": "FAKE0000001", "CONNECTED": true, "DEFAULT": true, "DUTY_CYCLE": 12.5, "TYPE": "CCU2"}}})
	if code, _ := call(t, h, "PUT", "/dev/status", `{"messages":0}`); code != 200 {
		t.Fatal(code)
	}
	// rfd answers no messages with an empty string
	check("HmIP-RF", "getServiceMessages", want{result: ""})
	if code, _ := call(t, h, "PUT", "/dev/status", `{`); code != 400 {
		t.Errorf("a broken status: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/dev/status", ""); code != 200 {
		t.Fatal(code)
	}
	check("HmIP-RF", "getServiceMessages", want{code: -32000})

	got := s.StatusCalls()
	if got["HmIP-RF getServiceMessages"] != 4 || got["HmIP-RF listBidcosInterfaces"] != 1 || got["BidCos-RF getServiceMessages"] != 1 {
		t.Errorf("calls %v", got)
	}
	// no interface at all: nobody has the radio
	s.Lite.Interfaces = nil
	if _, _, ok := s.statusAnswer("HmIP-RF", "getServiceMessages"); !ok {
		t.Error("not answered")
	}
}

func TestUsage(t *testing.T) {
	s := newFake(t)
	h := s.Handler()
	for _, c := range []struct {
		name   string
		params []any
		fault  float64
	}{
		{"count", []any{"0001:1", "STATE", 2}, 0},
		{"another", []any{"0002:1", "LEVEL", 1}, 0},
		{"dropped", []any{"0002:1", "LEVEL", 0}, 0},
		{"not a count", []any{"0001:1", "STATE", "x"}, -1},
		{"too few", []any{"0001:1"}, -1},
	} {
		out := rpc(t, h, "HmIP-RF", "reportValueUsage", c.params...)
		e, _ := out["error"].(map[string]any)
		switch {
		case c.fault == 0 && (e != nil || out["result"] != true):
			t.Errorf("%s: %v", c.name, out)
		case c.fault != 0 && (e == nil || e["code"] != c.fault):
			t.Errorf("%s: %v, want fault %v", c.name, out, c.fault)
		}
	}
	want := map[string]int{"HmIP-RF/0001:1/STATE": 2}
	if got := s.Usage(); !reflect.DeepEqual(got, want) {
		t.Errorf("usage %v", got)
	}
	if _, body := call(t, h, "GET", "/dev/usage", ""); strings.TrimSpace(body) != `{"HmIP-RF/0001:1/STATE":2}` {
		t.Errorf("/dev/usage %s", body)
	}
	s.SetUsageRefused(true)
	if e, _ := rpc(t, h, "HmIP-RF", "reportValueUsage", "0001:1", "STATE", 1)["error"].(map[string]any); e == nil || e["code"] != -32601.0 {
		t.Errorf("refused: %v", e)
	}
}

func TestWrites(t *testing.T) {
	s := newFake(t)
	h := s.Handler()
	if out := rpc(t, h, "HmIP-RF", "setValue", "0001:3", "LEVEL", map[string]any{"double": 0.5}); out["error"] != nil {
		t.Fatal(out)
	}
	rpc(t, h, "BidCos-RF", "setValue", "NEQ1:1", "STATE", true)
	rpc(t, h, "HmIP-RF", "putParamset", "0001:3", "VALUES", map[string]any{"LEVEL": map[string]any{"double": 1}, "ON_TIME": 10})
	// a MASTER paramset is not a write; it goes on to the kit's fake, which does not know it
	if out := rpc(t, h, "HmIP-RF", "putParamset", "0001:3", "MASTER", map[string]any{"X": 1}); out["error"] == nil {
		t.Errorf("MASTER answered %v", out)
	}
	want := []Write{
		{Interface: "HmIP-RF", Address: "0001:3", Param: "LEVEL", Value: 0.5},
		{Interface: "BidCos-RF", Address: "NEQ1:1", Param: "STATE", Value: true},
		{Interface: "HmIP-RF", Address: "0001:3", Values: map[string]any{"LEVEL": 1.0, "ON_TIME": 10.0}},
	}
	if got := s.Writes(); !reflect.DeepEqual(got, want) {
		t.Errorf("writes\n%#v\nwant\n%#v", got, want)
	}
	_, body := call(t, h, "GET", "/dev/writes", "")
	var listed []Write
	if err := json.Unmarshal([]byte(body), &listed); err != nil || len(listed) != 3 {
		t.Errorf("/dev/writes %s", body)
	}
	// everything else is the kit's fake's
	if out := rpc(t, h, "HmIP-RF", "listDevices"); !reflect.DeepEqual(out["result"], []any{}) {
		t.Errorf("listDevices %v", out)
	}
}

func TestHooks(t *testing.T) {
	s := newFake(t)
	h := s.Handler()
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/dev/hook/a?x=1", "hello", 200},
		{"GET", "/dev/hook/b?status=503", "", 503},
		{"PUT", "/dev/hook/c?status=99", "", 200},
	} {
		if code, _ := call(t, h, c.method, c.path, c.body); code != c.status {
			t.Errorf("%s %s: %d, want %d", c.method, c.path, code, c.status)
		}
	}
	_, body := call(t, h, "GET", "/dev/hooks", "")
	var hooks []Hook
	if err := json.Unmarshal([]byte(body), &hooks); err != nil || len(hooks) != 3 {
		t.Fatalf("/dev/hooks %s", body)
	}
	if hooks[0].Method != "POST" || hooks[0].URL != "/dev/hook/a?x=1" || hooks[0].Body != "hello" || hooks[2].Method != "PUT" {
		t.Errorf("hooks %+v", hooks)
	}
}

func TestWakes(t *testing.T) {
	s := newFake(t)
	l, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := l.LocalAddr().(*net.UDPAddr).Port
	l.Close()
	if err := s.ListenWake(port); err != nil {
		t.Fatal(err)
	}
	if err := s.ListenWake(port); err == nil {
		t.Error("the port was taken twice")
	}
	conn, err := net.Dial("udp4", l.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mac := []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55}
	packet := bytes.Repeat([]byte{0xff}, 6)
	for range 16 {
		packet = append(packet, mac...)
	}
	_, _ = conn.Write([]byte("not a magic packet"))
	_, _ = conn.Write(packet)
	h := s.Handler()
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, body := call(t, h, "GET", "/dev/wakes", "")
		if strings.TrimSpace(body) == `["00:11:22:33:44:55"]` {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("/dev/wakes %s", body)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestEvent(t *testing.T) {
	s := newFake(t)
	h := s.Handler()
	before := s.Lite.EventID
	if code, body := call(t, h, "POST", "/dev/event", `{"interface":"HmIP-RF","address":"0001:1","param":"STATE","value":true}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if s.Lite.EventID == before {
		t.Error("no event was pushed")
	}
	if code, _ := call(t, h, "POST", "/dev/event", `x`); code != 400 {
		t.Errorf("a broken event: %d", code)
	}
}

func TestMetaBulk(t *testing.T) {
	s := newFake(t)
	h := s.Handler()
	const route = "/api/meta/v1/interfaces/Logic/objects:bulk"
	for _, c := range []struct {
		name, body string
		code       int
		names      map[string]string
		channels   map[string]string
	}{
		{"names", `{"set":{"Logic.A":{"name":"Eins"},"Logic.B":{"name":"Zwei"}}}`, 200,
			map[string]string{"Logic.A": "Eins", "Logic.B": "Zwei"}, map[string]string{}},
		{"a channel keeps the name", `{"set":{"Logic.A":{"meta":{"logic":{"channel":"HmIP-RF.0001:1"}}}}}`, 200,
			map[string]string{"Logic.A": "Eins", "Logic.B": "Zwei"}, map[string]string{"Logic.A": "HmIP-RF.0001:1"}},
		{"null removes the namespace", `{"set":{"Logic.A":{"meta":{"logic":null}}}}`, 200,
			map[string]string{"Logic.A": "Eins", "Logic.B": "Zwei"}, map[string]string{}},
		{"delete", `{"set":{"Logic.C":{"name":"Drei","meta":{"logic":{"channel":"x"}}}},"delete":["Logic.B"]}`, 200,
			map[string]string{"Logic.A": "Eins", "Logic.C": "Drei"}, map[string]string{"Logic.C": "x"}},
		{"an unknown field is refused, as an older system does", `{"set":{"Logic.A":{"rooms":[]}}}`, 422,
			map[string]string{"Logic.A": "Eins", "Logic.C": "Drei"}, map[string]string{"Logic.C": "x"}},
		{"not JSON", `{`, 422,
			map[string]string{"Logic.A": "Eins", "Logic.C": "Drei"}, map[string]string{"Logic.C": "x"}},
	} {
		code, body := call(t, h, "POST", route, c.body)
		if code != c.code {
			t.Errorf("%s: %d %s", c.name, code, body)
		}
		if got := s.Names(); !reflect.DeepEqual(got, c.names) {
			t.Errorf("%s: names %v", c.name, got)
		}
		if got := s.Channels(); !reflect.DeepEqual(got, c.channels) {
			t.Errorf("%s: channels %v", c.name, got)
		}
	}
	_, body := call(t, h, "GET", "/api/meta/v1/objects", "")
	var objects struct {
		Objects map[string]map[string]any `json:"objects"`
	}
	if err := json.Unmarshal([]byte(body), &objects); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]any{
		"Logic.A": {"name": "Eins"},
		"Logic.C": {"name": "Drei", "meta": map[string]any{"logic": map[string]any{"channel": "x"}}},
	}
	if !reflect.DeepEqual(objects.Objects, want) {
		t.Errorf("objects %v", objects.Objects)
	}
	// a channel without a name
	call(t, h, "POST", route, `{"set":{"Logic.D":{"meta":{"logic":{"channel":"y"}}}}}`)
	_, body = call(t, h, "GET", "/api/meta/v1/objects", "")
	if !strings.Contains(body, `"Logic.D":{"meta":{"logic":{"channel":"y"}}}`) {
		t.Errorf("objects %s", body)
	}
	if _, body := call(t, h, "GET", "/dev/names", ""); !strings.Contains(body, `"Logic.C":"Drei"`) {
		t.Errorf("/dev/names %s", body)
	}
	if _, body := call(t, h, "GET", "/dev/channels", ""); strings.TrimSpace(body) != `{"Logic.C":"x","Logic.D":"y"}` {
		t.Errorf("/dev/channels %s", body)
	}
}

func TestRegadom(t *testing.T) {
	s := newFake(t)
	h := s.Handler()
	const route = "/api/system/v1/regadom/file"
	for _, c := range []struct {
		method, path, body string
		code               int
		want               string
	}{
		{"GET", route, "", 404, "no-regadom"},
		{"PUT", "/dev/regadom", "<dom/>", 200, ""},
		{"GET", route, "", 200, "<dom/>"},
		{"DELETE", "/dev/regadom", "", 200, ""},
		{"GET", route, "", 404, "no-regadom"},
	} {
		code, body := call(t, h, c.method, c.path, c.body)
		if code != c.code || !strings.Contains(body, c.want) {
			t.Errorf("%s %s: %d %s", c.method, c.path, code, body)
		}
	}
}

func TestGitRoutes(t *testing.T) {
	s := newFake(t)
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	do := func(method, path, body, pass string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if pass != "" {
			req.SetBasicAuth("x", pass)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	for _, c := range []struct {
		name, method, path, body, pass string
		code                           int
		want                           string
	}{
		{"create", "PUT", "/dev/git/history", "", "", 200, ""},
		{"commit", "POST", "/dev/git/history/commit", `{"Path":"a.yaml","Text":"a: 1\n","Message":"from elsewhere"}`, "", 200, ""},
		{"a broken commit", "POST", "/dev/git/history/commit", `{`, "", 500, ""},
		{"a commit into nothing", "POST", "/dev/git/nope/commit", `{"Path":"a","Text":"a"}`, "", 500, ""},
		{"no password", "GET", "/dev/git/history/info/refs?service=git-upload-pack", "", "", 401, ""},
		{"a wrong password", "GET", "/dev/git/history/info/refs?service=git-upload-pack", "", "nein", 401, ""},
		{"refs", "GET", "/dev/git/history/info/refs?service=git-upload-pack", "", GitToken, 200, " refs/heads/main"},
		{"the dumb protocol", "GET", "/dev/git/history/info/refs", "", GitToken, 403, ""},
		{"an unknown repository", "GET", "/dev/git/nope/info/refs?service=git-upload-pack", "", GitToken, 404, ""},
		{"a hidden name", "GET", "/dev/git/.x/info/refs?service=git-upload-pack", "", GitToken, 404, ""},
		{"an unknown path", "GET", "/dev/git/history/objects", "", GitToken, 404, ""},
		{"anew", "PUT", "/dev/git/history", "", "", 200, ""},
	} {
		code, body := do(c.method, c.path, c.body, c.pass)
		if code != c.code || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d %q", c.name, code, body)
		}
	}
	// made anew: the commit is gone
	if _, body := do("GET", "/dev/git/history/info/refs?service=git-upload-pack", "", GitToken); strings.Contains(body, " refs/heads/main") {
		t.Errorf("the repository was not made anew: %q", body)
	}
	g, err := s.git()
	if err != nil {
		t.Fatal(err)
	}
	root := g.Root
	s.Close()
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the git host's folder is left: %v", err)
	}
}

func TestGitEndpoint(t *testing.T) {
	g := NewGitRemote(t.TempDir())
	for _, c := range []struct {
		name string
		ok   bool
	}{
		{"history", true},
		{"/history/", true},
		{"", false},
		{"a/b", false},
		{".git", false},
	} {
		_, err := g.endpoint(c.name)
		if (err == nil) != c.ok {
			t.Errorf("endpoint(%q): %v", c.name, err)
		}
	}
	g.Allow("ssh-ed25519")
	g.Allow("ssh-ed25519 AAAA comment")
	if !g.keys["ssh-ed25519 AAAA"] || len(g.keys) != 1 {
		t.Errorf("keys %v", g.keys)
	}
	if err := g.Create("r"); err != nil {
		t.Fatal(err)
	}
	if err := g.Remove("r"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(g.Root, "r")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("not removed: %v", err)
	}
}

func TestLate(t *testing.T) {
	s := newFake(t)
	h := s.Handler()
	for _, c := range []struct {
		body string
		code int
	}{
		{`{"iface":"HmIP-RF","method":"addLink","times":2}`, 204},
		{`x`, 400},
	} {
		if code, _ := call(t, h, "POST", "/dev/late", c.body); code != c.code {
			t.Errorf("%s: %d", c.body, code)
		}
	}
	var got []bool
	for range 3 {
		got = append(got, s.takeLate("HmIP-RF", "addLink"))
	}
	if !reflect.DeepEqual(got, []bool{true, true, false}) || s.takeLate("HmIP-RF", "removeLink") {
		t.Errorf("late %v", got)
	}
}

func TestWithoutSimulator(t *testing.T) {
	s := newFake(t)
	h := s.Handler()
	for _, c := range []struct {
		path string
		code int
	}{
		{"/dev/sim/HmIP-RF/listDevices", 404},
		{"/dev/sim/HmIP-RF/x", 404},
		{"/dev/scenario/press", 404},
	} {
		if code, body := call(t, h, "POST", c.path, ""); code != c.code {
			t.Errorf("%s: %d %s", c.path, code, body)
		}
	}
	if code, _ := call(t, h, "POST", "/dev/sim/HmIP-RF/m", `{"a":1}`); code != 400 {
		t.Errorf("parameters not an array: %d", code)
	}
	if s.virtualReceiver("HmIP-RF", "x") {
		t.Error("a virtual receiver without the simulator")
	}
	// the hints only go out for the calls that change links, and not for VALUES
	before := s.Lite.EventID
	s.linkHint("HmIP-RF", "setValue", []any{"a:1"})
	s.linkHint("HmIP-RF", "addLink", nil)
	s.linkHint("HmIP-RF", "putParamset", []any{"a:1", "VALUES"})
	if s.Lite.EventID != before {
		t.Error("a hint went out")
	}
	s.linkHint("HmIP-RF", "addLink", []any{"a:1", "b:2", "name"})
	if s.Lite.EventID == before {
		t.Error("no hint went out")
	}
}

func TestFindSimulator(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HM_SIMULATOR", "")
	if _, err := FindSimulator(dir); !errors.Is(err, ErrNoSimulator) {
		t.Errorf("an empty tree: %v", err)
	}
	p := filepath.Join(dir, "ui", "node_modules", "hm-simulator", "index.js")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "internal", "x")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := FindSimulator(sub); err != nil || got != p {
		t.Errorf("found %q %v", got, err)
	}
	t.Setenv("HM_SIMULATOR", p)
	if got, err := FindSimulator("/"); err != nil || got != p {
		t.Errorf("HM_SIMULATOR: %q %v", got, err)
	}
	t.Setenv("HM_SIMULATOR", filepath.Join(dir, "nope.js"))
	if _, err := FindSimulator("/"); !errors.Is(err, ErrNoSimulator) {
		t.Errorf("a wrong HM_SIMULATOR: %v", err)
	}
}
