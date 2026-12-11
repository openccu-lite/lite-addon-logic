package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/settings"
)

type setter struct {
	err    error
	writes []settings.Write
	result *bool
	calls  []string
	// progress: SaveWith reports progress
	progress bool
}

func (s *setter) CalibrationResult(_ context.Context, iface, address string, index int) (*bool, error) {
	s.calls = append(s.calls, fmt.Sprintf("result %s %s %d", iface, address, index))
	return s.result, s.err
}

func (s *setter) Calibrate(_ context.Context, iface, address string, index int, action string) error {
	s.calls = append(s.calls, fmt.Sprintf("calibrate %s %s %d %s", iface, address, index, action))
	return s.err
}

func TestCalibrationRoutes(t *testing.T) {
	st := &setter{}
	var logged []string
	srv := serve(t, Options{Settings: st, Log: func(f string, a ...any) { logged = append(logged, f) }})
	base := srv.URL + "/api/v1/devices/HmIP-RF/A/channels/3/calibration"
	if code, body := get(t, base); code != 200 || strings.TrimSpace(body) != `{"result":null}` {
		t.Fatalf("unknown: %d %s", code, body)
	}
	on := true
	st.result = &on
	if code, body := get(t, base); code != 200 || strings.TrimSpace(body) != `{"result":true}` {
		t.Fatalf("set: %d %s", code, body)
	}
	if code, body := send(t, http.MethodPost, base, `{"action":"START"}`); code != 200 || !strings.Contains(body, `"ok":true`) || len(logged) != 1 {
		t.Fatalf("start: %d %s", code, body)
	}
	if strings.Join(st.calls, "|") != "result HmIP-RF A 3|result HmIP-RF A 3|calibrate HmIP-RF A 3 START" {
		t.Fatalf("calls %v", st.calls)
	}
	if code, _ := send(t, http.MethodPost, base, `[`); code != 422 {
		t.Fatalf("broken: %d", code)
	}
	for _, bad := range []string{"x", "-1"} {
		u := srv.URL + "/api/v1/devices/HmIP-RF/A/channels/" + bad + "/calibration"
		if code, _ := get(t, u); code != 404 {
			t.Fatalf("index %s: %d", bad, code)
		}
		if code, _ := send(t, http.MethodPost, u, `{"action":"STOP"}`); code != 404 {
			t.Fatalf("index %s: %d", bad, code)
		}
	}
	for err, want := range map[error]int{settings.ErrUnknown: 404, errors.New("down"): 502} {
		st.err = err
		if code, _ := get(t, base); code != want {
			t.Errorf("result %v: %d", err, code)
		}
		if code, _ := send(t, http.MethodPost, base, `{"action":"STOP"}`); code != want {
			t.Errorf("calibrate %v: %d", err, code)
		}
	}
	srv = serve(t, Options{})
	if code, _ := get(t, srv.URL+"/api/v1/devices/HmIP-RF/A/channels/3/calibration"); code != 503 {
		t.Fatalf("no settings: %d", code)
	}
	if code, _ := send(t, http.MethodPost, srv.URL+"/api/v1/devices/HmIP-RF/A/channels/3/calibration", `{}`); code != 503 {
		t.Fatalf("no settings: %d", code)
	}
}

func (s *setter) Read(_ context.Context, iface, address string) (settings.Device, error) {
	return settings.Device{Interface: iface, Address: address, Type: "T", Paramsets: []settings.Entry{}}, s.err
}

func (s *setter) SaveWith(_ context.Context, _, _ string, writes []settings.Write, progress func(settings.Progress)) (settings.Result, error) {
	s.writes = writes
	if progress != nil && s.progress {
		progress(settings.Progress{Waiting: true, Total: 1})
		progress(settings.Progress{Done: 0, Total: 1, Address: "A:1"})
		progress(settings.Progress{Done: 1, Total: 1})
	}
	return settings.Result{Results: []settings.Outcome{{Address: "A:1", OK: true}}, Pending: true}, s.err
}

func TestSettingsSaveStream(t *testing.T) {
	st := &setter{progress: true}
	srv := serve(t, Options{Settings: st})
	base := srv.URL + "/api/v1/devices/HmIP-RF/A/settings"
	put := func() (int, string, string) {
		req, _ := http.NewRequest(http.MethodPut, base, strings.NewReader(`{"paramsets":[{"address":"A:1","values":{"X":1}}]}`))
		req.Header.Set("X-CCU-Addon-Request", "1")
		req.Header.Set("Accept", "application/x-ndjson")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header.Get("Content-Type"), string(b)
	}
	code, ct, body := put()
	want := `{"progress":{"waiting":true,"done":0,"total":1}}
{"progress":{"done":0,"total":1,"address":"A:1"}}
{"progress":{"done":1,"total":1}}
{"result":{"results":[{"address":"A:1","ok":true}],"pending":true}}
`
	if code != 200 || ct != "application/x-ndjson" || body != want {
		t.Fatalf("stream: %d %s\n%s", code, ct, body)
	}
	// a failure after the first line is the stream's last line
	st.err = errors.New("down")
	if code, _, body := put(); code != 200 || !strings.HasSuffix(body, `{"error":"system","message":"down"}`+"\n") {
		t.Fatalf("failed: %d %s", code, body)
	}
	// a refusal before anything was sent keeps its status
	st.progress, st.err = false, settings.ErrUnknown
	if code, ct, _ := put(); code != 404 || ct == "application/x-ndjson" {
		t.Fatalf("refused: %d %s", code, ct)
	}
	// without errors and without progress, the stream asked for is a plain answer
	st.err = nil
	if code, ct, body := put(); code != 200 || !strings.HasPrefix(ct, "application/json") || !strings.Contains(body, `"pending":true`) {
		t.Fatalf("plain: %d %s %s", code, ct, body)
	}
}

func (s *setter) Radio(context.Context, string, string) (settings.Radio, error) {
	v := -60.0
	return settings.Radio{Device: &v}, s.err
}

func TestRadioRoute(t *testing.T) {
	st := &setter{}
	srv := serve(t, Options{Settings: st})
	base := srv.URL + "/api/v1/devices/BidCos-RF/A/radio"
	if code, body := get(t, base); code != 200 || !strings.Contains(body, `"rssi_device":-60`) || !strings.Contains(body, `"rssi_peer":null`) {
		t.Fatalf("%d %s", code, body)
	}
	st.err = errors.New("down")
	if code, _ := get(t, base); code != 502 {
		t.Fatalf("an error: %d", code)
	}
	srv = serve(t, Options{})
	if code, _ := get(t, srv.URL+"/api/v1/devices/BidCos-RF/A/radio"); code != 503 {
		t.Fatalf("no settings: %d", code)
	}
}

func TestSettingsRoutes(t *testing.T) {
	st := &setter{}
	var logged []string
	srv := serve(t, Options{Settings: st, Log: func(f string, a ...any) { logged = append(logged, f) }})
	base := srv.URL + "/api/v1/devices/HmIP-RF/A/settings"
	if code, body := get(t, base); code != 200 || !strings.Contains(body, `"type":"T"`) {
		t.Fatalf("read: %d %s", code, body)
	}
	code, body := send(t, http.MethodPut, base, `{"paramsets":[{"address":"A:1","values":{"X":0.5}}]}`)
	if code != 200 || !strings.Contains(body, `"pending":true`) || string(st.writes[0].Values["X"]) != "0.5" || len(logged) != 1 {
		t.Fatalf("save: %d %s %+v", code, body, st.writes)
	}
	if code, _ := send(t, http.MethodPut, base, `[`); code != 422 {
		t.Fatalf("broken: %d", code)
	}
	for err, want := range map[error]int{
		&settings.InvalidError{Problems: []settings.Problem{{Address: "A:1", Param: "X", Code: "out-of-range", Message: "m"}}}: 422,
		settings.ErrUnknown: 404,
		errors.New("down"):  502,
	} {
		st.err = err
		if code, body := get(t, base); code != want {
			t.Errorf("read %v: %d %s", err, code, body)
		}
		code, body := send(t, http.MethodPut, base, `{"paramsets":[]}`)
		if code != want {
			t.Errorf("save %v: %d %s", err, code, body)
		}
		if want == 422 && !strings.Contains(body, `"problems":[{"address":"A:1","param":"X","code":"out-of-range"`) {
			t.Errorf("problems %s", body)
		}
	}
	srv = serve(t, Options{})
	if code, _ := get(t, srv.URL+"/api/v1/devices/HmIP-RF/A/settings"); code != 503 {
		t.Fatalf("no settings: %d", code)
	}
	if code, _ := send(t, http.MethodPut, srv.URL+"/api/v1/devices/HmIP-RF/A/settings", `{}`); code != 503 {
		t.Fatalf("no settings: %d", code)
	}
}
