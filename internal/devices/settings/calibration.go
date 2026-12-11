package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

// The automatic calibration run of an HmIP blind or shutter actuator (the WebUI's "Auto
// Calibration" button on the channel's settings): the sequence is homematic-device-config's
// (startAutoCalibration) and runs in the page; the daemon only reads the result and writes the
// start and the stop, for a channel of the device whose VALUES have the datapoint - nothing else
// of VALUES can be reached through these two calls.
const (
	// AutoDetectParam is the MASTER flag the run depends on.
	AutoDetectParam = "ENDPOSITION_AUTO_DETECT"
	// CalibrationParam starts and stops a run (ENUM STOP|START).
	CalibrationParam = "SELF_CALIBRATION"
	// CalibrationResultParam turns true when a run has finished.
	CalibrationResultParam = "SELF_CALIBRATION_RESULT"
	// Values is the paramset the run is written to.
	Values = "VALUES"
)

// markCalibration sets Calibration on the channels whose MASTER has ENDPOSITION_AUTO_DETECT and
// whose VALUES have SELF_CALIBRATION - the page offers the run there when the flag is on. A
// description that cannot be read offers nothing.
func (s *Service) markCalibration(ctx context.Context, iface string, descs []description, entries []Entry) {
	byAddress := map[string]description{}
	for _, d := range descs {
		byAddress[d.Address] = d
	}
	var addrs []string
	for _, e := range entries {
		if _, ok := e.Description[AutoDetectParam]; ok && e.Index >= 0 && byAddress[e.Address].has(Values) {
			addrs = append(addrs, e.Address)
		}
	}
	if len(addrs) == 0 {
		return
	}
	keys, sets, errs, err := s.C.ParamsetsFor(ctx, iface, addrs, Values)
	if err != nil {
		return
	}
	for i := range entries {
		e := &entries[i]
		if _, bad := errs[e.Address]; bad {
			continue
		}
		if key, ok := keys[e.Address]; ok {
			_, e.Calibration = sets[key][CalibrationParam]
		}
	}
}

// calibrationChannel is the address of the device's channel index when its VALUES have
// SELF_CALIBRATION; else ErrUnknown.
func (s *Service) calibrationChannel(ctx context.Context, iface, address string, index int) (string, error) {
	channel := address + ":" + strconv.Itoa(index)
	d, _, err := s.describe(ctx, iface, channel)
	if err != nil {
		return "", err
	}
	if d.Parent != address || !d.has(Values) {
		return "", fmt.Errorf("%w: %s is no channel of %s with values", ErrUnknown, channel, address)
	}
	keys, sets, errs, err := s.C.ParamsetsFor(ctx, iface, []string{channel}, Values)
	if err != nil {
		return "", err
	}
	if _, ok := sets[keys[channel]][CalibrationParam]; !ok || errs[channel] != "" {
		return "", fmt.Errorf("%w: %s has no calibration run", ErrUnknown, channel)
	}
	return channel, nil
}

// CalibrationResult reads SELF_CALIBRATION_RESULT of the channel; nil when the process does not
// know it (hmipserver answers -5 for a value nothing has reported since it started), which the
// sequence takes as "possibly an old run's result".
func (s *Service) CalibrationResult(ctx context.Context, iface, address string, index int) (*bool, error) {
	channel, err := s.calibrationChannel(ctx, iface, address, index)
	if err != nil {
		return nil, err
	}
	raw, err := s.C.Call(ctx, iface, "getValue", channel, CalibrationResultParam)
	if err != nil {
		if isDown(err) {
			return nil, err
		}
		return nil, nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil, nil
	}
	var on bool
	switch x := v.(type) {
	case bool:
		on = x
	case float64:
		on = x == 1
	case string:
		on = x == "1" || x == "true"
	default:
		return nil, nil
	}
	return &on, nil
}

// Calibrate writes SELF_CALIBRATION of the channel: START or STOP, the words the WebUI sends.
func (s *Service) Calibrate(ctx context.Context, iface, address string, index int, action string) error {
	if action != "START" && action != "STOP" {
		return &InvalidError{Problems: []Problem{{Address: address, Param: CalibrationParam, Code: "out-of-range", Message: "START or STOP"}}}
	}
	channel, err := s.calibrationChannel(ctx, iface, address, index)
	if err != nil {
		return err
	}
	return s.Pace.Do(ctx, iface, func() error {
		_, err := s.C.Call(ctx, iface, "setValue", channel, CalibrationParam, action)
		return err
	})
}
