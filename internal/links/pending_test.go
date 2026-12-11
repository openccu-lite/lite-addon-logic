package links_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/links"
)

func TestPending(t *testing.T) {
	r := newReader()
	ctx := context.Background()
	// the list marks the office switch's links with the device that waits
	l, err := r.List(ctx, links.Query{Lang: "en"})
	if err != nil {
		t.Fatal(err)
	}
	office := rowOf(t, l, "00000000000009:1", "00000000000004:4")
	if !office.Pending || !slices.Equal(office.PendingDevices, []string{"00000000000009"}) {
		t.Errorf("office row: pending %v %v", office.Pending, office.PendingDevices)
	}
	if flur := rowOf(t, l, "00000000000010:1", "00000000000014:2"); flur.Pending || len(flur.PendingDevices) != 0 {
		t.Errorf("flur row: %v %v", flur.Pending, flur.PendingDevices)
	}

	// asked live: the battery wall switch, the mains blind actuator (a channel stands for its
	// device, a device twice is answered once), the wired actuator, one nobody knows
	ask := []string{"HmIP-RF/00000000000009", "HmIP-RF/00000000000004:4", "HmIP-RF/00000000000004", "HmIP-RF/00000000000014", "HmIP-RF/NOPE", "Nowhere/X"}
	ds, err := r.Pending(ctx, ask)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 5 {
		t.Fatalf("devices %+v", ds)
	}
	sw, blind, wired := ds[0], ds[1], ds[2]
	if !sw.Pending || sw.Name != "Wandtaster Büro" || sw.Type != "HMIP-WRC2" || sw.RxMode == nil || *sw.RxMode != 4 ||
		!slices.Contains(sw.MaintenanceParams, "LOW_BAT") || !slices.Contains(sw.Channels, "KEY_TRANSCEIVER") || slices.Contains(sw.Channels, "MAINTENANCE") {
		t.Errorf("switch %+v", sw)
	}
	if blind.Pending || blind.Address != "00000000000004" || slices.Contains(blind.MaintenanceParams, "LOW_BAT") || blind.Error != "" {
		t.Errorf("blind %+v", blind)
	}
	if wired.Pending || wired.Type != "HmIPW-DRS8" {
		t.Errorf("wired %+v", wired)
	}
	if ds[3].Error != "unknown device" || ds[4].Error != "unknown device" || ds[4].Interface != "Nowhere" {
		t.Errorf("unknown %+v %+v", ds[3], ds[4])
	}

	// the device takes its data: asked again, it is no longer pending; then it waits again
	scenario(t, "clearConfigPending", "hmip", "00000000000009")
	if ds, _ := r.Pending(ctx, ask[:1]); len(ds) != 1 || ds[0].Pending {
		t.Errorf("cleared: %+v", ds)
	}
	scenario(t, "setConfigPending", "hmip", "00000000000009", map[string]any{"sticky": true})
	if ds, _ := r.Pending(ctx, ask[:1]); len(ds) != 1 || !ds[0].Pending {
		t.Errorf("set again: %+v", ds)
	}

	// at most MaxPendingDevices are answered
	many := make([]string, links.MaxPendingDevices+5)
	for i := range many {
		many[i] = "HmIP-RF/X" + strings.Repeat("1", i+1)
	}
	if ds, _ := r.Pending(ctx, many); len(ds) != links.MaxPendingDevices {
		t.Errorf("many: %d", len(ds))
	}
}
