package httpapi

import (
	"sort"

	"github.com/openccu-lite/lite-addon-logic/internal/engine"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

// DeviceRefs answers the devices area what Logic itself keeps about the devices, from its own
// stores and without asking the system: the device helpers (a mark in the device list, with a
// link) and the system variables assigned to a channel - the CCU's "Kanalzuordnung" (a count in
// the list, and under its channel on the device page; a device helper's variables count as
// assigned to its channel, as Service.AssignedVariables answers them).
type DeviceRefs struct {
	Svc *service.Service
}

// DeviceHelper is a device helper as the devices area shows it: its kind, its channel
// ("Interface/ADDRESS:CH") and its leading variable.
type DeviceHelper struct {
	Kind     string `json:"kind"`
	Channel  string `json:"channel"`
	Variable string `json:"variable"`
	Name     string `json:"name"`
	Off      bool   `json:"off,omitempty"`
}

// ChannelVariable is a system variable assigned to a channel, with its value.
type ChannelVariable struct {
	Channel string `json:"channel"`
	engine.VariableInfo
}

// DeviceRefs answers {"helpers": [...], "variables": [...]}, each sorted by channel.
func (d DeviceRefs) DeviceRefs() any {
	out := struct {
		Helpers   []DeviceHelper    `json:"helpers"`
		Variables []ChannelVariable `json:"variables"`
	}{Helpers: []DeviceHelper{}, Variables: []ChannelVariable{}}
	for _, v := range d.Svc.Variables() {
		if h := v.Helper; h != nil {
			if k := model.HelperKindOf(h.Kind); k != nil && h.Role == k.Lead() {
				out.Helpers = append(out.Helpers, DeviceHelper{Kind: h.Kind, Channel: h.Channel, Variable: v.Key, Name: v.Name, Off: h.Off})
			}
		}
	}
	// (as the service answers them: a variable's own channel, or its device helper's; sorted)
	for _, a := range d.Svc.AssignedVariables("", "") {
		if in, ok := d.Svc.Engine().Variable(a.Key); ok {
			out.Variables = append(out.Variables, ChannelVariable{Channel: a.Channel, VariableInfo: in})
		}
	}
	sort.SliceStable(out.Helpers, func(i, j int) bool { return out.Helpers[i].Channel < out.Helpers[j].Channel })
	return out
}
