package fakesys

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type pairingView struct {
	Now           string `json:"now"`
	Since         string `json:"since"`
	KeyServerMode string `json:"keyserver_mode"`
	Attempts      []struct {
		SGTIN    string            `json:"sgtin"`
		Address  string            `json:"address"`
		Requests int               `json:"requests"`
		Outcome  string            `json:"outcome"`
		Reason   string            `json:"reason"`
		Failed   bool              `json:"failed"`
		Message  map[string]string `json:"message"`
	} `json:"attempts"`
}

func readPairing(t *testing.T, u string) (int, pairingView) {
	t.Helper()
	res, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var v pairingView
	_ = json.NewDecoder(res.Body).Decode(&v)
	return res.StatusCode, v
}

// A declined key, a key server that refuses and one not reached come out of the pairing route as
// the system reads them from hmipserver's lines; a window starts at the system's own now.
func TestPairing(t *testing.T) {
	sys, srv := world(t, Options{})
	route := srv.URL + "/api/system/v1/radio/hmip/pairing"
	_, before := readPairing(t, route)
	if before.Now == "" || before.KeyServerMode != "KEYSERVER_LOCAL" {
		t.Fatalf("%+v", before)
	}
	key := "00112233445566778899AABBCCDDEEFF"
	scenario(t, srv.URL, "scriptInclusion", `["hmip","3014F711A0000000000000D1",{"key":"`+key+`"}]`)
	scenario(t, srv.URL, "scriptInclusion", `["hmip","3014F711A0000000000000D2",{"refuse":"key-server"}]`)
	scenario(t, srv.URL, "scriptInclusion", `["hmip","3014F711A0000000000000D3",{"refuse":"unreachable"}]`)
	list := `[{"ADDRESS":"3014F711A0000000000000D1","KEY_MODE":"LOCAL","KEY":"FF112233445566778899AABBCCDDEEFF"},{"ADDRESS":"3014F711A0000000000000D2"},{"ADDRESS":"3014F711A0000000000000D3"}]`
	if out := rpc(t, srv.URL, "HmIP-RF", `{"method":"setInstallModeWithWhitelist","params":[true,60,`+list+`]}`); out["error"] != nil {
		t.Fatalf("%v", out)
	}
	var v pairingView
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, v = readPairing(t, route+"?since="+url.QueryEscape(before.Now))
		if len(v.Attempts) >= 3 || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	rpc(t, srv.URL, "HmIP-RF", `{"method":"setInstallMode","params":[false]}`)
	got := map[string]string{}
	for _, a := range v.Attempts {
		got[a.SGTIN] = a.Outcome + "/" + a.Reason
		if !a.Failed || !strings.Contains(a.Message["de"], a.SGTIN) || a.Message["en"] == "" || a.Requests < 1 || a.Address != a.SGTIN[10:] {
			t.Errorf("%+v", a)
		}
	}
	want := map[string]string{"3014F711A0000000000000D1": "key-mismatch/key-mismatch", "3014F711A0000000000000D2": "rejected/key-server-refused", "3014F711A0000000000000D3": "aborted/key-server-unreachable"}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %s, want %s", k, got[k], w)
		}
	}
	if v.Since == "" {
		t.Fatal("since is not answered")
	}
	// in local key mode the refusal is the system's own: no key
	sys.SetKeyServerMode("LOCAL")
	_, v = readPairing(t, route)
	for _, a := range v.Attempts {
		if a.SGTIN == "3014F711A0000000000000D2" && a.Reason != "no-key" {
			t.Errorf("%+v", a)
		}
	}
	// a window after the attempts: none of them
	_, v = readPairing(t, route+"?since="+url.QueryEscape(time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)))
	if len(v.Attempts) != 0 {
		t.Fatalf("%+v", v.Attempts)
	}
	if code, _ := readPairing(t, route+"?since=yesterday"); code != 400 {
		t.Fatalf("a since that is no time: %d", code)
	}
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/dev/keyserver-mode/KEYSERVER", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if _, v = readPairing(t, route); v.KeyServerMode != "KEYSERVER" {
		t.Fatal(v.KeyServerMode)
	}
}

// The fold is occulited's: the requests counted, a failure not hidden by a later request that came
// at the wrong moment, a pairing that worked ending the story, and a new story after it.
func TestFoldInclusions(t *testing.T) {
	type l = struct{ kind, sgtin, at, line string }
	got := foldInclusions([]l{
		{"asked", "A", "1", ""}, {"key-mismatch", "A", "1", "m"},
		{"asked", "B", "2", ""},
		{"asked", "A", "3", ""}, {"other-device", "A", "3", "o"},
		{"asked", "C", "4", ""}, {"included", "C", "4", "i"},
		{"asked", "C", "5", ""}, {"rejected", "C", "5", "r"},
	})
	want := []string{"A key-mismatch 2 1", "B asked 1 2", "C rejected 2 5"}
	for i, a := range got {
		if s := fmt.Sprintf("%s %s %d %s", a.sgtin, a.outcome, a.requests, a.at); s != want[i] {
			t.Errorf("%d: %s, want %s", i, s, want[i])
		}
	}
	for outcome, want := range map[string]string{"included": "", "asked": "incomplete", "rejected": "key-server-refused", "aborted": "key-server-unreachable", "other-device": "other-device"} {
		if r := pairingReason(outcome, "KEYSERVER"); r != want {
			t.Errorf("%s: %s", outcome, r)
		}
	}
	if pairingReason("rejected", "LOCAL") != "no-key" || pairingFailure("other-device") || pairingFailure("incomplete") || !pairingFailure("no-key") {
		t.Fatal("reasons")
	}
	if deviceAddressOf("short") != "" || deviceAddressOf("3014F711A00000000000ABCD") != "0000000000ABCD" {
		t.Fatal(deviceAddressOf("3014F711A00000000000ABCD"))
	}
}
