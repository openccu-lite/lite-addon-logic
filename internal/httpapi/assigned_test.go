package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
)

// The variables assigned to a channel, with their values: by channel, by device, all of them.
func TestAssignedRoute(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct {
		v     *model.Variable
		value any
	}{
		{&model.Variable{Name: "Fenster offen", Type: model.VarBool, Visible: true, Channel: "HmIP-RF/000A1B2C3D4E03:3"}, true},
		{&model.Variable{Name: "Zähler", Type: model.VarNumber, Visible: true, Channel: "HmIP-RF/000A1B2C3D4E03:4"}, 7.0},
		{&model.Variable{Name: "Ohne Kanal", Type: model.VarBool, Visible: true}, nil},
	} {
		if _, err := e.svc.CreateVariable(c.v, c.value, repo.Author{Name: "t"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		query, want string
	}{
		{"?device=HmIP-RF/000A1B2C3D4E03:3", "[map[channel:HmIP-RF/000A1B2C3D4E03:3 key:fenster-offen name:Fenster offen type:bool value:true]]"},
		{"?device=HmIP-RF/000A1B2C3D4E03", "[map[channel:HmIP-RF/000A1B2C3D4E03:3 key:fenster-offen name:Fenster offen type:bool value:true] map[channel:HmIP-RF/000A1B2C3D4E03:4 key:zaehler name:Zähler type:number value:7]]"},
		{"", "[map[channel:HmIP-RF/000A1B2C3D4E03:3 key:fenster-offen name:Fenster offen type:bool value:true] map[channel:HmIP-RF/000A1B2C3D4E03:4 key:zaehler name:Zähler type:number value:7]]"},
		{"?device=BidCos-RF/000A1B2C3D4E03", "[]"},
	} {
		if got := fmt.Sprint(e.want(http.StatusOK, "", "GET", "devices/assigned"+c.query, nil)["variables"]); got != c.want {
			t.Errorf("%q: %s", c.query, got)
		}
	}
	for _, bad := range []string{"ALT0000000001", "HmIP-RF/", "HmIP-RF/A:1:2"} {
		e.want(http.StatusBadRequest, "invalid", "GET", "devices/assigned?device="+bad, nil)
	}
}
