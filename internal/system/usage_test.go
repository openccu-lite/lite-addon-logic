package system_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/fakesys"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
	"github.com/openccu-lite/lite-addon-logic/internal/system"
)

func ref(s string) model.Ref {
	r, err := model.ParseRef(s)
	if err != nil {
		panic(err)
	}
	return r
}

type usesSink struct {
	mu   sync.Mutex
	uses map[model.Ref]int
}

func (s *usesSink) LineUses() map[model.Ref]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[model.Ref]int{}
	for k, v := range s.uses {
		out[k] = v
	}
	return out
}

func (s *usesSink) set(uses map[model.Ref]int) {
	s.mu.Lock()
	s.uses = uses
	s.mu.Unlock()
}

// usageCaller answers reportValueUsage like hmipserver - one count per datapoint, set - or as
// told: false, an error.
type usageCaller struct {
	mu     sync.Mutex
	calls  []string
	counts map[string]int
	answer func(address string) (json.RawMessage, error)
}

func (c *usageCaller) Call(_ context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	call := fmt.Sprintf("%s %s %v", iface, method, params)
	c.calls = append(c.calls, call)
	if c.answer != nil {
		if raw, err := c.answer(params[0].(string)); raw != nil || err != nil {
			return raw, err
		}
	}
	if c.counts == nil {
		c.counts = map[string]int{}
	}
	key := fmt.Sprintf("%s/%s/%s", iface, params[0], params[1])
	if n := params[2].(int); n == 0 {
		delete(c.counts, key)
	} else {
		c.counts[key] = n
	}
	return json.RawMessage("true"), nil
}

func (c *usageCaller) take() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.calls
	c.calls = nil
	return out
}

func (c *usageCaller) count() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]int{}
	for k, v := range c.counts {
		out[k] = v
	}
	return out
}

func TestKeyUses(t *testing.T) {
	got := system.KeyUses(map[model.Ref]int{
		ref("HmIP-RF/000A1B2C3D4E05:1/PRESS_SHORT"):  2,
		ref("HmIP-RF/000A1B2C3D4E05:2/PRESS_LONG"):   1,
		ref("HmIP-RF/000A1B2C3D4E14:1/PRESS_UNLOCK"): 1,
		ref("HmIP-RF/000A1B2C3D4E05:3/PRESS_SHORT"):  0,
		ref("BidCos-RF/NEQ0000009:1/PRESS_SHORT"):    1, // BidCos reports without
		ref("HmIP-RF/000A1B2C3D4E02:1/STATE"):        3, // no key
		ref("Logic/LGC0000001:1/PRESS_SHORT"):        1,
	})
	if len(got) != 3 || got[ref("HmIP-RF/000A1B2C3D4E05:1/PRESS_SHORT")] != 2 || got[ref("HmIP-RF/000A1B2C3D4E14:1/PRESS_UNLOCK")] != 1 {
		t.Errorf("KeyUses: %v", got)
	}
}

// The counting: the number of uses is set, only what changed is said, 0 when the last goes.
func TestUsageSync(t *testing.T) {
	short, long := ref("HmIP-RF/000A1B2C3D4E05:1/PRESS_SHORT"), ref("HmIP-RF/000A1B2C3D4E05:2/PRESS_LONG")
	sink := &usesSink{uses: map[model.Ref]int{short: 2, long: 1, ref("HmIP-RF/000A1B2C3D4E02:1/STATE"): 1}}
	lite := &usageCaller{}
	var logs []string
	u := &system.Usage{Lite: lite, Sink: sink, Log: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	ctx := context.Background()
	if !u.Sync(ctx) {
		t.Fatal("not all taken")
	}
	if got := strings.Join(lite.take(), "|"); got != "HmIP-RF reportValueUsage [000A1B2C3D4E05:1 PRESS_SHORT 2]|HmIP-RF reportValueUsage [000A1B2C3D4E05:2 PRESS_LONG 1]" {
		t.Errorf("the calls: %s", got)
	}
	if told := u.Told(); len(told) != 2 || told[short] != 2 {
		t.Errorf("Told: %v", told)
	}
	// nothing changed: nothing is said
	if !u.Sync(ctx) || len(lite.take()) != 0 {
		t.Error("an unchanged set was said again")
	}
	// one of the two programs goes: 1; the other key's last use goes: 0
	sink.set(map[model.Ref]int{short: 1})
	u.Sync(ctx)
	if got := strings.Join(lite.take(), "|"); got != "HmIP-RF reportValueUsage [000A1B2C3D4E05:1 PRESS_SHORT 1]|HmIP-RF reportValueUsage [000A1B2C3D4E05:2 PRESS_LONG 0]" {
		t.Errorf("the calls: %s", got)
	}
	// the last goes
	sink.set(nil)
	u.Sync(ctx)
	if got := strings.Join(lite.take(), "|"); got != "HmIP-RF reportValueUsage [000A1B2C3D4E05:1 PRESS_SHORT 0]" {
		t.Errorf("the calls: %s", got)
	}
	if len(u.Told()) != 0 || len(lite.count()) != 0 {
		t.Errorf("left: %v %v", u.Told(), lite.count())
	}
	if len(logs) != 2 || !strings.Contains(logs[0], "PRESS_SHORT = 2: taken") {
		t.Errorf("the log (one line per datapoint, when what it says changes): %q", logs)
	}
}

// What the process does not take, a failed call and a refusal by lite-rpc are said again; each
// is logged once; the refusal stops the round.
func TestUsageNotTaken(t *testing.T) {
	a, b := ref("HmIP-RF/000A1B2C3D4E05:1/PRESS_SHORT"), ref("HmIP-RF/000A1B2C3D4E06:1/PRESS_SHORT")
	sink := &usesSink{uses: map[model.Ref]int{a: 1, b: 1}}
	mode := "false"
	var mu sync.Mutex
	lite := &usageCaller{answer: func(address string) (json.RawMessage, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case mode == "refused":
			return nil, &litesource.RPCError{Code: -32601, Message: "not permitted"}
		case mode == "false" && address == "000A1B2C3D4E05:1":
			return json.RawMessage("false"), nil
		case mode == "error" && address == "000A1B2C3D4E05:1":
			return nil, errors.New("the process is down")
		}
		return nil, nil
	}}
	var logs []string
	u := &system.Usage{Lite: lite, Sink: sink, Log: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	ctx := context.Background()
	if u.Sync(ctx) {
		t.Fatal("a false counted as taken")
	}
	if told := u.Told(); len(told) != 1 || told[b] != 1 {
		t.Errorf("Told: %v", told)
	}
	lite.take()
	u.Sync(ctx)
	if got := lite.take(); len(got) != 1 || !strings.Contains(got[0], "000A1B2C3D4E05:1") {
		t.Errorf("the second round says only what was not taken: %v", got)
	}
	mu.Lock()
	mode = "error"
	mu.Unlock()
	u.Sync(ctx)
	u.Sync(ctx)
	mu.Lock()
	mode = "refused"
	mu.Unlock()
	sink.set(map[model.Ref]int{a: 1, b: 2})
	for range 3 {
		if u.Sync(ctx) {
			t.Error("a refusal counted as taken")
		}
	}
	if got := lite.take(); len(got) != 2+3 {
		t.Errorf("two failed calls, then a refusal ends each round at its first call: %d calls", len(got))
	}
	want := []string{"E05:1/PRESS_SHORT = 1: not taken yet", "E06:1/PRESS_SHORT = 1: taken", "= 1: failed: the process is down", "does not let the addon"}
	if len(logs) != len(want) {
		t.Fatalf("the log: %q", logs)
	}
	for i, w := range want {
		if !strings.Contains(logs[i], w) {
			t.Errorf("log %d: %q, want %q", i, logs[i], w)
		}
	}
	// the system is updated: everything is taken, and a later refusal is said again
	mu.Lock()
	mode = ""
	mu.Unlock()
	if !u.Sync(ctx) || u.Told()[b] != 2 {
		t.Errorf("after the update: %v", u.Told())
	}
	mu.Lock()
	mode = "refused"
	mu.Unlock()
	sink.set(nil)
	u.Sync(ctx)
	if !strings.Contains(logs[len(logs)-1], "does not let the addon") || len(logs) != len(want)+2 {
		t.Errorf("the log after the update: %q", logs[len(want):])
	}
	// a cancelled context ends a round without a word
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	n := len(logs)
	if u.Sync(cctx) || len(logs) != n {
		t.Error("a cancelled round")
	}
}

// Run: at the start, on a kick, and again after Retry while something was not taken.
func TestUsageRun(t *testing.T) {
	a := ref("HmIP-RF/000A1B2C3D4E05:1/PRESS_SHORT")
	sink := &usesSink{uses: map[model.Ref]int{a: 1}}
	var mu sync.Mutex
	refuse := true
	lite := &usageCaller{answer: func(string) (json.RawMessage, error) {
		mu.Lock()
		defer mu.Unlock()
		if refuse {
			return json.RawMessage("false"), nil
		}
		return nil, nil
	}}
	u := &system.Usage{Lite: lite, Sink: sink, Retry: 30 * time.Millisecond, Timeout: time.Second}
	u.Kick() // before Run: not lost, not doubled
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
	waitFor(t, "the retries", func() bool { return len(lite.calls0()) >= 3 })
	mu.Lock()
	refuse = false
	mu.Unlock()
	waitFor(t, "taken", func() bool { return u.Told()[a] == 1 })
	lite.take()
	sink.set(map[model.Ref]int{a: 2})
	u.Kick()
	waitFor(t, "the kick", func() bool { return u.Told()[a] == 2 })
	time.Sleep(100 * time.Millisecond)
	if got := lite.take(); len(got) != 1 {
		t.Errorf("after the kick (no retries once taken): %v", got)
	}
	cancel()
	<-done
}

func (c *usageCaller) calls0() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.calls...)
}

const keyProgram = `name: %s
active: true
rules:
  - when:
      all:
        - all:
            - device: HmIP-RF/000A1B2C3D4E05:1/PRESS_SHORT
              is: true
              trigger: update
            - device: BidCos-RF/NEQ0000009:1/PRESS_SHORT
              is: true
              trigger: update
    then:
      - variable: licht
        to: true
`

// The whole way against the fake system: a key used by two programs is told 2, one deleted 1,
// both deleted 0 (the fake then holds nothing); BidCos keys are not told; a restart says it again;
// an older system refuses.
func TestUsageThroughTheService(t *testing.T) {
	fake := fakesys.New()
	defer fake.Close()
	srv := httptest.NewServer(fake.Handler())
	defer srv.Close()
	fake.Lite.Interfaces = []string{"HmIP-RF", "BidCos-RF"}
	lite := litesource.New(srv.URL, addonkit.StaticToken("t"))
	dir := t.TempDir()
	svc, err := service.Open(service.Options{Dir: dir, Writer: &system.Writer{Lite: lite, Gap: time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	var logs []string
	var lmu sync.Mutex
	logf := func(f string, a ...any) { lmu.Lock(); logs = append(logs, fmt.Sprintf(f, a...)); lmu.Unlock() }
	start := func(svc *service.Service) (*system.Usage, context.CancelFunc, chan struct{}) {
		u := &system.Usage{Lite: lite, Sink: svc.Engine(), Retry: 20 * time.Millisecond, Log: logf}
		svc.OnChange(u.Kick)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { u.Run(ctx); close(done) }()
		return u, cancel, done
	}
	_, cancel, done := start(svc)
	const key = "HmIP-RF/000A1B2C3D4E05:1/PRESS_SHORT"
	count := func() int { return fake.Usage()[key] }
	if _, err := svc.CreateVariable(&model.Variable{Name: "Licht", Type: model.VarBool, Visible: true}, nil, repo.Author{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Taste eins", "Taste zwei"} {
		p, err := model.DecodeProgram("p.yaml", "p", []byte(fmt.Sprintf(keyProgram, name)))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreateProgram(p, repo.Author{}); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "two uses", func() bool { return count() == 2 })
	if len(fake.Usage()) != 1 {
		t.Errorf("only the HmIP key: %v", fake.Usage())
	}
	if res, _ := http.Get(srv.URL + "/dev/usage"); res == nil || res.StatusCode != 200 {
		t.Errorf("/dev/usage: %v", res)
	}
	if err := svc.DeleteProgram("taste-eins", repo.Author{}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "one use", func() bool { return count() == 1 })

	// a restart says the uses again (the system forgot them, say, at its own restart)
	cancel()
	<-done
	svc.Close()
	fake.SetUsageRefused(false)
	if _, err := http.Post(srv.URL+"/api/rpc/v1/json/HmIP-RF", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"reportValueUsage","params":["000A1B2C3D4E05:1","PRESS_SHORT",0]}`)); err != nil || count() != 0 {
		t.Fatalf("the reset: %v %d", err, count())
	}
	svc, err = service.Open(service.Options{Dir: dir, Writer: &system.Writer{Lite: lite, Gap: time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	_, cancel, done = start(svc)
	defer func() { cancel(); <-done }()
	waitFor(t, "said again after the start", func() bool { return count() == 1 })

	// an older system refuses: said once, the use waits; after the update it is taken
	fake.SetUsageRefused(true)
	if err := svc.DeleteProgram("taste-zwei", repo.Author{}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the refusal", func() bool {
		lmu.Lock()
		defer lmu.Unlock()
		return strings.Contains(strings.Join(logs, "\n"), "does not let the addon")
	})
	time.Sleep(80 * time.Millisecond)
	if count() != 1 {
		t.Errorf("refused, yet changed: %d", count())
	}
	fake.SetUsageRefused(false)
	waitFor(t, "no use", func() bool { return len(fake.Usage()) == 0 })
	lmu.Lock()
	n := strings.Count(strings.Join(logs, "\n"), "does not let the addon")
	lmu.Unlock()
	if n != 1 {
		t.Errorf("the refusal was logged %d times", n)
	}
}

// The fake answers a malformed call with a fault.
func TestFakeUsageMalformed(t *testing.T) {
	fake := fakesys.New()
	defer fake.Close()
	srv := httptest.NewServer(fake.Handler())
	defer srv.Close()
	lite := litesource.New(srv.URL, addonkit.StaticToken("t"))
	if _, err := lite.Call(context.Background(), "HmIP-RF", "reportValueUsage", "x:1"); err == nil {
		t.Error("a call without a count was taken")
	}
}
