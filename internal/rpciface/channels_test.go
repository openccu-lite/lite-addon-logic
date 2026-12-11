package rpciface

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// channeler is a lister that also keeps the variables' channels as the metadata would.
type channeler struct {
	lister
	cmu      sync.Mutex
	chans    map[string]string
	pushed   []map[string]string
	failRead int
	failPush int
	old      bool // a system before occulited task 232: no namespace
	got      chan struct{}
}

func newChanneler(known map[string]string) *channeler {
	return &channeler{lister: lister{known: map[string]string{}}, chans: known, got: make(chan struct{}, 100)}
}

func (c *channeler) KnownChannels(context.Context) (map[string]string, error) {
	c.cmu.Lock()
	defer c.cmu.Unlock()
	if c.failRead > 0 {
		c.failRead--
		return nil, errors.New("503")
	}
	out := map[string]string{}
	for k, v := range c.chans {
		out[k] = v
	}
	return out, nil
}

func (c *channeler) PushChannels(_ context.Context, set map[string]string) error {
	c.cmu.Lock()
	defer func() { c.got <- struct{}{} }()
	defer c.cmu.Unlock()
	c.pushed = append(c.pushed, set)
	switch {
	case c.old:
		return ErrNoNamespace
	case c.failPush > 0:
		c.failPush--
		return errors.New("503")
	}
	for k, v := range set {
		if v == "" {
			delete(c.chans, k)
		} else {
			c.chans[k] = v
		}
	}
	return nil
}

func (c *channeler) next(t *testing.T) map[string]string {
	t.Helper()
	select {
	case <-c.got:
	case <-time.After(5 * time.Second):
		t.Fatal("no channels were written")
	}
	c.cmu.Lock()
	defer c.cmu.Unlock()
	return c.pushed[len(c.pushed)-1]
}

func (c *channeler) quiet(t *testing.T) {
	t.Helper()
	select {
	case <-c.got:
		t.Fatalf("channels written: %v", c.pushed[len(c.pushed)-1])
	case <-time.After(100 * time.Millisecond):
	}
}

func bind(f *fake, key, channel string, helper bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range f.vars {
		if v.Def != nil && v.Def.Key == key {
			if helper {
				v.Def.Helper = &model.Helper{Channel: channel}
			} else {
				v.Def.Channel = channel
			}
		}
	}
}

// A variable's channel (task 65): LOGIC_CHANNEL in its description in the system's form, a
// device helper's variable bound to its device's channel, meta.logic.channel written where it
// differs and removed where a variable lost it; a change is an updateDevice, never a new device.
func TestChannels(t *testing.T) {
	f := newFake()
	bind(f, "regen", "HmIP-RF/0001D3C99C3C93:4", false)
	bind(f, "temperatur", "HmIP-RF/000A1B2C3D4E01:1", true)
	c := newChanneler(map[string]string{"Logic.var-temperatur:1": "HmIP-RF.000A1B2C3D4E01:1", "Logic.var-weg:1": "BidCos-RF.X:1"})
	h := start(t, Options{Backend: f, Names: c, Retry: 20 * time.Millisecond})
	if got := c.next(t); !reflect.DeepEqual(got, map[string]string{"Logic.var-regen:1": "HmIP-RF.0001D3C99C3C93:4"}) {
		t.Fatalf("the first channels: %v", got)
	}
	desc := h.ok("getDeviceDescription", "var-regen").(map[string]any)
	if desc[FieldChannel] != "HmIP-RF.0001D3C99C3C93:4" {
		t.Errorf("the description: %v", desc)
	}
	if d := h.ok("getDeviceDescription", "var-modus").(map[string]any); d[FieldChannel] != nil {
		t.Errorf("an unbound variable: %v", d)
	}
	if d := h.ok("getDeviceDescription", "var-temperatur").(map[string]any); d[FieldChannel] != "HmIP-RF.000A1B2C3D4E01:1" {
		t.Errorf("a helper's variable: %v", d)
	}
	fw := desc["FIRMWARE"]

	// a subscriber hears an updateDevice when the channel changes; the firmware stays
	cl := newClient(t)
	cl.knows = h.ok("listDevices").([]any)
	h.ok("init", cl.srv.URL, "x")
	cl.wait(1)
	cl.take()
	bind(f, "regen", "", false)
	h.s.Changed()
	if got := c.next(t); !reflect.DeepEqual(got, map[string]string{"Logic.var-regen:1": ""}) {
		t.Errorf("a channel taken away: %v", got)
	}
	cl.until("updateDevice x var-regen 0")
	if d := h.ok("getDeviceDescription", "var-regen").(map[string]any); d[FieldChannel] != nil || d["FIRMWARE"] != fw {
		t.Errorf("after: %v", d)
	}
	// nothing to do: nothing written
	h.s.Changed()
	c.quiet(t)
}

// A system that takes no namespace (before occulited task 232) is told once; a failure is tried
// again, as the names are.
func TestChannelsOldSystemAndRetry(t *testing.T) {
	f := newFake()
	bind(f, "regen", "HmIP-RF/0001D3C99C3C93:4", false)
	c := newChanneler(map[string]string{})
	c.old = true
	h := start(t, Options{Backend: f, Names: c, Retry: 20 * time.Millisecond})
	c.next(t)
	bind(f, "modus", "HmIP-RF/0001D3C99C3C93:5", false)
	h.s.Changed()
	c.quiet(t)
	if log := h.logged(); strings.Count(log, "takes no metadata namespace") != 1 {
		t.Errorf("log: %s", log)
	}

	f = newFake()
	bind(f, "regen", "HmIP-RF/0001D3C99C3C93:4", false)
	c = newChanneler(map[string]string{})
	c.failRead, c.failPush = 1, 1
	h = start(t, Options{Backend: f, Names: c, Retry: 20 * time.Millisecond})
	c.next(t) // the push that fails
	if got := c.next(t); got["Logic.var-regen:1"] != "HmIP-RF.0001D3C99C3C93:4" {
		t.Errorf("retried: %v", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(h.logged(), "the channels are written") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if log := h.logged(); !strings.Contains(log, "the channels the system holds could not be read") || !strings.Contains(log, "the channels are written") {
		t.Errorf("log: %s", log)
	}
}

func TestMetaNamesChannels(t *testing.T) {
	var got map[string]any
	status, answer := http.StatusOK, `{"objects":{"Logic.var-regen:1":{"name":"Regen","meta":{"logic":{"channel":"HmIP-RF.0001:4"}}},"Logic.var-x:1":{"meta":{"control":{"icon":"x"}}},"HmIP-RF.0001:4":{"meta":{"logic":{"channel":"no"}}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(answer))
			return
		}
		if r.URL.Path != "/api/meta/v1/interfaces/Logic/objects:bulk" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		switch status {
		case http.StatusOK:
		case http.StatusUnprocessableEntity:
			http.Error(w, `{"error":"invalid-body","message":"only the name of an object can be set here, not meta"}`, status)
		default:
			http.Error(w, `{"error":"x"}`, status)
		}
	}))
	defer srv.Close()
	m := MetaNames{Client: srv.Client(), Base: srv.URL}
	known, err := m.KnownChannels(context.Background())
	if err != nil || !reflect.DeepEqual(known, map[string]string{"Logic.var-regen:1": "HmIP-RF.0001:4"}) {
		t.Errorf("known: %v %v", known, err)
	}
	if err := m.PushChannels(context.Background(), map[string]string{"Logic.var-regen:1": "HmIP-RF.0001:5", "Logic.var-x:1": ""}); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"set": map[string]any{"Logic.var-regen:1": map[string]any{"meta": map[string]any{"logic": map[string]any{"channel": "HmIP-RF.0001:5"}}}, "Logic.var-x:1": map[string]any{"meta": map[string]any{"logic": nil}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the body: %v", got)
	}
	status = http.StatusUnprocessableEntity
	if err := m.PushChannels(context.Background(), map[string]string{"Logic.var-regen:1": "x"}); !errors.Is(err, ErrNoNamespace) {
		t.Errorf("an older system: %v", err)
	}
	status = http.StatusForbidden
	if err := m.PushChannels(context.Background(), map[string]string{"Logic.var-regen:1": "x"}); err == nil || errors.Is(err, ErrNoNamespace) || !strings.Contains(err.Error(), "403") {
		t.Errorf("403: %v", err)
	}
	if _, err := m.KnownChannels(context.Background()); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("known 403: %v", err)
	}
	status, answer = http.StatusOK, `{"objects":`
	if _, err := m.KnownChannels(context.Background()); err == nil {
		t.Error("a cut answer")
	}
	srv.Close()
	if _, err := m.KnownChannels(context.Background()); err == nil {
		t.Error("an unreachable system")
	}
	if err := m.PushChannels(context.Background(), map[string]string{"a": "b"}); err == nil {
		t.Error("an unreachable system")
	}
	bad := MetaNames{Client: http.DefaultClient, Base: "http://bad host\x7f"}
	if _, err := bad.KnownChannels(context.Background()); err == nil {
		t.Error("a URL that is none")
	}
	if err := bad.PushChannels(context.Background(), nil); err == nil {
		t.Error("a URL that is none")
	}
}
