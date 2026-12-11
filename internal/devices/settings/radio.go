package settings

import (
	"context"
	"encoding/json"
)

// Radio is what expert mode shows of a device's reception: the maintenance channel's RSSI_DEVICE
// (how well the device hears the system) and RSSI_PEER (how well the system hears the device),
// in dBm; nil where the device has none.
type Radio struct {
	Device *float64 `json:"rssi_device"`
	Peer   *float64 `json:"rssi_peer"`
}

// Radio reads the maintenance channel's values (channel 0: no radio traffic on either family).
func (s *Service) Radio(ctx context.Context, iface, address string) (Radio, error) {
	raw, err := s.C.Call(ctx, iface, "getParamset", address+":0", "VALUES")
	if err != nil {
		return Radio{}, err
	}
	var v map[string]json.RawMessage
	if err := json.Unmarshal(raw, &v); err != nil {
		return Radio{}, err
	}
	num := func(k string) *float64 {
		var f float64
		if json.Unmarshal(v[k], &f) != nil {
			return nil
		}
		// 65536 and 1 are the processes' "no value" (BidCos), 0 is none either
		if f == 0 || f == 1 || f >= 65535 || f <= -65535 {
			return nil
		}
		return &f
	}
	return Radio{Device: num("RSSI_DEVICE"), Peer: num("RSSI_PEER")}, nil
}
