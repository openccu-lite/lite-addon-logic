package model

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
)

// psys is a system with the paramset description cache (litesource.Client's ParamsetsFor).
type psys struct {
	*sys
	sets  map[string]litesource.Paramset // by address
	err   error
	calls [][]string
}

func (p *psys) ParamsetsFor(_ context.Context, iface string, addresses []string, paramset string) (map[string]string, litesource.ParamsetCache, map[string]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, append([]string{iface, paramset}, addresses...))
	if p.err != nil {
		return nil, nil, nil, p.err
	}
	keys, cache, errs := map[string]string{}, litesource.ParamsetCache{}, map[string]string{}
	for _, a := range addresses {
		if set, ok := p.sets[a]; ok {
			keys[a] = iface + "/" + a + "/VALUES"
			cache[keys[a]] = set
		} else {
			errs[a] = "Unknown instance"
		}
	}
	return keys, cache, errs, nil
}

func params(ids ...string) litesource.Paramset {
	out := litesource.Paramset{}
	for _, id := range ids {
		out[id] = litesource.ParamDesc{}
	}
	return out
}

func TestPowerParamsAndRxMode(t *testing.T) {
	s := lab()
	s.devices["HmIP-RF"] = append(s.devices["HmIP-RF"],
		withRaw(desc("000A00000009", "HMIP-WRC2", "000A00000009:0", "000A00000009:1", "000A00000009:2"), map[string]any{"RX_MODE": 4}),
		litesource.DeviceDescription{Address: "000A00000009:0", Type: "MAINTENANCE", Parent: "000A00000009"},
		litesource.DeviceDescription{Address: "000A00000009:1", Type: "KEY_TRANSCEIVER", Parent: "000A00000009"},
		litesource.DeviceDescription{Address: "000A00000009:2", Type: "KEY_TRANSCEIVER", Parent: "000A00000009"},
		withRaw(desc("000A0000000A", "HmIP-PDT"), map[string]any{"RX_MODE": 0}),
	)
	p := &psys{sys: s, sets: map[string]litesource.Paramset{
		"000A00000009:0": params("CONFIG_PENDING", "LOW_BAT", "OPERATING_VOLTAGE", "RSSI_DEVICE", "UNREACH"),
		"000A0000000A:0": params("CONFIG_PENDING", "RSSI_DEVICE", "UNREACH"),
		"ABC0000001:0":   params("CONFIG_PENDING", "UNREACH"),
		"ABC0000002:0":   params("LOWBAT", "UNREACH"),
	}}
	m := New(Options{System: p})
	m.Refresh(context.Background())
	v := byID(m.View(context.Background()))

	wrc := v["HmIP-RF/000A00000009"]
	if wrc.RxMode == nil || *wrc.RxMode != 4 {
		t.Fatalf("rx_mode = %v", wrc.RxMode)
	}
	if !reflect.DeepEqual(wrc.PowerParams, []string{"LOW_BAT", "OPERATING_VOLTAGE"}) {
		t.Errorf("power = %v", wrc.PowerParams)
	}
	if !reflect.DeepEqual(wrc.ChannelTypes, []string{"KEY_TRANSCEIVER"}) {
		t.Errorf("channel types = %v", wrc.ChannelTypes)
	}
	pdt := v["HmIP-RF/000A0000000A"]
	if pdt.RxMode == nil || *pdt.RxMode != 0 || pdt.PowerParams == nil || len(pdt.PowerParams) != 0 {
		t.Errorf("pdt = %v %v", pdt.RxMode, pdt.PowerParams)
	}
	if sc := v["BidCos-RF/ABC0000002"]; !reflect.DeepEqual(sc.PowerParams, []string{"LOWBAT"}) {
		t.Errorf("sc = %v", sc.PowerParams)
	}
	// no description: unknown (null), and no RX_MODE in the description: none
	if ps := v["HmIP-RF/000A00000003"]; ps.PowerParams != nil || ps.RxMode != nil {
		t.Errorf("ps = %v %v", ps.PowerParams, ps.RxMode)
	}
	b, _ := json.Marshal(v["HmIP-RF/000A00000003"])
	var raw map[string]any
	_ = json.Unmarshal(b, &raw)
	if raw["power_params"] != nil || raw["channel_types"] == nil {
		t.Errorf("json = %s", b)
	}
	// only the interfaces with devices of their own are asked (not the groups, not CUxD; the wired
	// one lists only its hidden module), each once, for the maintenance channels
	asked := []string{}
	for _, c := range p.calls {
		asked = append(asked, c[0])
		if c[1] != "VALUES" {
			t.Errorf("paramset %q", c[1])
		}
		for _, a := range c[2:] {
			if a[len(a)-2:] != ":0" {
				t.Errorf("address %s", a)
			}
		}
	}
	sort.Strings(asked)
	if !reflect.DeepEqual(asked, []string{"BidCos-RF", "HmIP-RF"}) {
		t.Errorf("asked %v", asked)
	}

	// a re-read whose cache call fails keeps what was known
	p.err = errors.New("down")
	m.Refresh(context.Background())
	if got := byID(m.View(context.Background()))["HmIP-RF/000A00000009"].PowerParams; !reflect.DeepEqual(got, []string{"LOW_BAT", "OPERATING_VOLTAGE"}) {
		t.Errorf("after a failed read: %v", got)
	}
	// unchanged answers make no new revision
	p.err = nil
	m.Refresh(context.Background())
	rev := m.Revision()
	m.readPower(context.Background(), "HmIP-RF", map[string]*entry{})
	if m.Revision() != rev {
		t.Error("an empty read changed the revision")
	}
}

func TestPowerParam(t *testing.T) {
	for id, want := range map[string]bool{"LOW_BAT": true, "LOWBAT": true, "OPERATING_VOLTAGE": true, "OPERATING_VOLTAGE_STATUS": true, "UNREACH": false, "CONFIG_PENDING": false} {
		if PowerParam(id) != want {
			t.Errorf("%s", id)
		}
	}
}
