package rpciface

import "regexp"

// listProgramsUsing answers which programs name a device or one of its channels: for another
// addon that is about to delete the device (lite-addon-devices' delete dialog) and for any
// software that wants to say what a device is needed for. The argument is the device's address
// ("0001D3C99C3C93") or a channel's ("0001D3C99C3C93:1"), with the interface in front
// ("HmIP-RF/0001D3C99C3C93") where an address could be on more than one. The answer is a list,
// sorted by key, of structs:
//
//	ADDRESS     the program's device on this interface (prg-<key>)
//	KEY         the program's key: the addon's page shows it at #/programs/<key>
//	NAME        its name
//	ACTIVE      whether it is active
//	INTERNAL    whether it is marked internal
//	DATAPOINTS  what it names of the device, "Interface/ADDRESS:CHANNEL/DATAPOINT" or, for a
//	            whole channel, "Interface/ADDRESS:CHANNEL"
//
// A device no program names answers an empty list, whether the system has it or not.
const methodUsing = "listProgramsUsing"

// Use is a program that names a device, and what it names of it.
type Use struct {
	Key        string
	Datapoints []string
}

// usingArg is the argument of listProgramsUsing: an optional interface, the address with an
// optional channel.
var usingArg = regexp.MustCompile(`^(?:([A-Za-z][A-Za-z0-9_-]{0,31})/)?([A-Za-z0-9_.-]{1,64}(?::[0-9]{1,3})?)$`)

func (s *Server) programsUsing(args []any) (any, *Fault) {
	arg, ok := text(args, 0)
	m := usingArg.FindStringSubmatch(arg)
	if !ok || len(args) != 1 || m == nil {
		return nil, fault(FaultInvalidRequest, "%s takes the address of a device or a channel, with its interface in front where it must be told (HmIP-RF/0001D3C99C3C93:1)", methodUsing)
	}
	programs := map[string]Program{}
	for _, p := range s.o.Backend.Programs() {
		programs[p.Key] = p
	}
	out := []any{}
	for _, u := range s.o.Backend.ProgramsUsing(m[1], m[2]) {
		p, known := programs[u.Key]
		if !known {
			continue
		}
		dps := make([]any, 0, len(u.Datapoints))
		for _, dp := range u.Datapoints {
			dps = append(dps, dp)
		}
		out = append(out, map[string]any{"ADDRESS": prefixPrg + p.Key, "KEY": p.Key, "NAME": p.Name, "ACTIVE": p.Active, "INTERNAL": p.Internal, "DATAPOINTS": dps})
	}
	return out, nil
}
