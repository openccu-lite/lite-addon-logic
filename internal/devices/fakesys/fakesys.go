package fakesys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/ccusource"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource/fakelite"
)

// Options configure the fake system.
type Options struct {
	// Sim is the simulator behind lite-rpc. Interfaces names the endpoints instead (a test with
	// an XML-RPC server of its own); with Sim they are Sim.Interfaces().
	Sim        *Sim
	Interfaces map[string]string
	// Token, when set, is the Bearer every API call must carry (the addon's token); "" takes any.
	Token string
	// Log takes what the fake has to say; nil says nothing.
	Log func(format string, args ...any)
	// Watch is how often the processes are asked whether they answer (an `interface` message
	// on the stream when that changes); 500 ms by default, negative: never.
	Watch time.Duration
	// NotifyEvery bounds the `firmware` messages per device as occulited does (10 s there): at most
	// one per this long, a change inside the window held and sent when it ends; 0 sends every one
	// at once (the page's tests set states faster than that).
	NotifyEvery time.Duration
	// NoGroups is a system without the heating groups' API: its routes answer 501 unsupported,
	// as occulited's do where hmipserver's group pages are missing.
	NoGroups bool
}

// System is the fake openccu-lite: lite-rpc forwarded to the interface processes (the
// simulator), the event stream fed from their callbacks, and the kit's fakelite for the rest.
type System struct {
	// Fake answers everything this package does not: /api/auth/v1/state (its Sessions and
	// APITokens), the metadata (SetName, the snapshot, the change stream, the object writes).
	Fake *fakelite.Server
	// Meta is the metadata store (the snapshot, the objects, the nodes, the change stream).
	Meta   *Meta
	o      Options
	names  []string
	procs  map[string]*ccusource.Client
	stream *stream

	mu sync.Mutex
	// replacing are the old devices of a replaceDevice under way ("<iface>.<address>"): their
	// deleteDevices does not remove their metadata, which moves to the new device
	replacing map[string]bool
	up        map[string]bool
	ready     map[string]bool
	calls     []string

	keys   keyServer
	fw     firmwareFake
	groups groupsFake

	cb    *http.Server
	cbURL string
	stop  chan struct{}
	once  sync.Once
}

// New starts the fake: a callback server on the loopback, registered with every interface
// process (init), so that their events and device changes come out of the event stream.
func New(ctx context.Context, o Options) (*System, error) {
	if o.Log == nil {
		o.Log = func(string, ...any) {}
	}
	ifaces := o.Interfaces
	if o.Sim != nil {
		ifaces = o.Sim.Interfaces()
	}
	if len(ifaces) == 0 {
		return nil, errors.New("fakesys: no interface")
	}
	s := &System{o: o, procs: map[string]*ccusource.Client{}, replacing: map[string]bool{}, up: map[string]bool{}, ready: map[string]bool{}, stop: make(chan struct{})}
	hc := &http.Client{Timeout: 60 * time.Second}
	for name, u := range ifaces {
		s.names = append(s.names, name)
		s.procs[name] = &ccusource.Client{URL: u, Client: hc}
		s.up[name] = true
	}
	sort.Strings(s.names)
	s.stream = newStream(s)
	s.Fake = fakelite.New()
	s.Fake.Interfaces = append([]string(nil), s.names...)
	s.Fake.Token = o.Token
	s.Meta = NewMeta()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		s.Fake.Close()
		return nil, err
	}
	s.cbURL = "http://" + l.Addr().String()
	s.cb = &http.Server{Handler: http.HandlerFunc(s.callback), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = s.cb.Serve(l) }()
	for _, name := range s.names {
		if _, err := s.procs[name].Call(ctx, "init", s.cbURL, name); err != nil {
			s.Close()
			return nil, fmt.Errorf("fakesys: init %s: %w", name, err)
		}
		s.mu.Lock()
		s.ready[name] = true
		s.mu.Unlock()
	}
	if o.Watch == 0 {
		o.Watch = 500 * time.Millisecond
	}
	if o.Watch > 0 {
		go s.watch(o.Watch)
	}
	return s, nil
}

// Close de-registers from the interface processes and stops the fake's servers (not the
// simulator: its owner closes it).
func (s *System) Close() {
	s.once.Do(func() { close(s.stop) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, name := range s.names {
		s.mu.Lock()
		reg := s.ready[name]
		s.mu.Unlock()
		if reg {
			_, _ = s.procs[name].Call(ctx, "init", s.cbURL, "")
		}
	}
	_ = s.cb.Close()
	s.stream.close()
	s.Fake.Close()
}

// Interfaces lists the interfaces the fake offers, sorted.
func (s *System) Interfaces() []string { return append([]string(nil), s.names...) }

// Calls lists every lite-rpc call forwarded, "<interface> <method>", oldest first.
func (s *System) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

// Handler is the system's HTTP API: lite-rpc's interface list, calls and event stream here,
// the rest fakelite's; and, with a simulator, /dev/scenario/<call> (its scenario API, the
// arguments as a JSON array) and /dev/ports for a test that plays the devices.
func (s *System) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/rpc/v1/interfaces", s.auth(s.interfaces))
	mux.HandleFunc("/api/rpc/v1/json/", s.auth(s.jsonrpc))
	mux.HandleFunc("/api/rpc/v1/events", s.auth(s.stream.serve))
	mux.HandleFunc("GET /api/rpc/v1/state", s.auth(s.state))
	mux.HandleFunc("POST /api/rpc/v1/paramsets/{iface}", s.auth(s.paramsetsFor))
	mux.HandleFunc("GET /api/system/v1/radio/hmip/pairing", s.auth(s.pairing))
	mux.HandleFunc("GET /api/system/v1/firmware", s.auth(s.firmware))
	mux.HandleFunc("GET /api/system/v1/radio/health", s.auth(s.health))
	s.Meta.register(mux, s.auth)
	if s.o.Sim != nil {
		mux.HandleFunc("POST /dev/scenario/{call}", s.scenario)
		mux.HandleFunc("GET /dev/ports", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, s.o.Sim.Ports) })
		mux.HandleFunc("PUT /dev/keyserver-mode/{mode}", func(w http.ResponseWriter, r *http.Request) {
			s.SetKeyServerMode(r.PathValue("mode"))
			writeJSON(w, http.StatusOK, map[string]string{"keyserver_mode": s.keys.get()})
		})
		mux.HandleFunc("PUT /dev/firmware/{iface}/{address}", s.setFirmware)
		mux.HandleFunc("PUT /dev/radio-busy/{iface}", s.setBusy)
		mux.HandleFunc("GET /api/system/v1/groups", s.auth(s.listGroups))
		mux.HandleFunc("GET /api/system/v1/groups/types", s.auth(s.listGroupTypes))
		mux.HandleFunc("GET /api/system/v1/groups/{id}", s.auth(s.getGroup))
		mux.HandleFunc("POST /api/system/v1/groups", s.auth(s.createGroup))
		mux.HandleFunc("PUT /api/system/v1/groups/{id}", s.auth(s.updateGroup))
		mux.HandleFunc("DELETE /api/system/v1/groups/{id}", s.auth(s.deleteGroup))
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && serveCatalog(w, r) {
			return
		}
		s.Fake.Config.Handler.ServeHTTP(w, r)
	})
	return mux
}

func (s *System) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.o.Token != "" && r.Header.Get("Authorization") != "Bearer "+s.o.Token {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthenticated"})
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// interfaces is GET /api/rpc/v1/interfaces: running is whether the last call reached the process.
// A process that was down is asked first and, when it answers again, registered again, as the
// system does when an interface comes back.
func (s *System) interfaces(w http.ResponseWriter, r *http.Request) {
	for _, n := range s.names {
		s.mu.Lock()
		down := !s.up[n]
		s.mu.Unlock()
		if down {
			s.revive(r.Context(), n)
		}
	}
	s.mu.Lock()
	out := make([]map[string]any, 0, len(s.names))
	for _, n := range s.names {
		out = append(out, map[string]any{"name": n, "protocol": "xmlrpc", "url_path": "/api/rpc/v1/xmlrpc/" + n, "running": s.up[n]})
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

// rpcError is lite-rpc's error object: an interface process's fault with its code, -32601 for a
// method lite-rpc does not pass on, -32000 for a process that does not answer.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Call sends one call to an interface process as lite-rpc does and answers the result as JSON.
func (s *System) Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, *rpcError) {
	p, ok := s.procs[iface]
	if !ok {
		return nil, &rpcError{-32602, "unknown interface " + iface}
	}
	if method == "init" {
		return nil, &rpcError{-32601, "init is not available remotely"}
	}
	s.mu.Lock()
	s.calls = append(s.calls, iface+" "+method)
	s.mu.Unlock()
	if method == "replaceDevice" && len(params) == 2 {
		// the system moves the old device's names and rooms to the new one (occulited)
		old, _ := params[0].(string)
		repl, _ := params[1].(string)
		s.mu.Lock()
		s.replacing[iface+"."+old] = true
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.replacing, iface+"."+old)
			s.mu.Unlock()
		}()
		v, err := p.Call(ctx, method, params...)
		if err == nil {
			s.Meta.MoveObjects(iface+"."+old, iface+"."+repl)
		}
		return s.answer(iface, method, params, v, err)
	}
	v, err := p.Call(ctx, method, params...)
	return s.answer(iface, method, params, v, err)
}

// answer turns a process's answer into lite-rpc's.
func (s *System) answer(iface, method string, params []any, v any, err error) (json.RawMessage, *rpcError) {
	var fault *ccusource.Fault
	switch {
	case errors.As(err, &fault):
		s.setUp(iface, true)
		return nil, &rpcError{fault.Code, fault.Message}
	case err != nil:
		s.setUp(iface, false)
		return nil, &rpcError{-32000, "the interface process does not answer: " + err.Error()}
	}
	s.setUp(iface, true)
	b, err := json.Marshal(v)
	if err != nil {
		return nil, &rpcError{-32603, err.Error()}
	}
	return s.patchFirmware(iface, method, params, b), nil
}

// revive asks a process that was down whether it answers again, and registers with it once it does.
func (s *System) revive(ctx context.Context, iface string) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := s.procs[iface].Call(ctx, "system.listMethods"); err != nil {
		return
	}
	if _, err := s.procs[iface].Call(ctx, "init", s.cbURL, iface); err != nil {
		s.o.Log("fakesys: %s answers again, but its init failed: %v", iface, err)
	}
	s.setUp(iface, true)
}

// setUp records whether a process answers; a change is an `interface` message on the stream.
func (s *System) setUp(iface string, up bool) {
	s.mu.Lock()
	was := s.up[iface]
	s.up[iface] = up
	s.mu.Unlock()
	if was != up {
		state := "down"
		if up {
			state = "up"
		}
		s.stream.push("interface", map[string]any{"interface": iface, "state": state, "ts": time.Now().UTC().Format(time.RFC3339Nano)})
	}
}

// jsonrpc is POST /api/rpc/v1/json/{iface}: JSON-RPC 2.0, the parameters turned into XML-RPC's
// types (a whole number an i4, a fraction and {"double": n} a double).
func (s *System) jsonrpc(w http.ResponseWriter, r *http.Request) {
	iface := strings.TrimPrefix(r.URL.Path, "/api/rpc/v1/json/")
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method"})
		return
	}
	if _, ok := s.procs[iface]; !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown-interface"})
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	method, id, params, err := decodeRequest(body)
	out := map[string]any{"jsonrpc": "2.0", "id": id}
	if err != nil {
		out["error"] = rpcError{-32700, err.Error()}
	} else if res, rerr := s.Call(r.Context(), iface, method, params...); rerr != nil {
		out["error"] = rerr
	} else {
		out["result"] = res
	}
	writeJSON(w, http.StatusOK, out)
}

// scenario hands /dev/scenario/{call} on to the simulator's control port.
func (s *System) scenario(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if len(strings.TrimSpace(string(body))) == 0 {
		body = []byte("[]")
	}
	res, status, err := s.o.Sim.Control(r.Context(), r.PathValue("call"), body)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(res)
}

// --- the interface processes' callbacks ------------------------------------------------

func (s *System) callback(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	w.Header().Set("Content-Type", "text/xml")
	if err != nil {
		_, _ = w.Write(ccusource.MarshalFault(-32700, err.Error()))
		return
	}
	method, params, err := ccusource.UnmarshalCall(body)
	if err != nil {
		_, _ = w.Write(ccusource.MarshalFault(-32700, err.Error()))
		return
	}
	out, err := ccusource.MarshalResponse(s.dispatch(method, params))
	if err != nil {
		_, _ = w.Write(ccusource.MarshalFault(-32603, err.Error()))
		return
	}
	_, _ = w.Write(out)
}

func (s *System) dispatch(method string, p []any) any {
	iface := str(p, 0)
	s.mu.Lock()
	ready := s.ready[iface]
	s.mu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	switch method {
	case "system.multicall":
		calls, _ := first(p).([]any)
		out := make([]any, 0, len(calls))
		for _, c := range calls {
			m, _ := c.(map[string]any)
			name, _ := m["methodName"].(string)
			args, _ := m["params"].([]any)
			out = append(out, []any{s.dispatch(name, args)})
		}
		return out
	case "listDevices":
		// what this client knows: nothing; the process then sends its devices as newDevices,
		// which the stream leaves out until the registration is through (a client of the fake
		// asks listDevices itself)
		return []any{}
	case "event":
		if len(p) >= 4 {
			s.stream.push("event", map[string]any{"interface": iface, "address": str(p, 1), "key": str(p, 2), "value": p[3], "ts": now})
		}
	case "newDevices", "deleteDevices", "readdedDevice":
		if !ready {
			return ""
		}
		var addrs []string
		list, _ := at(p, 1).([]any)
		for _, e := range list {
			switch x := e.(type) {
			case string:
				addrs = append(addrs, x)
			case map[string]any:
				if a, ok := x["ADDRESS"].(string); ok {
					addrs = append(addrs, a)
				}
			}
		}
		s.stream.push(method, map[string]any{"interface": iface, "addresses": addrs, "ts": now})
		if method == "deleteDevices" {
			s.forget(iface, addrs)
		}
	case "updateDevice":
		hint, _ := at(p, 2).(int)
		s.stream.push(method, map[string]any{"interface": iface, "addresses": []string{str(p, 1)}, "hint": hint, "ts": now})
	case "replaceDevice":
		s.stream.push(method, map[string]any{"interface": iface, "addresses": []string{str(p, 1), str(p, 2)}, "old": str(p, 1), "new": str(p, 2), "ts": now})
	case "system.listMethods":
		return []any{"system.multicall", "system.listMethods", "event", "listDevices", "newDevices", "deleteDevices", "updateDevice", "replaceDevice", "readdedDevice"}
	}
	return ""
}

// forget removes the metadata of deleted devices and their channels, as the system does
// (occulited, after a grace in which an exchange may still claim them; here at once), but not of
// a device an exchange is moving.
func (s *System) forget(iface string, addrs []string) {
	for _, a := range addrs {
		dev, _, _ := strings.Cut(a, ":")
		s.mu.Lock()
		moving := s.replacing[iface+"."+dev]
		s.mu.Unlock()
		if !moving {
			s.Meta.DeleteObject(iface + "." + a)
		}
	}
}

func at(p []any, i int) any {
	if i < len(p) {
		return p[i]
	}
	return nil
}

func first(p []any) any { return at(p, 0) }

func str(p []any, i int) string {
	s, _ := at(p, i).(string)
	return s
}
