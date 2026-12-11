package links

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/bridge/bridgefake"
	"github.com/openccu-lite/lite-addon-logic/internal/bridge/system"
)

// skewed answers getParamset with what it holds instead of what was written (a device that
// clamps a value).
type skewed struct {
	*bridgefake.Fake
	get string
}

func (s skewed) Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	if method == "getParamset" && s.get != "" {
		return json.RawMessage(s.get), nil
	}
	return s.Fake.Call(ctx, iface, method, params...)
}

func TestPutStep(t *testing.T) {
	ctx := context.Background()
	f := fake()
	f.LinksOf["HmIP-RF"] = []system.Link{{Sender: "HmIP-RCV-1:50", Receiver: "PDT:3"}}
	f.SetParamset("HmIP-RF", "PDT:3", "HmIP-RCV-1:50", map[string]any{"SHORT_ON_LEVEL": 1.0})
	step := Step{Kind: PutParamset, Interface: "HmIP-RF", Key: "HmIP-RCV-1:50", Receiver: "PDT:3", Params: map[string]any{"SHORT_ON_LEVEL": 0.5}}
	run := func(sys system.System, s Step) (StepResult, bool, *Result) {
		r := &Result{Differs: map[string]map[string]any{}}
		sr, stop := putStep(ctx, sys, s, r)
		return sr, stop, r
	}
	if sr, stop, _ := run(f, Step{Kind: PutParamset}); sr.State != "skipped" || stop {
		t.Errorf("empty: %+v", sr)
	}
	if sr, stop, r := run(f, step); sr.State != "done" || stop || len(r.Differs) != 0 {
		t.Errorf("done: %+v %+v", sr, r)
	}
	if sr, _, r := run(skewed{f, `{"SHORT_ON_LEVEL":0.4}`}, step); sr.Detail != "read back differently: SHORT_ON_LEVEL" || r.Differs["HmIP-RCV-1:50"] == nil {
		t.Errorf("skewed: %+v %+v", sr, r)
	}
	if sr, _, _ := run(skewed{f, `[`}, step); sr.State != "done" || !strings.Contains(sr.Detail, "read-back failed") {
		t.Errorf("unreadable: %+v", sr)
	}
	f.Fail["putParamset"] = errors.New("rpc -1: Generic error (TIMEOUT)")
	if sr, stop, r := run(f, step); sr.State != "pending" || stop || !r.Pending {
		t.Errorf("timeout: %+v", sr)
	}
	f.Fail["putParamset"] = errors.New("rpc -1: Generic error")
	if sr, stop, r := run(f, step); sr.State != "failed" || !stop || !strings.Contains(r.Failed, "putParamset") {
		t.Errorf("failure: %+v", sr)
	}
}

func TestVerify(t *testing.T) {
	ctx := context.Background()
	f := fake()
	b := binding()
	if _, missing, err := Verify(ctx, f, b, nil); err != nil || len(missing) != 2 {
		t.Errorf("missing %v %v", missing, err)
	}
	ls := []system.Link{{Sender: b.Up, Receiver: "PDT:3"}, {Sender: b.Down, Receiver: "PDT:3"}}
	f.SetParamset("HmIP-RF", "PDT:3", b.Up, map[string]any{"LONG_PROFILE_ACTION_TYPE": 1})
	differs, missing, err := Verify(ctx, f, b, ls)
	if err != nil || len(missing) != 0 || differs[b.Up] == nil {
		t.Errorf("differs %v %v %v", differs, missing, err)
	}
	f.Fail["getParamset"] = errors.New("down")
	if _, _, err := Verify(ctx, f, b, ls); err == nil {
		t.Error("an unreadable paramset is an error")
	}
	b.Target.Family = "nothing"
	if _, _, err := Verify(ctx, f, b, ls); err == nil {
		t.Error("an unknown family is an error")
	}
}
