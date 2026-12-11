package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/bridge/bridgefake"
	bservice "github.com/openccu-lite/lite-addon-logic/internal/bridge/service"
	bstore "github.com/openccu-lite/lite-addon-logic/internal/bridge/store"
	"github.com/openccu-lite/lite-addon-logic/internal/bridge/system"
	"github.com/openccu-lite/lite-addon-logic/internal/links"
)

func bridgeFake() *bridgefake.Fake {
	f := bridgefake.NewFake()
	f.AddVirtualRemote("HmIP-RF")
	f.AddVirtualRemote("BidCos-RF")
	f.AddDevice("HmIP-RF", "PDT", "HmIP-PDT", "DIMMER_VIRTUAL_RECEIVER", "DIMMER_VIRTUAL_RECEIVER", "DIMMER_VIRTUAL_RECEIVER")
	f.AddDevice("BidCos-RF", "RC", "HM-RC-19", "KEY", "KEY")
	f.Meta["HmIP-RF.PDT:3"] = system.Object{Name: "Licht Küche"}
	f.Desc["BidCos-RF"] = litesource.ParamsetCache{"key": {"PRESS_SHORT": {}, "PRESS_LONG": {}}}
	f.DescKeys["BidCos-RF|RC:1"], f.DescKeys["BidCos-RF|RC:2"] = "key", "key"
	return f
}

type bridgeEnv struct {
	t       *testing.T
	h       http.Handler
	f       *bridgefake.Fake
	fl      *fakeLinks
	journal *links.Journal
}

func newBridgeEnv(t *testing.T) *bridgeEnv {
	t.Helper()
	f := bridgeFake()
	dir := t.TempDir()
	st, err := bstore.Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc := bservice.New(bservice.Options{System: f, Store: st, Settings: bstore.OpenSettings(dir), Log: func(string, ...any) {}, UsageKick: func() {}})
	fl := &fakeLinks{}
	j := &links.Journal{Path: filepath.Join(dir, "j.jsonl")}
	mux := http.NewServeMux()
	(&bridgesAPI{b: svc, links: fl, journal: j}).routes(mux)
	return &bridgeEnv{t: t, h: mux, f: f, fl: fl, journal: j}
}

func (e *bridgeEnv) call(s *addonkit.SessionInfo, method, url string, body any) (int, map[string]any) {
	e.t.Helper()
	var rd *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	} else {
		rd = strings.NewReader("")
	}
	req := httptest.NewRequest(method, url, rd)
	if s != nil {
		req = addonkit.WithSession(req, s)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestBridgeRoutes(t *testing.T) {
	e := newBridgeEnv(t)
	operate := &addonkit.SessionInfo{User: "olga", Level: addonkit.LevelUser, Tier: "operate"}
	configure := &addonkit.SessionInfo{User: "carl", Level: addonkit.LevelUser, Tier: "configure"}
	draft := map[string]any{"target": map[string]any{"interface": "HmIP-RF", "address": "PDT:3"}, "senders": []any{map[string]any{"interface": "BidCos-RF", "address": "RC:1", "role": "up"}}}

	if st, out := e.call(operate, "GET", "/api/v1/bridges", nil); st != 200 || out["can_change"] != false || len(out["bridges"].([]any)) != 0 {
		t.Fatalf("list: %d %v", st, out)
	}
	if st, out := e.call(nil, "GET", "/api/v1/bridges/targets", nil); st != 200 || len(out["targets"].([]any)) != 3 {
		t.Errorf("targets: %d %v", st, out)
	}
	if st, out := e.call(nil, "GET", "/api/v1/bridges/senders", nil); st != 200 || len(out["senders"].([]any)) == 0 {
		t.Errorf("senders: %d %v", st, out)
	}
	if st, out := e.call(nil, "GET", "/api/v1/bridges/keys/HmIP-RF", nil); st != 200 || len(out["keys"].([]any)) != 50 {
		t.Errorf("keys: %d", st)
	}
	if st, out := e.call(operate, "POST", "/api/v1/bridges/plan", draft); st != 200 || out["can_change"] != false || out["plan"] == nil {
		t.Errorf("plan: %d %v", st, out)
	}
	if st, _ := e.call(nil, "POST", "/api/v1/bridges/plan", map[string]any{"target": map[string]any{"interface": "HmIP-RF", "address": "RC:9"}}); st != 422 {
		t.Errorf("a plan for no actuator: %d", st)
	}
	if st, _ := e.call(nil, "POST", "/api/v1/bridges/plan", "nope"); st != 400 {
		t.Errorf("a body that is no bridge: %d", st)
	}
	// operate sees, configure changes
	for _, c := range []struct{ method, url string }{{"POST", "/api/v1/bridges"}, {"DELETE", "/api/v1/bridges/pdt-3"}, {"POST", "/api/v1/bridges/pdt-3/reapply"},
		{"POST", "/api/v1/bridges/pdt-3/press"}, {"POST", "/api/v1/bridges/pdt-3/activate"}, {"POST", "/api/v1/bridges/import"}} {
		if st, _ := e.call(operate, c.method, c.url, draft); st != 403 {
			t.Errorf("operate %s %s: %d", c.method, c.url, st)
		}
	}
	st, out := e.call(configure, "POST", "/api/v1/bridges", draft)
	if st != 201 || out["failed"] != nil {
		t.Fatalf("apply: %d %v", st, out)
	}
	if len(e.fl.asked) == 0 || e.fl.asked[len(e.fl.asked)-1] != "refresh" {
		t.Errorf("the link list was not read again: %v", e.fl.asked)
	}
	entries, _ := e.journal.List(links.JournalQuery{})
	if len(entries) != 2 || entries[0].Action != "bridge-create" || entries[0].User != "carl" || entries[0].Note != "logic-bridge:pdt-3" {
		t.Errorf("journal %+v", entries)
	}
	// written again with the id: a change
	draft["id"] = "pdt-3"
	if st, _ := e.call(configure, "POST", "/api/v1/bridges", draft); st != 200 {
		t.Errorf("change: %d", st)
	}
	if st, out := e.call(nil, "GET", "/api/v1/bridges/pdt-3", nil); st != 200 || out["id"] != "pdt-3" {
		t.Errorf("one: %d %v", st, out)
	}
	if st, _ := e.call(nil, "GET", "/api/v1/bridges/nope", nil); st != 404 {
		t.Errorf("unknown: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/pdt-3/press", map[string]any{"direction": "up", "datapoint": "PRESS_SHORT"}); st != 200 {
		t.Errorf("press: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/pdt-3/press", map[string]any{"direction": "sideways", "datapoint": "PRESS_SHORT"}); st != 400 {
		t.Errorf("press sideways: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/pdt-3/press", map[string]any{"direction": "up", "datapoint": "STATE"}); st != 422 {
		t.Errorf("press STATE: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/nope/press", map[string]any{"direction": "up", "datapoint": "PRESS_SHORT"}); st != 404 {
		t.Errorf("press unknown: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/pdt-3/press", "x"); st != 400 {
		t.Errorf("press garbage: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/pdt-3/reapply", nil); st != 200 {
		t.Errorf("reapply: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/nope/reapply", nil); st != 404 {
		t.Errorf("reapply unknown: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/pdt-3/activate", nil); st != 409 {
		t.Errorf("activate an active one: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges", "x"); st != 400 {
		t.Errorf("apply garbage: %d", st)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges", map[string]any{"target": map[string]any{"interface": "HmIP-RF", "address": "RC:9"}}); st != 422 {
		t.Errorf("apply for no actuator: %d", st)
	}
	// a failing step answers 502 with the result
	e.f.Fail["addLink"] = errFake
	other := map[string]any{"target": map[string]any{"interface": "HmIP-RF", "address": "PDT:2"}, "senders": []any{}}
	if st, out := e.call(configure, "POST", "/api/v1/bridges", other); st != 502 || out["result"] == nil {
		t.Errorf("failed apply: %d %v", st, out)
	}
	delete(e.f.Fail, "addLink")
	e.f.Fail["removeLink"] = errFake
	if st, out := e.call(configure, "DELETE", "/api/v1/bridges/pdt-3", nil); st != 502 || out["result"] == nil {
		t.Errorf("failed remove: %d %v", st, out)
	}
	delete(e.f.Fail, "removeLink")
	if st, _ := e.call(configure, "DELETE", "/api/v1/bridges/pdt-3", nil); st != 200 {
		t.Errorf("remove: %d", st)
	}
	if st, _ := e.call(configure, "DELETE", "/api/v1/bridges/pdt-3?forget=1", nil); st != 404 {
		t.Errorf("remove again: %d", st)
	}
	entries, _ = e.journal.List(links.JournalQuery{})
	if entries[0].Action != "bridge-delete" {
		t.Errorf("journal after the removal %+v", entries[0])
	}
}

var errFake = &fakeErr{}

type fakeErr struct{}

func (*fakeErr) Error() string { return "rpc -1: refused" }

func TestBridgeImportRoute(t *testing.T) {
	e := newBridgeEnv(t)
	configure := &addonkit.SessionInfo{User: "carl", Level: addonkit.LevelUser, Tier: "configure"}
	for _, k := range []struct{ key, role string }{{"HmIP-RCV-1:50", "up"}, {"HmIP-RCV-1:49", "down"}} {
		e.f.LinksOf["HmIP-RF"] = append(e.f.LinksOf["HmIP-RF"], system.Link{Sender: k.key, Receiver: "PDT:3"})
		m, _ := json.Marshal(system.LongpressdimMarker{Binding: "pdt-3", Role: k.role})
		e.f.Meta["HmIP-RF."+k.key] = system.Object{Meta: map[string]json.RawMessage{system.LongpressdimNamespace: m}}
	}
	// longpressdim's answer as it is: its own fields beside the binding's
	body := map[string]any{"bindings": []any{map[string]any{"id": "pdt-3", "target": map[string]any{"interface": "HmIP-RF", "address": "PDT:3", "type": "DIMMER_VIRTUAL_RECEIVER", "family": "hmip-dimmer"},
		"mode": "two-key", "up": "HmIP-RCV-1:50", "down": "HmIP-RCV-1:49", "senders": []any{}, "options": map[string]any{}, "status": map[string]any{"state": "active"}, "target_name": "x"}}}
	st, out := e.call(configure, "POST", "/api/v1/bridges/import", body)
	if st != 200 {
		t.Fatalf("import: %d %v", st, out)
	}
	r := out["results"].([]any)[0].(map[string]any)
	if r["state"] != "taken" || r["id"] != "pdt-3" {
		t.Errorf("result %v", r)
	}
	entries, _ := e.journal.List(links.JournalQuery{})
	if len(entries) != 2 || entries[0].Action != "bridge-import" {
		t.Errorf("journal %+v", entries)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/import", "x"); st != 400 {
		t.Errorf("garbage: %d", st)
	}
	_, list := e.call(nil, "GET", "/api/v1/bridges", nil)
	if b := list["bridges"].([]any)[0].(map[string]any); b["inactive"] != true {
		t.Errorf("not inactive: %v", b)
	}
	if st, out := e.call(configure, "POST", "/api/v1/bridges/pdt-3/activate", nil); st != 200 || out["inactive"] != nil {
		t.Errorf("activate: %d %v", st, out)
	}
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/nope/activate", nil); st != 404 {
		t.Errorf("activate unknown: %d", st)
	}
	// the metadata cannot be read: the import says so
	e.f.Fail["objects"] = errFake
	if st, _ := e.call(configure, "POST", "/api/v1/bridges/import", body); st != 502 {
		t.Errorf("import without the metadata: %d", st)
	}
}
