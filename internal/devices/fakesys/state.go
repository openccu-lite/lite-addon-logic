package fakesys

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/ccusource"
)

// current answers the stream's position: the id of its last message.
func (st *stream) current() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.boot + "-" + strconv.FormatInt(st.seq, 10)
}

// state is GET /api/rpc/v1/state as an addon reads it: the values of the devices' maintenance
// channels (:0), read from the interface processes at the request - the system's store keeps
// them from its sweeps and the events, which comes to the same for the simulator. Filters
// interface=, address= (a device matches its channels) and datapoint= (alias key=); one page;
// event_id is the stream's position taken before the reads.
func (s *System) state(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ifaces, addrs, keys := list(q["interface"]), list(q["address"]), list(append(q["datapoint"], q["key"]...))
	pos := s.stream.current()
	entries := []map[string]any{}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, iface := range s.names {
		if len(ifaces) > 0 && !has(ifaces, iface) || !s.isUp(iface) {
			continue
		}
		res, rerr := s.Call(r.Context(), iface, "listDevices")
		if rerr != nil {
			continue
		}
		var descs []struct {
			Address string `json:"ADDRESS"`
			Parent  string `json:"PARENT"`
		}
		_ = json.Unmarshal(res, &descs)
		for _, d := range descs {
			if d.Parent != "" {
				continue
			}
			if len(addrs) > 0 && !has(addrs, d.Address) && !has(addrs, d.Address+":0") {
				continue
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			vals, rerr := s.Call(ctx, iface, "getParamset", d.Address+":0", "VALUES")
			cancel()
			if rerr != nil {
				continue
			}
			var m map[string]json.RawMessage
			if json.Unmarshal(vals, &m) != nil {
				continue
			}
			for k, v := range m {
				if len(keys) > 0 && !has(keys, k) {
					continue
				}
				entries = append(entries, map[string]any{"interface": iface, "address": d.Address + ":0", "datapoint": k, "value": v,
					"ts": now, "lc": now, "confirmed": true, "source": "sweep"})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "total": len(entries), "unconfirmed": 0, "event_id": pos, "sweeps": map[string]any{}})
}

func (s *System) isUp(iface string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.up[iface]
}

// watch asks every interface process every interval whether it answers, as the system notices a
// process that stops or comes back: a change is an `interface` message on the stream (down, or up
// after the registration was made again).
func (s *System) watch(interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
		for _, n := range s.names {
			if s.isUp(n) {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_, err := s.procs[n].Call(ctx, "system.listMethods")
				cancel()
				var fault *ccusource.Fault
				if err != nil && !errors.As(err, &fault) {
					s.setUp(n, false)
				}
			} else {
				s.revive(context.Background(), n)
			}
		}
	}
}
