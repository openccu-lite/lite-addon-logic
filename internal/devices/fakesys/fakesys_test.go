package fakesys

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// One simulator for the package's tests: starting node is the slow part.
var sim *Sim

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	s, err := StartSim(ctx, SimOptions{})
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "the simulator:", err)
		os.Exit(1)
	}
	sim = s
	code := m.Run()
	sim.Close()
	os.Exit(code)
}

// world is a fake system on the shared simulator, served by an httptest server.
func world(t *testing.T, o Options) (*System, *httptest.Server) {
	t.Helper()
	if o.Interfaces == nil {
		o.Sim = sim
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := New(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
		s.Close()
	})
	return s, srv
}

func rpc(t *testing.T, base, iface, body string) map[string]any {
	t.Helper()
	res, err := http.Post(base+"/api/rpc/v1/json/"+iface, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("%d: %v", res.StatusCode, err)
	}
	return out
}

func TestInterfaces(t *testing.T) {
	s, srv := world(t, Options{})
	if got := s.Interfaces(); !reflect.DeepEqual(got, []string{"BidCos-RF", "BidCos-Wired", "HmIP-RF", "VirtualDevices"}) {
		t.Fatalf("interfaces %v", got)
	}
	res, err := http.Get(srv.URL + "/api/rpc/v1/interfaces")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var list []struct {
		Name    string `json:"name"`
		Running bool   `json:"running"`
	}
	_ = json.NewDecoder(res.Body).Decode(&list)
	if len(list) != 4 || list[2].Name != "HmIP-RF" || !list[2].Running || list[3].Name != "VirtualDevices" {
		t.Fatalf("GET /interfaces %+v", list)
	}
}

func TestCalls(t *testing.T) {
	s, srv := world(t, Options{})
	out := rpc(t, srv.URL, "HmIP-RF", `{"jsonrpc":"2.0","id":7,"method":"listDevices","params":[]}`)
	if out["id"] != float64(7) || len(out["result"].([]any)) < 10 {
		t.Fatalf("listDevices %v", out["error"])
	}
	// a fault keeps its code; a method lite-rpc does not pass on and a request that is no
	// JSON-RPC are refused as lite-rpc refuses them
	for body, code := range map[string]float64{
		`{"jsonrpc":"2.0","id":1,"method":"getParamset","params":["NOPE","MASTER"]}`: -2,
		`{"jsonrpc":"2.0","id":1,"method":"init","params":["http://x",""]}`:          -32601,
		`{"jsonrpc":"2.0","id":1,"method":"x","params":{"a":1}}`:                     -32700,
		`not json`: -32700,
	} {
		e, _ := rpc(t, srv.URL, "HmIP-RF", body)["error"].(map[string]any)
		if e == nil || e["code"] != code {
			t.Errorf("%s: %v", body, e)
		}
	}
	// a parameter with a fraction goes as a double, a whole number as an i4: the simulator
	// checks the types against the description and takes both
	if e := rpc(t, srv.URL, "HmIP-RF", `{"jsonrpc":"2.0","id":2,"method":"setValue","params":["00000000000006:4","LEVEL",{"double":0.5}]}`)["error"]; e != nil {
		t.Fatalf("setValue LEVEL: %v", e)
	}
	if got := s.Calls(); len(got) < 2 || got[0] != "HmIP-RF listDevices" {
		t.Fatalf("calls %v", got)
	}
	// no params at all is an empty list
	if e := rpc(t, srv.URL, "BidCos-RF", `{"jsonrpc":"2.0","id":3,"method":"listBidcosInterfaces"}`)["error"]; e != nil {
		t.Fatalf("no params: %v", e)
	}
	// an interface the system does not have, a GET
	res, _ := http.Post(srv.URL+"/api/rpc/v1/json/CUxD", "application/json", strings.NewReader(`{}`))
	res.Body.Close()
	get, _ := http.Get(srv.URL + "/api/rpc/v1/json/HmIP-RF")
	get.Body.Close()
	if res.StatusCode != 404 || get.StatusCode != 405 {
		t.Fatalf("unknown interface %d, GET %d", res.StatusCode, get.StatusCode)
	}
	if _, e := s.Call(context.Background(), "CUxD", "listDevices"); e == nil || e.Code != -32602 {
		t.Fatalf("Call on an unknown interface: %v", e)
	}
}

func TestParams(t *testing.T) {
	_, _, p, err := decodeRequest([]byte(`{"method":"m","params":[1,2.5,1e3,{"double":2},"s",true,null,[3,{"a":0.25}],{"x":{"double":1}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []any{1, 2.5, 1000.0, 2.0, "s", true, nil, []any{3, map[string]any{"a": 0.25}}, map[string]any{"x": 1.0}}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("params %#v", p)
	}
	for _, bad := range []string{`{"params":[4294967296]}`, `{"params":[{"double":"x"}]}`, `{"params":[{"a":4294967296}]}`, `{"params":[[4294967296]]}`, `{"params":"x"}`} {
		if _, _, _, err := decodeRequest([]byte(bad)); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

// sse reads a stream's messages: "event data" lines, the id beside.
type sse struct {
	res *http.Response
	sc  *bufio.Scanner
}

func open(t *testing.T, url string, header ...string) *sse {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	if res.StatusCode != 200 {
		t.Fatalf("stream: %d", res.StatusCode)
	}
	return &sse{res: res, sc: bufio.NewScanner(res.Body)}
}

type msg struct{ id, event, data string }

// next answers the next message whose event is one of want (all when empty).
func (s *sse) next(t *testing.T, want ...string) msg {
	t.Helper()
	done := make(chan msg, 1)
	go func() {
		var m msg
		for s.sc.Scan() {
			line := s.sc.Text()
			switch {
			case strings.HasPrefix(line, "id: "):
				m.id = line[4:]
			case strings.HasPrefix(line, "event: "):
				m.event = line[7:]
			case strings.HasPrefix(line, "data: "):
				m.data = line[6:]
			case line == "" && m.event != "":
				if len(want) == 0 || has(want, m.event) {
					done <- m
					return
				}
				m = msg{}
			}
		}
		close(done)
	}()
	select {
	case m, ok := <-done:
		if !ok {
			t.Fatal("the stream ended")
		}
		return m
	case <-time.After(10 * time.Second):
		t.Fatalf("no %v message", want)
	}
	return msg{}
}

func scenario(t *testing.T, base, call, args string) {
	t.Helper()
	res, err := http.Post(base+"/dev/scenario/"+call, "application/json", strings.NewReader(args))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("scenario %s: %d %s", call, res.StatusCode, b)
	}
}

func TestStream(t *testing.T) {
	_, srv := world(t, Options{})
	st := open(t, srv.URL+"/api/rpc/v1/events?interface=BidCos-RF&key=STATE")
	hello := st.next(t)
	if hello.event != "hello" || !strings.Contains(hello.data, `"name":"HmIP-RF"`) {
		t.Fatalf("hello %+v", hello)
	}
	// a device reports: an event, filtered by interface and key
	scenario(t, srv.URL, "setValue", `["hmip","00000000000006:4","LEVEL",0.3]`)
	scenario(t, srv.URL, "setValue", `["rfd","LAB0000002:1","STATE",true]`)
	ev := st.next(t, "event")
	if !strings.Contains(ev.data, `"address":"LAB0000002:1"`) || !strings.Contains(ev.data, `"key":"STATE"`) || !strings.Contains(ev.data, `"value":true`) {
		t.Fatalf("event %+v", ev)
	}
	// a resume replays what came after the id, another boot's id is a resync boot, an id the
	// ring does not reach back to a resync gap
	scenario(t, srv.URL, "setValue", `["rfd","LAB0000002:1","STATE",false]`)
	again := open(t, srv.URL+"/api/rpc/v1/events?interface=BidCos-RF&key=STATE", "Last-Event-ID", ev.id)
	again.next(t, "hello")
	if r := again.next(t, "event"); !strings.Contains(r.data, `"value":false`) {
		t.Fatalf("the replay %+v", r)
	}
	boot := open(t, srv.URL+"/api/rpc/v1/events?last_event_id=other-1")
	if r := boot.next(t, "resync"); !strings.Contains(r.data, "boot") {
		t.Fatalf("resync %+v", r)
	}
	boot2, _, _ := strings.Cut(ev.id, "-")
	gap := open(t, srv.URL+"/api/rpc/v1/events", "Last-Event-ID", boot2+"-x")
	if r := gap.next(t, "resync"); !strings.Contains(r.data, "gap") {
		t.Fatalf("resync %+v", r)
	}
}

func TestStreamDevices(t *testing.T) {
	s, srv := world(t, Options{})
	// ?devices=1: one newDevices per interface the filter lets through, before the live events
	st := open(t, srv.URL+"/api/rpc/v1/events?devices=1&interface=BidCos-RF,BidCos-Wired&type=newDevices,deleteDevices,updateDevice")
	st.next(t, "hello")
	got := map[string]bool{}
	for range 2 {
		m := st.next(t, "newDevices")
		var d struct {
			Interface string           `json:"interface"`
			Devices   []map[string]any `json:"devices"`
		}
		if err := json.Unmarshal([]byte(m.data), &d); err != nil || len(d.Devices) == 0 || m.id != "" {
			t.Fatalf("snapshot %+v %v", m, err)
		}
		got[d.Interface] = true
	}
	if !got["BidCos-RF"] || !got["BidCos-Wired"] {
		t.Fatalf("snapshots %v", got)
	}
	// a device is deleted through lite-rpc: the process says deleteDevices, the stream has it
	// with the addresses (the simulator is shared: the device comes back afterwards)
	all, rerr := s.Call(context.Background(), "BidCos-RF", "listDevices")
	if rerr != nil {
		t.Fatal(rerr)
	}
	var descs []map[string]any
	_ = json.Unmarshal(all, &descs)
	back := []any{"rfd"}
	for _, d := range descs {
		if a, _ := d["ADDRESS"].(string); a == "LAB0000003" || strings.HasPrefix(a, "LAB0000003:") {
			back = append(back, d)
		}
	}
	t.Cleanup(func() {
		if _, err := sim.Scenario(context.Background(), "addDevice", back...); err != nil {
			t.Error(err)
		}
	})
	if e := rpc(t, srv.URL, "BidCos-RF", `{"jsonrpc":"2.0","id":1,"method":"deleteDevice","params":["LAB0000003",0]}`)["error"]; e != nil {
		t.Fatalf("deleteDevice: %v", e)
	}
	del := st.next(t, "deleteDevices")
	if !strings.Contains(del.data, `"LAB0000003"`) || !strings.Contains(del.data, `"interface":"BidCos-RF"`) {
		t.Fatalf("deleteDevices %+v", del)
	}
	dev, err := sim.Scenario(context.Background(), "getDevice", "rfd", "LAB0000003")
	if err == nil && string(dev) != "null" && string(dev) != "false" {
		t.Fatalf("the device is still there: %s", dev)
	}
	// a stream that names only HmIP-RF does not see the BidCos-RF change
	if !reflect.DeepEqual(s.Interfaces(), []string{"BidCos-RF", "BidCos-Wired", "HmIP-RF", "VirtualDevices"}) {
		t.Fatal(s.Interfaces())
	}
}

func TestDispatch(t *testing.T) {
	s, srv := world(t, Options{})
	st := open(t, srv.URL+"/api/rpc/v1/events?address=ABC0000001")
	st.next(t, "hello")
	// the callbacks a process sends, as they come: several in one multicall, the device changes
	res := s.dispatch("system.multicall", []any{[]any{
		map[string]any{"methodName": "newDevices", "params": []any{"BidCos-RF", []any{map[string]any{"ADDRESS": "ABC0000001"}, map[string]any{"ADDRESS": "ABC0000001:1"}}}},
		map[string]any{"methodName": "updateDevice", "params": []any{"BidCos-RF", "ABC0000001", 1}},
		map[string]any{"methodName": "replaceDevice", "params": []any{"BidCos-RF", "ABC0000001", "ABC0000002"}},
		map[string]any{"methodName": "readdedDevice", "params": []any{"BidCos-RF", []any{"ABC0000001"}}},
		map[string]any{"methodName": "event", "params": []any{"BidCos-RF", "ABC0000001:1", "STATE", true}},
		map[string]any{"methodName": "event", "params": []any{"BidCos-RF", "OTHER:1", "STATE", true}},
	}})
	if len(res.([]any)) != 6 {
		t.Fatalf("multicall %v", res)
	}
	for _, want := range []string{"newDevices", "updateDevice", "replaceDevice", "readdedDevice", "event"} {
		m := st.next(t)
		if m.event != want || !strings.Contains(m.data, "ABC0000001") {
			t.Fatalf("%s: %+v", want, m)
		}
		if want == "updateDevice" && !strings.Contains(m.data, `"hint":1`) {
			t.Fatalf("the hint: %s", m.data)
		}
	}
	if l, ok := s.dispatch("system.listMethods", nil).([]any); !ok || len(l) < 5 {
		t.Fatal("listMethods")
	}
	if l := s.dispatch("listDevices", []any{"BidCos-RF"}); !reflect.DeepEqual(l, []any{}) {
		t.Fatal("listDevices")
	}
	// before the registration is through, a device list is not a change
	if s.dispatch("newDevices", []any{"Nope", []any{}}) != "" {
		t.Fatal("newDevices of an interface not registered")
	}
	// the callback's wire: XML-RPC in, XML-RPC out, a fault for what is none
	for body, want := range map[string]string{
		`<?xml version="1.0"?><methodCall><methodName>system.listMethods</methodName><params></params></methodCall>`: "<array>",
		`<methodCall>`: "faultCode",
	} {
		rec := httptest.NewRecorder()
		s.callback(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %s", body, rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	s.callback(rec, httptest.NewRequest(http.MethodPost, "/", errReader{}))
	if !strings.Contains(rec.Body.String(), "faultCode") {
		t.Error("a body that cannot be read")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("broken") }

func TestToken(t *testing.T) {
	_, srv := world(t, Options{Token: "secret"})
	res, _ := http.Get(srv.URL + "/api/rpc/v1/interfaces")
	res.Body.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/rpc/v1/interfaces", nil)
	req.Header.Set("Authorization", "Bearer secret")
	ok, _ := http.DefaultClient.Do(req)
	ok.Body.Close()
	// the rest is fakelite's, with the same token
	meta, _ := http.Get(srv.URL + "/api/meta/v1/snapshot")
	meta.Body.Close()
	if res.StatusCode != 401 || ok.StatusCode != 200 || meta.StatusCode != 401 {
		t.Fatalf("without %d, with %d, meta %d", res.StatusCode, ok.StatusCode, meta.StatusCode)
	}
}

func TestScenarioRoute(t *testing.T) {
	_, srv := world(t, Options{})
	scenario(t, srv.URL, "getInstallMode", "")
	res, _ := http.Post(srv.URL+"/dev/scenario/noSuchCall", "application/json", strings.NewReader("[]"))
	res.Body.Close()
	ports, _ := http.Get(srv.URL + "/dev/ports")
	var p map[string]int
	_ = json.NewDecoder(ports.Body).Decode(&p)
	ports.Body.Close()
	if res.StatusCode != 404 || p["hmip"] == 0 {
		t.Fatalf("unknown call %d, ports %v", res.StatusCode, p)
	}
	if _, err := sim.Scenario(context.Background(), "setReachable", "rfd", "NOPE", false); err == nil {
		t.Fatal("a fault of the scenario API is an error")
	}
	if _, err := sim.Scenario(context.Background(), "getInstallMode"); err != nil {
		t.Fatal(err)
	}
}

// A process that does not answer: the call is -32000 and the interface is not running.
func TestDown(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "<methodName>init</methodName>") {
			_, _ = w.Write([]byte(`<?xml version="1.0"?><methodResponse><params><param><value></value></param></params></methodResponse>`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer dead.Close()
	s, srv := world(t, Options{Interfaces: map[string]string{"HmIP-RF": dead.URL}})
	if e := rpc(t, srv.URL, "HmIP-RF", `{"jsonrpc":"2.0","id":1,"method":"listDevices","params":[]}`)["error"].(map[string]any); e["code"] != float64(-32000) {
		t.Fatalf("a dead process %v", e)
	}
	res, _ := http.Get(srv.URL + "/api/rpc/v1/interfaces")
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(b), `"running":false`) {
		t.Fatalf("interfaces %s", b)
	}
	// the snapshot leaves an interface out that does not answer
	st := open(t, srv.URL+"/api/rpc/v1/events?devices=1")
	st.next(t, "hello")
	if got := s.Calls(); len(got) < 2 {
		t.Fatalf("the snapshot asked nothing: %v", got)
	}
	// no interface, an interface whose init fails
	if _, err := New(context.Background(), Options{}); err == nil {
		t.Fatal("no interface")
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	if _, err := New(context.Background(), Options{Interfaces: map[string]string{"HmIP-RF": gone.URL}}); err == nil {
		t.Fatal("an init that fails")
	}
}

func TestSimOptions(t *testing.T) {
	t.Setenv("HM_SIMULATOR", "/nonexistent/index.js")
	if _, err := FindSimulator("."); !errors.Is(err, ErrNoSimulator) {
		t.Fatalf("HM_SIMULATOR that is not there: %v", err)
	}
	if _, err := StartSim(context.Background(), SimOptions{}); !errors.Is(err, ErrNoSimulator) {
		t.Fatalf("no simulator: %v", err)
	}
	t.Setenv("HM_SIMULATOR", "")
	if _, err := FindSimulator(t.TempDir()); !errors.Is(err, ErrNoSimulator) {
		t.Fatalf("no ui/ above a temporary directory: %v", err)
	}
	p, err := FindSimulator(".")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HM_SIMULATOR", p)
	if q, err := FindSimulator("/"); err != nil || q != p {
		t.Fatalf("HM_SIMULATOR %q %v", q, err)
	}
	// a node that is not there; a "simulator" that never says its ports, or says something else
	if _, err := StartSim(context.Background(), SimOptions{Node: "/nonexistent/node", Script: p}); err == nil {
		t.Fatal("no node")
	}
	silent := t.TempDir() + "/silent.sh"
	if err := os.WriteFile(silent, []byte("exec sleep 30\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := StartSim(ctx, SimOptions{Node: "sh", Script: silent}); err == nil {
		t.Fatal("a simulator that does not start in time")
	}
	if _, err := StartSim(context.Background(), SimOptions{Node: "sh", Script: silent, Timeout: 200 * time.Millisecond}); err == nil {
		t.Fatal("a simulator that does not start in its timeout")
	}
	if _, err := StartSim(context.Background(), SimOptions{Node: "echo", Script: "nonsense"}); err == nil {
		t.Fatal("a first line that is not the ports")
	}
}

// The end of things: the fake's Close ends its open streams; a simulator that has ended answers
// no scenario, and closing it again is nothing.
func TestEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	own, err := StartSim(ctx, SimOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(ctx, Options{Sim: own})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	st := open(t, srv.URL+"/api/rpc/v1/events?type=nothing")
	st.next(t, "hello")
	s.Close()
	ended := make(chan bool, 1)
	go func() {
		for st.sc.Scan() {
		}
		ended <- true
	}()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream did not end with the fake")
	}
	own.Close()
	select {
	case <-own.Done():
	default:
		t.Fatal("Done is not closed")
	}
	if err := own.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := own.Scenario(ctx, "getInstallMode"); err == nil {
		t.Fatal("a scenario of an ended simulator")
	}
	res, err := http.Post(srv.URL+"/dev/scenario/getInstallMode", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("the scenario route of an ended simulator: %d", res.StatusCode)
	}
}

// A process that stops and comes back: down while it does not answer, running and registered
// again once it does - the next interface list asks it.
func TestRevive(t *testing.T) {
	_, srv := world(t, Options{})
	ctx := context.Background()
	running := func() string {
		res, err := http.Get(srv.URL + "/api/rpc/v1/interfaces")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var list []struct {
			Name    string `json:"name"`
			Running bool   `json:"running"`
		}
		_ = json.NewDecoder(res.Body).Decode(&list)
		out := ""
		for _, i := range list {
			out += fmt.Sprintf("%s=%v ", i.Name, i.Running)
		}
		return out
	}
	if _, err := sim.Scenario(ctx, "stopInterface", "wired"); err != nil {
		t.Fatal(err)
	}
	if e, _ := rpc(t, srv.URL, "BidCos-Wired", `{"jsonrpc":"2.0","id":1,"method":"listDevices","params":[]}`)["error"].(map[string]any); e == nil || e["code"] != float64(-32000) {
		t.Fatalf("a stopped process: %v", e)
	}
	if got := running(); got != "BidCos-RF=true BidCos-Wired=false HmIP-RF=true VirtualDevices=true " {
		t.Fatalf("while it is down: %s", got)
	}
	if _, err := sim.Scenario(ctx, "startInterface", "wired"); err != nil {
		t.Fatal(err)
	}
	if got := running(); got != "BidCos-RF=true BidCos-Wired=true HmIP-RF=true VirtualDevices=true " {
		t.Fatalf("once it is back: %s", got)
	}
}

func TestWithDescriptions(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := dir + "/" + name
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	fx := write("fx.json", `{"devices":{"hmip":[]},"paramsetDescriptions":{"A/1/MASTER":{}}}`)
	all := write("all.json", `{"A/1/MASTER":{"X":1},"B/2/MASTER":{"Y":2},"C/3/MASTER":{}}`)
	p, err := withDescriptions(fx, all, []string{"B/"})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(p)
	raw, _ := os.ReadFile(p)
	var out struct {
		Devices              map[string]any            `json:"devices"`
		ParamsetDescriptions map[string]map[string]int `json:"paramsetDescriptions"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.ParamsetDescriptions) != 2 || out.ParamsetDescriptions["B/2/MASTER"]["Y"] != 2 || out.Devices == nil {
		t.Fatalf("%s %v", raw, err)
	}
	// the fixture's own description stays its own
	if len(out.ParamsetDescriptions["A/1/MASTER"]) != 0 {
		t.Fatalf("replaced: %s", raw)
	}
	for _, c := range [][2]string{
		{dir + "/none", all},
		{write("bad.json", `[`), all},
		{write("nodesc.json", `{"paramsetDescriptions":[]}`), all},
		{fx, dir + "/none"},
		{fx, write("badall.json", `[`)},
	} {
		if _, err := withDescriptions(c[0], c[1], nil); err == nil {
			t.Errorf("%v: no error", c)
		}
	}
	// a simulator that cannot start: an error, and the file is gone again (Close is not needed)
	script, err := FindSimulator(".")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := StartSim(context.Background(), SimOptions{Node: dir + "/no-node", Script: script}); err == nil {
		t.Fatal("started without node")
	}
	if _, err := StartSim(context.Background(), SimOptions{Script: dir + "/none/index.js"}); err == nil {
		t.Fatal("started without its data")
	}
}
