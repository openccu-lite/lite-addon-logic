package fakesys

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// stream is lite-rpc's event stream (GET /api/rpc/v1/events) as system-api.md describes it, as
// far as an addon reads it: `: connected`, `hello` first, the messages with ids
// `<boot>-<seq>`, a ring for the resume by Last-Event-ID (`resync gap` when it does not reach
// back, `resync boot` for another boot), `?devices=1`'s snapshot (one newDevices per interface,
// without an id), the filters interface=, address=, key= and type=, and `: ping` every Ping.
type stream struct {
	s    *System
	mu   sync.Mutex
	boot string
	seq  int64
	ring []sseMsg
	subs map[chan sseMsg]struct{}
	// Ping is the heartbeat's interval.
	ping time.Duration
}

type sseMsg struct {
	id, event, data string
	// the fields the filters look at
	iface, address, key string
}

// ringSize is how many messages the ring keeps for a resume.
const ringSize = 5000

func newStream(s *System) *stream {
	return &stream{s: s, boot: strconv.FormatInt(time.Now().UnixNano(), 36), subs: map[chan sseMsg]struct{}{}, ping: 15 * time.Second}
}

// push sends a message to every stream and keeps it in the ring.
func (st *stream) push(event string, data map[string]any) {
	b, _ := json.Marshal(data)
	m := sseMsg{event: event, data: string(b)}
	m.iface, _ = data["interface"].(string)
	m.address, _ = data["address"].(string)
	m.key, _ = data["key"].(string)
	if addrs, ok := data["addresses"].([]string); ok && len(addrs) > 0 {
		m.address = addrs[0]
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.seq++
	m.id = st.boot + "-" + strconv.FormatInt(st.seq, 10)
	st.ring = append(st.ring, m)
	if len(st.ring) > ringSize {
		st.ring = st.ring[len(st.ring)-ringSize:]
	}
	for ch := range st.subs {
		select {
		case ch <- m:
		default:
		}
	}
}

// close ends every open stream.
func (st *stream) close() {
	st.mu.Lock()
	defer st.mu.Unlock()
	for ch := range st.subs {
		close(ch)
		delete(st.subs, ch)
	}
}

// filter is a stream's query: AND across kinds, OR within one; a device address matches its
// channels.
type filter struct {
	ifaces, addresses, keys, types []string
}

func list(q []string) []string {
	var out []string
	for _, v := range q {
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
	}
	return out
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (f filter) admits(m sseMsg) bool {
	if m.event == "hello" || m.event == "resync" {
		return true
	}
	if len(f.types) > 0 && !has(f.types, m.event) {
		return false
	}
	if len(f.ifaces) > 0 && m.iface != "" && !has(f.ifaces, m.iface) {
		return false
	}
	if len(f.addresses) > 0 && m.address != "" {
		dev, _, _ := strings.Cut(m.address, ":")
		if !has(f.addresses, m.address) && !has(f.addresses, dev) {
			return false
		}
	}
	if len(f.keys) > 0 && (m.event == "event" || m.event == "state") && !has(f.keys, m.key) {
		return false
	}
	return true
}

func (st *stream) serve(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	q := r.URL.Query()
	f := filter{ifaces: list(q["interface"]), addresses: list(q["address"]), keys: list(append(q["key"], q["datapoint"]...)), types: list(q["type"])}
	last := r.Header.Get("Last-Event-ID")
	if last == "" {
		last = q.Get("last_event_id")
	}
	// the snapshot first: one listDevices per interface, before the stream is subscribed, so
	// that a device change during it is not lost (it comes after the snapshot, perhaps twice)
	var snapshot []sseMsg
	if q.Get("devices") == "1" {
		for _, iface := range st.s.names {
			if len(f.ifaces) > 0 && !has(f.ifaces, iface) {
				continue
			}
			res, rerr := st.s.Call(r.Context(), iface, "listDevices")
			if rerr != nil {
				continue
			}
			snapshot = append(snapshot, sseMsg{event: "newDevices", iface: iface, data: fmt.Sprintf(`{"interface":%q,"devices":%s}`, iface, res)})
		}
	}
	ch := make(chan sseMsg, 1024)
	st.mu.Lock()
	ifaces := make([]map[string]string, 0, len(st.s.names))
	for _, n := range st.s.names {
		ifaces = append(ifaces, map[string]string{"name": n, "state": "up"})
	}
	hello, _ := json.Marshal(map[string]any{"boot_id": st.boot, "seq": st.seq, "interfaces": ifaces, "buffer": map[string]int{"seconds": 300, "events": ringSize}})
	helloMsg := sseMsg{id: st.boot + "-" + strconv.FormatInt(st.seq, 10), event: "hello", data: string(hello)}
	var replay []sseMsg
	resync := ""
	if last != "" {
		boot, seqStr, _ := strings.Cut(last, "-")
		lastSeq, err := strconv.ParseInt(seqStr, 10, 64)
		switch {
		case boot != st.boot:
			resync = "boot"
		case err != nil:
			resync = "gap"
		default:
			if len(st.ring) > 0 && seqOf(st.ring[0].id) > lastSeq+1 {
				resync = "gap"
			}
			for _, m := range st.ring {
				if seqOf(m.id) > lastSeq {
					replay = append(replay, m)
				}
			}
		}
	}
	st.subs[ch] = struct{}{}
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		if _, ok := st.subs[ch]; ok {
			delete(st.subs, ch)
			close(ch)
		}
		st.mu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	write := func(m sseMsg) {
		if !f.admits(m) {
			return
		}
		if m.id != "" {
			fmt.Fprintf(w, "id: %s\n", m.id)
		}
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.event, m.data)
	}
	fmt.Fprint(w, ": connected\n\n")
	write(helloMsg)
	if resync != "" {
		write(sseMsg{event: "resync", data: fmt.Sprintf(`{"reason":%q}`, resync)})
	}
	for _, m := range snapshot {
		write(m)
	}
	for _, m := range replay {
		write(m)
	}
	fl.Flush()
	ping := time.NewTicker(st.ping)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		case m, ok := <-ch:
			if !ok {
				return
			}
			write(m)
			fl.Flush()
		}
	}
}

func seqOf(id string) int64 {
	_, s, _ := strings.Cut(id, "-")
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
