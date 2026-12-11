package fakesys

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// paramsetsFor is lite-rpc's POST /api/rpc/v1/paramsets/{iface} {addresses, paramset?}: the
// descriptions of the paramsets, each once by its key as the system's cache names it
// ("<interface>/<device type>/<firmware>/<version>/<channel type>/<paramset>"), and the addresses
// the process does not know in errors.
func (s *System) paramsetsFor(w http.ResponseWriter, r *http.Request) {
	iface := r.PathValue("iface")
	if _, ok := s.procs[iface]; !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown-interface"})
		return
	}
	var req struct {
		Addresses []string `json:"addresses"`
		Paramset  string   `json:"paramset"`
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err := json.Unmarshal(body, &req); err != nil || len(req.Addresses) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad-request", "message": "addresses: 1 or more"})
		return
	}
	if req.Paramset == "" {
		req.Paramset = "VALUES"
	}
	type desc struct {
		Type     string `json:"TYPE"`
		Parent   string `json:"PARENT"`
		Firmware string `json:"FIRMWARE"`
		Version  int    `json:"VERSION"`
	}
	read := func(addr string) (desc, *rpcError) {
		raw, rerr := s.Call(r.Context(), iface, "getDeviceDescription", addr)
		var d desc
		if rerr == nil {
			_ = json.Unmarshal(raw, &d)
		}
		return d, rerr
	}
	keys, sets, errs := map[string]string{}, map[string]json.RawMessage{}, map[string]string{}
	for _, addr := range req.Addresses {
		d, rerr := read(addr)
		if rerr != nil {
			if rerr.Code == -32000 {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "down", "message": rerr.Message})
				return
			}
			errs[addr] = rerr.Message
			continue
		}
		dev, chType := d, ""
		if d.Parent != "" {
			chType = d.Type
			if dev, rerr = read(d.Parent); rerr != nil {
				errs[addr] = rerr.Message
				continue
			}
		}
		raw, rerr := s.Call(r.Context(), iface, "getParamsetDescription", addr, req.Paramset)
		if rerr != nil {
			errs[addr] = rerr.Message
			continue
		}
		if !strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
			// a process that answers no description (the simulator's groups) has none
			errs[addr] = "no description of " + req.Paramset
			continue
		}
		key := strings.Join([]string{iface, dev.Type, dev.Firmware, fmt.Sprint(dev.Version), chType, req.Paramset}, "/")
		keys[addr], sets[key] = key, raw
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys, "paramsets": sets, "errors": errs})
}
