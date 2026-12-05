package rpciface

import (
	"reflect"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/importer"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

// origin picks the fields a device description has beyond Homematic's.
func origin(d any) map[string]any {
	out := map[string]any{}
	for k, v := range d.(map[string]any) {
		if k == FieldRegaID || k == FieldRegaSerial || k == FieldDescription {
			out[k] = v
		}
	}
	return out
}

// An imported variable or program says in its device's description where it came from: the id
// in the CCU's ReGa database, the CCU's serial number when the import knew it, and the
// description. An object made here says nothing, whatever its description; the channels never do.
func TestOriginFields(t *testing.T) {
	b := newFake()
	b.vars[0].Def.Note = "HAHM Regen"   // regen: imported, with the serial number
	b.vars[2].Def.Note = "nur von hier" // temperatur: made here
	b.prgs[0].Note = "fährt die Markise ein"
	b.origins = importer.Origins{
		Variables: map[string]importer.Origin{"regen": {ID: 1234, Serial: "3014F711A0001F58A9B2C3D4"}, "modus": {ID: 1300}, model.SystemAlarmMessages: {ID: 40}},
		Programs:  map[string]importer.Origin{"markise": {ID: 2001, Serial: "NEQ1234567"}, "regen": {ID: 9}},
	}
	h := start(t, Options{Backend: b})
	for _, c := range []struct {
		address string
		want    map[string]any
	}{
		{"var-regen", map[string]any{"LOGIC_REGA_ID": 1234, "LOGIC_REGA_SERIAL": "3014F711A0001F58A9B2C3D4", "LOGIC_DESCRIPTION": "HAHM Regen"}},
		// no serial number known: the field is left out; no description: an empty one
		{"var-modus", map[string]any{"LOGIC_REGA_ID": 1300, "LOGIC_DESCRIPTION": ""}},
		{"prg-markise", map[string]any{"LOGIC_REGA_ID": 2001, "LOGIC_REGA_SERIAL": "NEQ1234567", "LOGIC_DESCRIPTION": "fährt die Markise ein"}},
		{"var-temperatur", map[string]any{}},
		{"prg-intern", map[string]any{}},
		{"var-regen:0", map[string]any{}},
		{"var-regen:1", map[string]any{}},
		// a record that names a system value's key is a variable's of that key, as any other
		{"var-" + model.SystemAlarmMessages, map[string]any{"LOGIC_REGA_ID": 40, "LOGIC_DESCRIPTION": ""}},
	} {
		if got := origin(h.ok("getDeviceDescription", c.address)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.address, got, c.want)
		}
	}
	// listDevices says the same
	for _, e := range h.ok("listDevices").([]any) {
		d := e.(map[string]any)
		switch d["ADDRESS"] {
		case "var-regen":
			if got := origin(d); len(got) != 3 || got["LOGIC_REGA_ID"] != 1234 {
				t.Errorf("listDevices: %v", got)
			}
		case "var-temperatur", "var-regen:1":
			if got := origin(d); len(got) != 0 {
				t.Errorf("listDevices %v: %v", d["ADDRESS"], got)
			}
		}
	}
	// the origin is no part of the shape: the FIRMWARE is the one of the same variable made here
	imported := h.ok("getDeviceDescription", "var-regen").(map[string]any)["FIRMWARE"]
	if plain := variableDevice(&model.Variable{Key: "regen", Name: "Regen", Type: model.VarBool}).firmware; imported != plain {
		t.Errorf("FIRMWARE %v, without the origin %v", imported, plain)
	}
}

// What a device says about its origin changes without the device becoming another: an import
// that names the serial number, an edited description, an import's record that came or went. The
// subscribers hear updateDevice with the hint 0, never a deleted and a new device.
func TestOriginChanges(t *testing.T) {
	b := newFake()
	b.origins = importer.Origins{Variables: map[string]importer.Origin{"regen": {ID: 1234}}, Programs: map[string]importer.Origin{"markise": {ID: 2001}}}
	h := start(t, Options{Backend: b})
	c := newClient(t)
	c.knows = h.ok("listDevices").([]any)
	h.ok("init", c.srv.URL, "x")
	c.wait(1)
	c.take()
	c.quiet()

	change := func(f func(), want ...string) {
		t.Helper()
		b.mu.Lock()
		f()
		b.mu.Unlock()
		h.s.Changed()
		if len(want) == 0 {
			c.quiet()
			return
		}
		c.wait(len(want))
		if calls, _ := c.take(); !reflect.DeepEqual(calls, want) {
			t.Errorf("%v, want %v", calls, want)
		}
	}
	// the description of an imported variable and of an imported program
	change(func() {
		b.vars[0].Def = &model.Variable{Key: "regen", Name: "Regen", Type: model.VarBool, Note: "HAHM"}
	}, "updateDevice x var-regen 0")
	change(func() { b.prgs[0].Note = "neu" }, "updateDevice x prg-markise 0")
	// the description of one made here is not told at all
	change(func() { b.vars[2].Def.Note = "egal" })
	// another import names the serial number; a record comes for a variable that had none; one goes
	change(func() {
		b.origins = importer.Origins{Variables: map[string]importer.Origin{"regen": {ID: 1234, Serial: "NEQ1234567"}, "modus": {ID: 1300}}}
	}, "updateDevice x prg-markise 0", "updateDevice x var-modus 0", "updateDevice x var-regen 0")
	if got := origin(h.ok("getDeviceDescription", "var-regen")); got["LOGIC_REGA_SERIAL"] != "NEQ1234567" || got["LOGIC_DESCRIPTION"] != "HAHM" {
		t.Errorf("after the import: %v", got)
	}
	if got := origin(h.ok("getDeviceDescription", "prg-markise")); len(got) != 0 {
		t.Errorf("the record went: %v", got)
	}
	// another shape and another origin at once: the device goes and comes, and that says it all
	change(func() {
		b.vars[1].Def = &model.Variable{Key: "modus", Name: "Modus", Type: model.VarList, Entries: []string{"Auto"}, Note: "x"}
	}, "deleteDevices x var-modus,var-modus:0,var-modus:1", "newDevices x var-modus,var-modus:0,var-modus:1")
}

// The interface on the real service: what an import recorded in the tree is what the devices
// say, a description edited on the page is told as a change, and the fields are there again
// after a restart on the same folder.
func TestServiceBackendOrigins(t *testing.T) {
	dir := t.TempDir()
	svc, err := service.Open(service.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	who := repo.Author{Name: "Test"}
	if _, err := svc.CreateVariable(&model.Variable{Key: "hier", Name: "Hier", Note: "von hier", Type: model.VarBool, Visible: true}, nil, who); err != nil {
		t.Fatal(err)
	}
	ledger := &importer.Ledger{Source: "ccu", Serial: "3014F711A0001F58A9B2C3D4", Programs: map[int]string{2001: "licht"}, Variables: map[int]string{1234: "urlaub", -17: "tag"}}
	if _, err := svc.ApplyImport(service.Import{
		Variables: []*model.Variable{{Key: "urlaub", Name: "Urlaub", Note: "HAHM", Type: model.VarBool, Visible: true}, {Key: "tag", Name: "Tag", Type: model.VarNumber, Visible: true}},
		Programs:  []*model.Program{{Key: "licht", Name: "Licht", Note: "abends", Visible: true, Operable: true, Rules: []model.Rule{{When: &model.Condition{Op: model.Any}, Then: []model.Action{}}}}},
		Files:     map[string][]byte{importer.LedgerPath("ccu"): ledger.Encode()},
		Message:   "Import",
	}, who); err != nil {
		t.Fatal(err)
	}
	check := func(h *harness) {
		t.Helper()
		for address, want := range map[string]map[string]any{
			"var-urlaub": {"LOGIC_REGA_ID": 1234, "LOGIC_REGA_SERIAL": "3014F711A0001F58A9B2C3D4", "LOGIC_DESCRIPTION": "HAHM"},
			"prg-licht":  {"LOGIC_REGA_ID": 2001, "LOGIC_REGA_SERIAL": "3014F711A0001F58A9B2C3D4", "LOGIC_DESCRIPTION": "abends"},
			"var-tag":    {}, // the import made it up: the CCU had no such object
			"var-hier":   {},
		} {
			if got := origin(h.ok("getDeviceDescription", address)); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %v, want %v", address, got, want)
			}
		}
	}
	h := start(t, Options{Backend: ServiceBackend{Svc: svc}})
	svc.OnChange(h.s.Changed)
	check(h)
	c := newClient(t)
	c.knows = h.ok("listDevices").([]any)
	h.ok("init", c.srv.URL, "x")
	c.wait(1)
	c.drain()
	if _, err := svc.UpdateVariable("urlaub", &model.Variable{Key: "urlaub", Name: "Urlaub", Note: "HAHM Ferien", Type: model.VarBool, Visible: true}, nil, who); err != nil {
		t.Fatal(err)
	}
	c.until("updateDevice x var-urlaub 0")
	if got := origin(h.ok("getDeviceDescription", "var-urlaub")); got["LOGIC_DESCRIPTION"] != "HAHM Ferien" {
		t.Errorf("after the edit: %v", got)
	}
	// deleted here: the device is gone, the record stays - a variable made anew under the key is
	// the imported one again, as another import of the CCU would take it
	if err := svc.DeleteVariable("urlaub", who); err != nil {
		t.Fatal(err)
	}
	c.until("deleteDevices x var-urlaub,var-urlaub:0,var-urlaub:1")
	if _, err := svc.CreateVariable(&model.Variable{Key: "urlaub", Name: "Urlaub", Note: "HAHM", Type: model.VarBool, Visible: true}, nil, who); err != nil {
		t.Fatal(err)
	}
	c.until("newDevices x var-urlaub,var-urlaub:0,var-urlaub:1")
	svc.Close()

	again, err := service.Open(service.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	check(start(t, Options{Backend: ServiceBackend{Svc: again}}))
}
