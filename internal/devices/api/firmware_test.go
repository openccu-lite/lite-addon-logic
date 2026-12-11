package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/firmware"
)

// fw is a Firmware that records its calls.
type fw struct {
	calls []string
	err   error
}

func (x *fw) Status(_ context.Context, fresh bool) firmware.Status {
	if fresh {
		x.calls = append(x.calls, "fresh")
	}
	return firmware.Status{Fetch: true, Devices: map[string]firmware.Info{"HmIP-RF/A": {Latest: "1.2.0"}}, Batch: []firmware.Item{{ID: "HmIP-RF/A", State: firmware.Queued}}}
}
func (x *fw) Update(ids []string) error {
	x.calls = append(x.calls, "update "+strings.Join(ids, ","))
	return x.err
}
func (x *fw) Cancel() { x.calls = append(x.calls, "cancel") }

func TestFirmwareRoutes(t *testing.T) {
	x := &fw{}
	srv := serve(t, Options{Firmware: x})
	base := srv.URL + "/api/v1/firmware"
	if code, body := get(t, base+"?fresh=1"); code != 200 || !strings.Contains(body, `"latest":"1.2.0"`) || !strings.Contains(body, `"state":"queued"`) {
		t.Fatalf("status: %d %s", code, body)
	}
	if code, body := post(t, base+"/update", `{"ids":["HmIP-RF/A","BidCos-RF/B"]}`); code != 200 || !strings.Contains(body, `"batch"`) {
		t.Fatalf("update: %d %s", code, body)
	}
	if code, body := send(t, "DELETE", base+"/update", ""); code != 200 || !strings.Contains(body, `"batch"`) {
		t.Fatalf("cancel: %d %s", code, body)
	}
	if got := strings.Join(x.calls, "|"); got != "fresh|update HmIP-RF/A,BidCos-RF/B|cancel" {
		t.Fatal(got)
	}
	if code, _ := post(t, base+"/update", "["); code != 422 {
		t.Fatalf("a broken body: %d", code)
	}
	x.err = firmware.ErrNothing
	if code, _ := post(t, base+"/update", `{}`); code != 422 {
		t.Fatalf("no ids: %d", code)
	}
	x.err = errors.New("other")
	if code, _ := post(t, base+"/update", `{"ids":["x"]}`); code != 502 {
		t.Fatalf("an error: %d", code)
	}
	srv = serve(t, Options{})
	base = srv.URL + "/api/v1/firmware"
	for _, c := range []struct{ method, path string }{{"GET", ""}, {"POST", "/update"}, {"DELETE", "/update"}} {
		if code, _ := send(t, c.method, base+c.path, "{}"); code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
	}
}
