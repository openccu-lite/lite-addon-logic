// Package rpciface is the interface process "Logic": the addon's system variables and programs as
// devices of an XML-RPC interface of the kind rfd and hmipserver are, on a loopback port. The
// system lists it in InterfacesList.xml and lite-rpc offers it like the radios' interfaces, so
// other software reads, writes and follows variables and programs with the API it already uses -
// there is no addon-specific one.
//
// One device per object, its address made of the object's key (a rename changes the name, never
// the address): var-<key> of type LOGIC-VARIABLE, prg-<key> of type LOGIC-PROGRAM, each with the
// channel :0 every Homematic device has and its values on :1.
package rpciface

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/engine"
	"github.com/openccu-lite/lite-addon-logic/internal/importer"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// Interface is the name the manifest declares.
const Interface = "Logic"

// Device types and address prefixes.
const (
	TypeVariable = "LOGIC-VARIABLE"
	TypeProgram  = "LOGIC-PROGRAM"
	prefixVar    = "var-"
	prefixPrg    = "prg-"
)

// Flags of a channel, as Homematic's device descriptions have them.
const (
	flagVisible  = 1
	flagInternal = 2
)

// Operations of a datapoint.
const (
	opRead  = 1
	opWrite = 2
	opEvent = 4
)

// The fields a device's description has beside Homematic's when the object was imported from a
// CCU: where it came from, so software that knew the object on the CCU finds it again. An object
// made here has none of them.
const (
	// FieldRegaID is the object's id in the CCU's ReGa database (an integer).
	FieldRegaID = "LOGIC_REGA_ID"
	// FieldRegaSerial is the serial number that CCU went by; left out when the import's source
	// did not say it.
	FieldRegaSerial = "LOGIC_REGA_SERIAL"
	// FieldDescription is the object's description as it is now ("" when it has none).
	FieldDescription = "LOGIC_DESCRIPTION"
	// FieldChannel is the channel a variable is assigned to, in the system's form
	// ("HmIP-RF.0001D3C99C3C93:4"); left out when it has none. Any variable may have it, imported
	// or made here (task 65).
	FieldChannel = "LOGIC_CHANNEL"
)

// The datapoints beside a variable's VALUE and a program's switch, run and last block.
const (
	// paramKnown says whether a system value's VALUE is one: the number of service messages and
	// the duty cycle are not until the system answered, the sun's position not without a
	// location. While it is false VALUE carries 0. Only the system values have it - a variable
	// always has a value.
	paramKnown = "VALUE_KNOWN"
	// paramResult is what a program's run did, told on every run: the block that ran (1 the
	// first rule, 2 the second ..., 0 SONST) or -1 when none did. An event only: a run is not
	// a state to read.
	paramResult = "RUN_RESULT"
	// resultNone is RUN_RESULT when no block ran.
	resultNone = -1
)

// Program is a program as the interface shows it.
type Program struct {
	Key  string
	Name string
	// Note is the description.
	Note     string
	Active   bool
	Operable bool
	// Visible and Internal are the CCU's "sichtbar" and "systemintern".
	Visible  bool
	Internal bool
	// LastRun is the block that ran last: 1 the first rule, 2 the second ..., 0 SONST or nothing yet.
	LastRun int
}

// Backend is what the interface serves: the addon's variables and programs.
type Backend interface {
	Variables() []engine.VariableInfo
	Programs() []Program
	// Origins says which variables and programs were imported from a CCU, and from where.
	Origins() importer.Origins
	// SetVariable is a write from outside: limits hold, system values are read-only.
	SetVariable(key string, value any) error
	Acknowledge(key string) error
	SetActive(key string, active bool) error
	// Run evaluates a program (then false), or runs its first DANN without looking at the
	// conditions (then true: the CCU's "Start").
	Run(key string, then bool) error
	// ProgramsUsing answers the programs that name a device or one of its channels (address
	// "ADDRESS" or "ADDRESS:CHANNEL"; iface "" for any interface), sorted by key.
	ProgramsUsing(iface, address string) []Use
}

// param is one datapoint's description.
type param struct {
	name  string
	typ   string // BOOL, FLOAT, INTEGER, ENUM, STRING, ACTION
	ops   int
	min   any
	max   any
	def   any
	unit  string
	list  []string
	order int
}

func (p param) description() map[string]any {
	d := map[string]any{"ID": p.name, "TYPE": p.typ, "OPERATIONS": p.ops, "FLAGS": 1, "TAB_ORDER": p.order,
		"MIN": p.min, "MAX": p.max, "DEFAULT": p.def, "UNIT": p.unit}
	if p.list != nil {
		d["VALUE_LIST"] = p.list
	}
	return d
}

// device is one object as a device: what its descriptions say, and what is needed to serve it.
type device struct {
	address  string
	typ      string
	key      string
	name     string
	params   []param
	firmware string
	variable *model.Variable // nil for a program
	readOnly bool
	operable bool
	// visible and internal are the object's flags; the value channel's FLAGS carry them.
	visible  bool
	internal bool
	// origin is where an imported object came from (nil: made here), note its description.
	origin *importer.Origin
	note   string
	// channel is a variable's assigned channel in the system's form ("" for none); like the
	// origin it is not part of the fingerprint
	channel string
}

// from notes the object's origin, when it has one. The origin is not part of the fingerprint:
// the datapoints are the same wherever the object came from.
func (d *device) from(origins map[string]importer.Origin, note string) {
	if o, ok := origins[d.key]; ok {
		d.origin, d.note = &o, note
	}
}

// extra is what the description says beyond Homematic's fields, as one text: a change of it is
// reported as a changed device, not as a new one.
func (d *device) extra() string {
	if d.origin == nil {
		return d.channel
	}
	return fmt.Sprintf("%d|%s|%s|%s", d.origin.ID, d.origin.Serial, d.note, d.channel)
}

func (d *device) param(name string) *param {
	for i := range d.params {
		if d.params[i].name == name {
			return &d.params[i]
		}
	}
	return nil
}

// channelType names the value channel.
func (d *device) channelType() string {
	switch {
	case d.variable == nil:
		return "PROGRAM"
	case d.variable.Type == model.VarAlarm:
		return "ALARM"
	}
	return "VARIABLE"
}

func limit(p *float64, fallback float64) float64 {
	if p != nil && !math.IsInf(*p, 0) && !math.IsNaN(*p) {
		return *p
	}
	return fallback
}

func variableDevice(v *model.Variable) *device {
	d := &device{address: prefixVar + v.Key, typ: TypeVariable, key: v.Key, name: v.Name, variable: v, visible: v.Visible, internal: v.Internal, readOnly: engine.IsSystemValue(v.Key) || v.Computed != nil || (v.Helper != nil && v.Helper.Role != model.RoleTotal),
		channel: model.SystemRef(v.BoundChannel())}
	ops := opRead | opWrite | opEvent
	if d.readOnly {
		ops = opRead | opEvent
	}
	value := param{name: "VALUE", ops: ops}
	switch v.Type {
	case model.VarBool, model.VarAlarm:
		value.typ, value.min, value.max, value.def = "BOOL", false, true, false
		// the texts of false and true, where the variable has its own: a list of two, the type
		// stays BOOL and the value a boolean
		if l := v.Labels; l != nil && (l.False != "" || l.True != "") {
			value.list = []string{l.False, l.True}
		}
	case model.VarNumber:
		value.typ, value.unit = "FLOAT", v.Unit
		value.min, value.max = limit(v.Min, -math.MaxFloat32), limit(v.Max, math.MaxFloat32)
		value.def = math.Max(0, value.min.(float64))
	case model.VarList:
		value.typ, value.min, value.max, value.def = "ENUM", 0, len(v.Entries)-1, 0
		value.list = append([]string{}, v.Entries...)
	default:
		value.typ, value.min, value.max, value.def = "STRING", "", "", ""
	}
	d.params = []param{value}
	if engine.IsSystemValue(v.Key) {
		d.params = append(d.params, param{name: paramKnown, typ: "BOOL", ops: opRead | opEvent, min: false, max: true, def: false, order: 1})
	}
	if v.Type == model.VarAlarm {
		d.params = append(d.params,
			param{name: "ACKNOWLEDGE", typ: "ACTION", ops: opWrite, min: false, max: true, def: false, order: 1},
			param{name: "COUNT", typ: "INTEGER", ops: opRead | opEvent, min: 0, max: math.MaxInt32, def: 0, order: 2},
			param{name: "FIRST", typ: "INTEGER", ops: opRead | opEvent, min: 0, max: math.MaxInt32, def: 0, unit: "s", order: 3},
			param{name: "LAST", typ: "INTEGER", ops: opRead | opEvent, min: 0, max: math.MaxInt32, def: 0, unit: "s", order: 4})
	}
	d.fingerprint()
	return d
}

func programDevice(p Program) *device {
	d := &device{address: prefixPrg + p.Key, typ: TypeProgram, key: p.Key, name: p.Name, operable: p.Operable, visible: p.Visible, internal: p.Internal}
	// a program that is not operable takes no RUN: its description says so (no operation at all)
	run := 0
	if p.Operable {
		run = opWrite
	}
	d.params = []param{
		{name: "ACTIVE", typ: "BOOL", ops: opRead | opWrite | opEvent, min: false, max: true, def: false},
		{name: "RUN", typ: "ACTION", ops: run, min: false, max: true, def: false, order: 1},
		{name: "RUN_THEN", typ: "ACTION", ops: run, min: false, max: true, def: false, order: 2},
		{name: "LAST_RUN", typ: "INTEGER", ops: opRead | opEvent, min: 0, max: math.MaxInt32, def: 0, order: 3},
		{name: paramResult, typ: "INTEGER", ops: opEvent, min: resultNone, max: math.MaxInt32, def: resultNone, order: 4},
	}
	d.fingerprint()
	return d
}

// fingerprint makes the device's FIRMWARE out of its datapoints' descriptions. Software that
// keeps paramset descriptions per device type and firmware (the system's own cache does) then
// keeps one per shape - a number with other limits, a list with other entries - and asks again
// when a variable's definition changes. The value channel's flags are part of it: they are in
// the channel's description, which the same software keeps too.
func (d *device) fingerprint() {
	h := fnv.New32a()
	fmt.Fprintf(h, "flags %d\n", d.flags())
	for _, p := range d.params {
		fmt.Fprintf(h, "%s|%s|%d|%v|%v|%v|%s|%s\n", p.name, p.typ, p.ops, p.min, p.max, p.def, p.unit, strings.Join(p.list, ";"))
	}
	d.firmware = "1." + strconv.FormatUint(uint64(h.Sum32()), 10)
}

// flags are the value channel's FLAGS: visible and internal, as the object says them.
func (d *device) flags() int {
	f := 0
	if d.visible {
		f |= flagVisible
	}
	if d.internal {
		f |= flagInternal
	}
	return f
}

func (d *device) channels() []string { return []string{d.address + ":0", d.address + ":1"} }

// descriptions are the device's and its two channels', as listDevices gives them.
func (d *device) descriptions() []any {
	dev := map[string]any{"ADDRESS": d.address, "TYPE": d.typ, "PARENT": "", "CHILDREN": d.channels(), "PARAMSETS": []string{"MASTER"},
		"FIRMWARE": d.firmware, "VERSION": 1, "FLAGS": 1, "INTERFACE": Interface, "RF_ADDRESS": 0, "ROAMING": 0, "RX_MODE": 0}
	if d.channel != "" {
		dev[FieldChannel] = d.channel
	}
	if d.origin != nil {
		dev[FieldRegaID], dev[FieldDescription] = d.origin.ID, d.note
		if d.origin.Serial != "" {
			dev[FieldRegaSerial] = d.origin.Serial
		}
	}
	channel := func(index int, typ string, flags int) map[string]any {
		return map[string]any{"ADDRESS": d.address + ":" + strconv.Itoa(index), "TYPE": typ, "PARENT": d.address, "PARENT_TYPE": d.typ, "INDEX": index,
			"PARAMSETS": []string{"MASTER", "VALUES"}, "VERSION": 1, "FLAGS": flags, "DIRECTION": 0, "AES_ACTIVE": 0,
			"LINK_SOURCE_ROLES": "", "LINK_TARGET_ROLES": ""}
	}
	return []any{dev, channel(0, "MAINTENANCE", flagVisible), channel(1, d.channelType(), d.flags())}
}

// build makes the devices of everything the backend has, by address.
func build(b Backend) map[string]*device {
	out := map[string]*device{}
	origins := b.Origins()
	for _, v := range b.Variables() {
		if v.Def != nil && model.ValidKey(v.Def.Key) {
			d := variableDevice(v.Def)
			d.from(origins.Variables, v.Def.Note)
			out[d.address] = d
		}
	}
	for _, p := range b.Programs() {
		if model.ValidKey(p.Key) {
			d := programDevice(p)
			d.from(origins.Programs, p.Note)
			out[d.address] = d
		}
	}
	return out
}

func sorted(m map[string]*device) []*device {
	out := make([]*device, 0, len(m))
	for _, d := range m {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].address < out[j].address })
	return out
}

func unix(t time.Time) int {
	if t.IsZero() {
		return 0
	}
	return int(t.Unix())
}

// wire converts a variable's value to what the datapoint carries: a list's entry as its index.
func wire(v *model.Variable, value any) any {
	switch v.Type {
	case model.VarList:
		s, _ := value.(string)
		if i := v.EntryIndex(s); i >= 0 {
			return i
		}
		return 0
	case model.VarBool, model.VarAlarm:
		b, _ := value.(bool)
		return b
	case model.VarNumber:
		f, _ := value.(float64)
		return f
	}
	s, _ := value.(string)
	return s
}

var errValueType = errors.New("the value does not fit the datapoint")

func truth(x any) (bool, bool) {
	switch v := x.(type) {
	case bool:
		return v, true
	case int:
		return v != 0, true
	case float64:
		return v != 0, true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1":
			return true, true
		case "false", "0", "":
			return false, true
		}
	}
	return false, false
}

// unwire converts what a client sent to the variable's own value: a list takes the index or the
// entry's label, a number a number in any spelling, a boolean true/false/1/0.
func unwire(v *model.Variable, x any) (any, error) {
	switch v.Type {
	case model.VarBool, model.VarAlarm:
		if b, ok := truth(x); ok {
			return b, nil
		}
	case model.VarNumber:
		switch n := x.(type) {
		case float64:
			return n, nil
		case int:
			return float64(n), nil
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				return f, nil
			}
		}
	case model.VarList:
		switch n := x.(type) {
		case int:
			if n >= 0 && n < len(v.Entries) {
				return v.Entries[n], nil
			}
		case float64:
			if i := int(n); float64(i) == n && i >= 0 && i < len(v.Entries) {
				return v.Entries[i], nil
			}
		case string:
			if v.EntryIndex(n) >= 0 {
				return n, nil
			}
			if i, err := strconv.Atoi(strings.TrimSpace(n)); err == nil && i >= 0 && i < len(v.Entries) {
				return v.Entries[i], nil
			}
		}
	default:
		switch s := x.(type) {
		case string:
			return s, nil
		case nil:
			return "", nil
		case bool, int, float64:
			return fmt.Sprint(s), nil
		}
	}
	return nil, errValueType
}
