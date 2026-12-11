package settings

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
)

// one answers getParamset with a fixed body or an error.
type one struct {
	body string
	err  error
	got  []any
}

func (o *one) Call(_ context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	o.got = append([]any{iface, method}, params...)
	return json.RawMessage(o.body), o.err
}
func (o *one) ParamsetsFor(context.Context, string, []string, string) (map[string]string, litesource.ParamsetCache, map[string]string, error) {
	return nil, nil, nil, nil
}

func TestRadio(t *testing.T) {
	o := &one{body: `{"RSSI_DEVICE":-61,"RSSI_PEER":65536,"UNREACH":false}`}
	s := &Service{C: o}
	r, err := s.Radio(context.Background(), "BidCos-RF", "ABC")
	if err != nil || r.Device == nil || *r.Device != -61 || r.Peer != nil {
		t.Fatalf("%+v %v", r, err)
	}
	if o.got[2] != "ABC:0" || o.got[3] != "VALUES" {
		t.Fatal(o.got)
	}
	o.body = `{}`
	if r, _ := s.Radio(context.Background(), "HmIP-RF", "X"); r.Device != nil || r.Peer != nil {
		t.Fatalf("%+v", r)
	}
	o.body = `[`
	if _, err := s.Radio(context.Background(), "HmIP-RF", "X"); err == nil {
		t.Fatal("a broken answer")
	}
	o.err = errors.New("down")
	if _, err := s.Radio(context.Background(), "HmIP-RF", "X"); err == nil {
		t.Fatal("an error")
	}
}
