package fakesys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/ccusource"
)

// The fake system with hm-simulator behind it (cmd/fakesystem -simulator): the direct-link
// specs need interface processes that keep links and their paramsets, which the kit's fake does
// not. lite-rpc's JSON-RPC for the simulator's interfaces goes to it (a setValue and a VALUES
// putParamset are still only recorded, as everywhere in this fake); the device list and the
// VALUES descriptions the catalog reads come from it at the start.

// rpcFault is a JSON-RPC error object.
type rpcFault struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// UseSim puts the simulator behind the fake: its interfaces, their device lists, the VALUES
// descriptions of the device file (hm-simulator's paramsetDescriptions, keyed as the kit's
// paramset cache is) and the current LEVEL, LEVEL_2, STATE and CONFIG_PENDING of every channel as
// the state store's entries.
func (s *Server) UseSim(ctx context.Context, sim *Sim, devices string) error {
	procs := map[string]*ccusource.Client{}
	hc := &http.Client{Timeout: 30 * time.Second}
	var names []string
	for name, u := range sim.Interfaces() {
		if name == "VirtualDevices" {
			// the heating groups' interface: no links there
			continue
		}
		procs[name] = &ccusource.Client{URL: u, Client: hc}
		names = append(names, name)
	}
	sort.Strings(names)
	// HmIP-RF first: the status answers take the first interface for the radio's
	sort.SliceStable(names, func(i, j int) bool { return names[i] == "HmIP-RF" })
	descs, err := simDescriptions(devices)
	if err != nil {
		return err
	}
	l := s.Lite
	l.Interfaces = names
	l.Devices = map[string][]map[string]any{}
	for k, v := range descs {
		if strings.HasSuffix(k, "/VALUES") {
			l.Paramsets[k] = v
		}
	}
	l.State = nil
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, name := range names {
		raw, err := procs[name].Call(ctx, "listDevices")
		if err != nil {
			return fmt.Errorf("fakesys: listDevices on %s: %w", name, err)
		}
		list, _ := raw.([]any)
		for _, d := range list {
			m, ok := d.(map[string]any)
			if !ok {
				continue
			}
			l.Devices[name] = append(l.Devices[name], m)
			addr, _ := m["ADDRESS"].(string)
			if !strings.Contains(addr, ":") {
				continue
			}
			v, err := procs[name].Call(ctx, "getParamset", addr, "VALUES")
			if err != nil {
				continue
			}
			vals, _ := v.(map[string]any)
			for _, key := range []string{"LEVEL", "LEVEL_2", "STATE", "CONFIG_PENDING"} {
				if x, ok := vals[key]; ok {
					l.State = append(l.State, map[string]any{"interface": name, "address": addr, "datapoint": key, "value": x, "ts": now})
				}
			}
		}
	}
	s.mu.Lock()
	s.sim, s.procs = sim, procs
	s.mu.Unlock()
	return nil
}

// simDescriptions reads the device file's paramsetDescriptions.
func simDescriptions(path string) (map[string]map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f struct {
		Descriptions map[string]map[string]any `json:"paramsetDescriptions"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("fakesys: %s: %w", path, err)
	}
	return f.Descriptions, nil
}

// forwardLevel also sends a recorded setValue of a virtual receiver's STATE, LEVEL or LEVEL_2 to
// the simulator, whose device logic then combines the output: the output view's level and rule
// specs see the effect. Every other write stays only recorded.
func (s *Server) forwardLevel(ctx context.Context, iface, method, param string, body []byte) {
	if method != "setValue" || (param != "STATE" && param != "LEVEL" && param != "LEVEL_2") {
		return
	}
	_, _, params, err := decodeRequest(body)
	if err != nil || len(params) != 3 {
		return
	}
	addr, _ := params[0].(string)
	if !s.virtualReceiver(iface, addr) {
		return
	}
	_, _, _ = s.simCall(ctx, iface, method, params)
}

// virtualReceiver says whether the simulator's channel is a virtual receiver.
func (s *Server) virtualReceiver(iface, addr string) bool {
	s.mu.Lock()
	sim := s.procs[iface] != nil
	s.mu.Unlock()
	if !sim {
		return false
	}
	for _, d := range s.Lite.Devices[iface] {
		if d["ADDRESS"] == addr {
			t, _ := d["TYPE"].(string)
			return strings.HasSuffix(t, "_VIRTUAL_RECEIVER")
		}
	}
	return false
}

// simCall sends one call to the simulator's interface and answers lite-rpc's way: the result
// as JSON, or the process's fault, or -32000 when it does not answer.
func (s *Server) simCall(ctx context.Context, iface, method string, params []any) (any, *rpcFault, bool) {
	s.mu.Lock()
	p := s.procs[iface]
	s.mu.Unlock()
	if p == nil {
		return nil, nil, false
	}
	if method == "init" {
		return nil, &rpcFault{-32601, "init is not available remotely"}, true
	}
	v, err := p.Call(ctx, method, params...)
	var fault *ccusource.Fault
	switch {
	case errors.As(err, &fault):
		return nil, &rpcFault{fault.Code, fault.Message}, true
	case err != nil:
		return nil, &rpcFault{-32000, "the interface process does not answer: " + err.Error()}, true
	}
	return v, nil, true
}

// linkHints are the calls after which an interface process sends updateDevice with hint 1 (its
// links changed); a MASTER or LINK putParamset sends hint 0.
var linkHints = map[string]int{"addLink": 1, "removeLink": 1, "setLinkInfo": 1, "putParamset": 0}

// simRoutes are the specs' doors to the simulator: /dev/sim/{iface}/{method} makes a call as the
// interface process gets it (the parameters a JSON array) and sends the updateDevice the real
// one would; /dev/scenario/{call} is the simulator's scenario API.
func (s *Server) simRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /dev/sim/{iface}/{method}", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if len(strings.TrimSpace(string(body))) == 0 {
			body = []byte("[]")
		}
		iface, method := r.PathValue("iface"), r.PathValue("method")
		_, _, params, err := decodeRequest([]byte(fmt.Sprintf(`{"method":%q,"params":%s}`, method, body)))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, fault, ok := s.simCall(r.Context(), iface, method, params)
		if !ok {
			http.Error(w, "no simulator for "+iface, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if fault != nil {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(fault)
			return
		}
		s.linkHint(iface, method, params)
		_ = json.NewEncoder(w).Encode(map[string]any{"result": res})
	})
	// the next calls of a method are carried out and then answered with a timeout: {"iface",
	// "method", "times"} (times 0 clears)
	mux.HandleFunc("POST /dev/late", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Iface  string `json:"iface"`
			Method string `json:"method"`
			Times  int    `json:"times"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		if s.late == nil {
			s.late = map[string]int{}
		}
		s.late[body.Iface+"/"+body.Method] = body.Times
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /dev/scenario/{call}", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		sim := s.sim
		s.mu.Unlock()
		if sim == nil {
			http.Error(w, "no simulator", http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if len(strings.TrimSpace(string(body))) == 0 {
			body = []byte("[]")
		}
		res, status, err := sim.Control(r.Context(), r.PathValue("call"), body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(res)
	})
}

// linkHint sends the updateDevice an interface process sends after a call that changed links (hint
// 1) or a LINK or MASTER paramset (hint 0).
func (s *Server) linkHint(iface, method string, params []any) {
	hint, ok := linkHints[method]
	if !ok || len(params) == 0 {
		return
	}
	if method == "putParamset" && len(params) > 1 && params[1] == "VALUES" {
		return
	}
	var addrs []string
	for _, p := range params[:min(len(params), 2)] {
		if a, ok := p.(string); ok && strings.Contains(a, ":") {
			addrs = append(addrs, a)
		}
	}
	s.Lite.Push("updateDevice", map[string]any{"interface": iface, "addresses": addrs, "hint": hint, "ts": time.Now().UTC().Format(time.RFC3339Nano)})
}

// takeLate says whether this call is to be answered late (and counts it).
func (s *Server) takeLate(iface, method string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := iface + "/" + method
	if s.late[k] <= 0 {
		return false
	}
	s.late[k]--
	return true
}

// SeedLinks names the simulator's lab devices, with rooms, for the direct-link specs.
func (s *Server) SeedLinks(ctx context.Context) error {
	l := s.Lite
	l.Meta["enums"] = map[string]any{
		"room": map[string]any{"name": map[string]string{"de": "Räume", "en": "Rooms"}, "tree": []map[string]any{
			{"id": "wohnzimmer", "name": map[string]string{"de": "Wohnzimmer", "en": "Living room"}},
			{"id": "buero", "name": map[string]string{"de": "Büro", "en": "Office"}},
			{"id": "flur", "name": map[string]string{"de": "Flur", "en": "Hallway"}},
			{"id": "kueche", "name": map[string]string{"de": "Küche", "en": "Kitchen"}},
		}},
	}
	for _, n := range simNames {
		l.SetName(n[0], n[1], n[2:]...)
	}
	// the office's wall switch has not taken its configuration yet: in the state store and in
	// the simulator, which the page asks live (task 98)
	for _, e := range l.State {
		if e["address"] == "00000000000009:0" && e["datapoint"] == "CONFIG_PENDING" {
			e["value"] = true
		}
	}
	s.mu.Lock()
	sim := s.sim
	s.mu.Unlock()
	if sim != nil {
		if _, err := sim.Scenario(ctx, "setConfigPending", "hmip", "00000000000009", map[string]any{"sticky": true}); err != nil {
			return err
		}
	}
	// the switch actuator's first output: B (14:3) joins by AND, and the week program switches B
	// on on weekdays at 06:30 (TARGET_CHANNELS bit 1: the second virtual channel of the device)
	for _, c := range []struct {
		address string
		values  map[string]any
	}{
		{"00000000000014:3", map[string]any{"LOGIC_COMBINATION": 2}},
		{"00000000000014:33", map[string]any{
			"01_WP_WEEKDAY": 62, "01_WP_FIXED_HOUR": 6, "01_WP_FIXED_MINUTE": 30, "01_WP_LEVEL": map[string]any{"double": 1},
			"01_WP_TARGET_CHANNELS": 2, "01_WP_CONDITION": 0, "01_WP_DURATION_BASE": 7, "01_WP_DURATION_FACTOR": 31,
		}},
	} {
		_, _, params, err := decodeRequest(mustJSON(map[string]any{"method": "putParamset", "params": []any{c.address, "MASTER", c.values}}))
		if err != nil {
			return err
		}
		if _, fault, _ := s.simCall(ctx, "HmIP-RF", "putParamset", params); fault != nil {
			return fmt.Errorf("fakesys: seed %s: %s", c.address, fault.Message)
		}
	}
	return nil
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// simNames are the lab devices' names and rooms: reference, name, enum ids.
var simNames = [][]string{
	{"HmIP-RF.00000000000006", "Dimmer Wohnzimmer"},
	{"HmIP-RF.00000000000006:1", "Dimmer Wohnzimmer Taste oben"},
	{"HmIP-RF.00000000000006:2", "Dimmer Wohnzimmer Taste unten"},
	{"HmIP-RF.00000000000006:3", "Deckenlicht Wohnzimmer", "room/wohnzimmer"},
	{"HmIP-RF.00000000000011", "Wandtaster Wohnzimmer"},
	{"HmIP-RF.00000000000011:1", "Wandtaster Wohnzimmer links", "room/wohnzimmer"},
	{"HmIP-RF.00000000000011:2", "Wandtaster Wohnzimmer rechts", "room/wohnzimmer"},
	{"HmIP-RF.00000000000004", "Jalousie Büro"},
	{"HmIP-RF.00000000000004:1", "Jalousie Büro Taste oben"},
	{"HmIP-RF.00000000000004:2", "Jalousie Büro Taste unten"},
	{"HmIP-RF.00000000000004:4", "Jalousie Büro", "room/buero"},
	{"HmIP-RF.00000000000009", "Wandtaster Büro"},
	{"HmIP-RF.00000000000009:1", "Wandtaster Büro links", "room/buero"},
	{"HmIP-RF.00000000000009:2", "Wandtaster Büro rechts", "room/buero"},
	{"HmIP-RF.00000000000010", "Wandtaster Flur"},
	{"HmIP-RF.00000000000010:1", "Wandtaster Flur links", "room/flur"},
	{"HmIP-RF.00000000000010:2", "Wandtaster Flur rechts", "room/flur"},
	{"HmIP-RF.00000000000014", "Schaltaktor Verteiler"},
	{"HmIP-RF.00000000000014:2", "Licht Flur", "room/flur"},
	{"HmIP-RF.00000000000014:6", "Licht Treppe", "room/flur"},
	{"BidCos-RF.LAB0000002", "Steckdose Küche"},
	{"BidCos-RF.LAB0000002:1", "Kaffeemaschine", "room/kueche"},
}
