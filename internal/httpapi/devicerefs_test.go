package httpapi

import (
	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/api"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

// The devices area reads Logic's helpers and the variables assigned to a channel from Logic's
// own stores; the routes are an administrator's.
func TestDeviceRefs(t *testing.T) {
	e := newEnv(t)
	who := repo.Author{Name: "test"}
	if _, err := e.svc.CreateHelper(service.HelperInput{Kind: "energy", Channel: "HmIP-RF/000A:6", Names: map[string]string{"total": "Energie Waschmaschine", "today": "Energie heute"}}, who); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateVariable(&model.Variable{Name: "Fenster offen", Type: model.VarBool, Visible: true, Channel: "HmIP-RF/000B:1"}, true, who); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateVariable(&model.Variable{Name: "Ohne Kanal", Type: model.VarNumber, Visible: true}, nil, who); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(DeviceRefs{Svc: e.svc}.DeviceRefs())
	got := string(b)
	for _, want := range []string{
		`"helpers":[{"kind":"energy","channel":"HmIP-RF/000A:6","variable":"energie-waschmaschine","name":"Energie Waschmaschine"}]`,
		`"channel":"HmIP-RF/000B:1"`, `"name":"Fenster offen"`, `"value":true`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%s not in %s", want, got)
		}
	}
	// (a helper's variables count as assigned to its channel; the helper itself is named once, by its lead)
	if !strings.Contains(got, `"key":"energie-heute"`) || strings.Count(got, `"variable":`) != 1 {
		t.Errorf("the helper's variables: %s", got)
	}
	if strings.Contains(got, "Ohne Kanal") {
		t.Errorf("too much: %s", got)
	}

	// mounted: the route is there for an administrator, refused below
	srv := newServer(t, Options{Service: e.svc, Devices: api.New(api.Options{Refs: DeviceRefs{Svc: e.svc}})})
	res, err := http.Get(srv.URL + "/addons/logic/api/v1/devices/refs")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("refs: %d", res.StatusCode)
	}
	user := newServer(t, Options{Service: e.svc, Devices: api.New(api.Options{}), Wrap: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, addonkit.WithSession(r, &addonkit.SessionInfo{ID: "s", User: "u", Level: addonkit.LevelUser}))
		})
	}})
	for _, p := range []string{"api/v1/devices/refs", "api/v1/devices/view", "img/50/x.png"} {
		if res, err := http.Get(user.URL + "/addons/logic/" + p); err != nil || res.StatusCode != 403 {
			t.Fatalf("%s below administer: %v %v", p, err, res)
		}
	}
	if res, err := http.Get(srv.URL + "/addons/logic/img/50/x.png"); err != nil || res.StatusCode != 404 {
		t.Fatalf("a picture without the catalogue: %v %v", err, res)
	}
}
