package links

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

// MaxPendingDevices is how many devices one ask of Pending may name.
const MaxPendingDevices = 32

// PendingDevice is what the page's config-pending notice needs of one device (task 98): its live
// CONFIG_PENDING and what homematic-device-config's pendingGuidance works out from - the device's
// type and RX_MODE, its channels' types and the parameters of its :0 channel (LOW_BAT there means
// a battery device; hmipserver's RX_MODE alone does not say so).
type PendingDevice struct {
	Interface string `json:"interface"`
	Address   string `json:"address"`
	Name      string `json:"name,omitempty"`
	Pending   bool   `json:"pending"`
	Type      string `json:"type,omitempty"`
	RxMode    *int   `json:"rx_mode,omitempty"`
	// Channels are the device's channel types (MAINTENANCE left out).
	Channels []string `json:"channels"`
	// MaintenanceParams are the parameter ids of the :0 channel's VALUES description.
	MaintenanceParams []string `json:"maintenance_params,omitempty"`
	// Error: the device is not known, or its state could not be read.
	Error string `json:"error,omitempty"`
}

// Pending answers the configuration state of devices, each named "Interface/ADDRESS" (a channel
// address stands for its device). CONFIG_PENDING is asked of the interface each time, so the
// notice clears as soon as the device has taken its data; the rest comes from what was read.
func (r *Reader) Pending(ctx context.Context, devices []string) ([]PendingDevice, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	if len(devices) > MaxPendingDevices {
		devices = devices[:MaxPendingDevices]
	}
	states, _ := r.snapshot()
	names := r.namesOf(ctx)
	out := make([]PendingDevice, 0, len(devices))
	seen := map[string]bool{}
	for _, d := range devices {
		iface, address, _ := strings.Cut(d, "/")
		address, _, _ = strings.Cut(address, ":")
		if seen[iface+"/"+address] {
			continue
		}
		seen[iface+"/"+address] = true
		p := PendingDevice{Interface: iface, Address: address, Channels: []string{}}
		st := states[iface]
		desc, ok := ChannelDesc{}, false
		if st != nil {
			desc, ok = st.channels[address]
		}
		if !ok {
			p.Error = "unknown device"
			out = append(out, p)
			continue
		}
		p.Name, p.Type, p.RxMode = names.Name(iface, address), desc.Type, desc.RxMode
		for _, c := range st.devices[address] {
			if c.Type != "" && c.Type != "MAINTENANCE" {
				p.Channels = append(p.Channels, c.Type)
			}
		}
		maint := address + ":0"
		if _, ok := st.channels[maint]; ok {
			if params, err := r.description(ctx, iface, st, maint, "VALUES"); err == nil {
				for k := range params {
					p.MaintenanceParams = append(p.MaintenanceParams, k)
				}
				sort.Strings(p.MaintenanceParams)
			}
			raw, err := r.Lite.Call(ctx, iface, "getValue", maint, "CONFIG_PENDING")
			if err == nil {
				var b bool
				if json.Unmarshal(raw, &b) == nil {
					p.Pending = b
				}
			} else {
				p.Error = err.Error()
			}
		}
		out = append(out, p)
	}
	return out, nil
}
