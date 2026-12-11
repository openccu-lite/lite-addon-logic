package httpapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/links"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

// fakeLinks stands in for the link reader: it records the questions and answers fail when set.
type fakeLinks struct {
	asked []string
	fail  error
}

func (f *fakeLinks) note(s string) error {
	f.asked = append(f.asked, s)
	return f.fail
}

func (f *fakeLinks) List(ctx context.Context, q links.Query) (*links.List, error) {
	if err := f.note("list " + q.Lang + " " + q.Device + " " + strings.Join(q.Receivers, ",")); err != nil {
		return nil, err
	}
	return &links.List{Revision: 1, Links: []links.Row{{Interface: "HmIP-RF", Summary: "Schalter"}}}, nil
}

func (f *fakeLinks) Link(ctx context.Context, iface, sender, receiver, lang string) (*links.Detail, error) {
	if err := f.note("link " + iface + " " + sender + " " + receiver + " " + lang); err != nil {
		return nil, err
	}
	return &links.Detail{Row: links.Row{Interface: iface}}, nil
}

func (f *fakeLinks) Candidates(ctx context.Context, channel string, asSender bool, lang string) ([]links.Candidate, error) {
	role := "receivers"
	if !asSender {
		role = "senders"
	}
	if err := f.note("candidates " + channel + " " + role); err != nil {
		return nil, err
	}
	return []links.Candidate{{Interface: "HmIP-RF"}}, nil
}

func (f *fakeLinks) Outputs(ctx context.Context, device string) ([]links.OutputRef, error) {
	if err := f.note("outputs " + device); err != nil {
		return nil, err
	}
	return []links.OutputRef{{ID: "X:1"}}, nil
}

func (f *fakeLinks) Output(ctx context.Context, iface, id, lang string) (*links.Output, error) {
	if err := f.note("output " + iface + " " + id + " " + lang); err != nil {
		return nil, err
	}
	return &links.Output{Interface: iface, ID: id}, nil
}

func (f *fakeLinks) Refresh(ctx context.Context, iface string) error {
	return f.note("refresh")
}

func (f *fakeLinks) Senders(ctx context.Context, lang string) ([]links.Candidate, error) {
	if err := f.note("senders " + lang); err != nil {
		return nil, err
	}
	return []links.Candidate{{Interface: "HmIP-RF"}}, nil
}

func (f *fakeLinks) Draft(ctx context.Context, iface, sender, receiver, lang string) (*links.Detail, error) {
	if err := f.note("draft " + iface + " " + sender + " " + receiver + " " + lang); err != nil {
		return nil, err
	}
	return &links.Detail{Row: links.Row{Interface: iface}, New: true}, nil
}

func (f *fakeLinks) Check(ctx context.Context, plan links.Plan) (links.Plan, error) {
	if err := f.note(fmt.Sprintf("check %s %d", plan.Interface, len(plan.Steps))); err != nil {
		return plan, err
	}
	return plan, nil
}

func (f *fakeLinks) Apply(ctx context.Context, plan links.Plan, who string) (*links.Result, error) {
	if err := f.note(fmt.Sprintf("apply %s %d %s", plan.Interface, len(plan.Steps), who)); err != nil {
		return nil, err
	}
	return &links.Result{Interface: plan.Interface, Status: links.StepDone}, nil
}

func (f *fakeLinks) Remove(ctx context.Context, iface, sender, receiver, who string) (*links.Snapshot, error) {
	if err := f.note("remove " + iface + " " + sender + " " + receiver + " " + who); err != nil {
		return nil, err
	}
	return &links.Snapshot{Interface: iface, Sender: sender, Receiver: receiver}, nil
}

func (f *fakeLinks) Test(ctx context.Context, iface, sender, receiver string, long bool) error {
	return f.note(fmt.Sprintf("test %s %s %s %v", iface, sender, receiver, long))
}

func (f *fakeLinks) PairOf(ctx context.Context, sender, receiver, lang string) (*links.Pair, error) {
	if err := f.note("pair " + sender + " " + receiver); err != nil {
		return nil, err
	}
	return &links.Pair{}, nil
}

func (f *fakeLinks) Compose(ctx context.Context, iface, revision string, changes []links.Change, lang string) (*links.Composed, error) {
	if err := f.note(fmt.Sprintf("compose %s %s %d", iface, revision, len(changes))); err != nil {
		return nil, err
	}
	return &links.Composed{Plan: links.Plan{Interface: iface}}, nil
}

func (f *fakeLinks) Pending(ctx context.Context, devices []string) ([]links.PendingDevice, error) {
	if err := f.note("pending " + strings.Join(devices, ",")); err != nil {
		return nil, err
	}
	return []links.PendingDevice{{Interface: "HmIP-RF", Address: "A", Pending: true}}, nil
}

func TestLinkRoutes(t *testing.T) {
	svc, err := service.Open(service.Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	fl := &fakeLinks{}
	e := &env{t: t, svc: svc, sys: &fakeSystem{}, now: time.Unix(1800000000, 0)}
	e.srv = newServer(t, Options{Service: svc, System: e.sys, Links: fl})
	for _, c := range []struct {
		method, path string
		status       int
		asked        string
	}{
		{"GET", "/links?lang=en&device=HmIP-RF/A&receiver=HmIP-RF/B:1&receiver=HmIP-RF/C:1", 200, "list en HmIP-RF/A HmIP-RF/B:1,HmIP-RF/C:1"},
		{"POST", "/links/reload", 200, "refresh"},
		{"GET", "/links/candidates?sender=HmIP-RF/A:1", 200, "candidates HmIP-RF/A:1 receivers"},
		{"GET", "/links/candidates?receiver=HmIP-RF/B:1&lang=en", 200, "candidates HmIP-RF/B:1 senders"},
		{"GET", "/links/candidates", 400, ""},
		{"GET", "/links/HmIP-RF/A:1/B:1", 200, "link HmIP-RF A:1 B:1 de"},
		{"GET", "/outputs?device=HmIP-RF/X", 200, "outputs HmIP-RF/X"},
		{"GET", "/outputs", 400, ""},
		{"GET", "/outputs/HmIP-RF/X:1?lang=en", 200, "output HmIP-RF X:1 en"},
		{"GET", "/links/pending?device=HmIP-RF/A&device=HmIP-RF/B:1", 200, "pending HmIP-RF/A,HmIP-RF/B:1"},
		{"GET", "/links/pending", 400, ""},
	} {
		fl.asked = nil
		status, out := e.do(c.method, c.path, nil)
		if status != c.status {
			t.Errorf("%s %s: %d %v", c.method, c.path, status, out)
		}
		if c.asked != "" && (len(fl.asked) == 0 || fl.asked[0] != c.asked) {
			t.Errorf("%s %s asked %v", c.method, c.path, fl.asked)
		}
	}
	// what the reader cannot answer
	for _, c := range []struct {
		err    error
		status int
	}{{links.ErrNotFound, 404}, {errors.New("timeout"), 502}} {
		fl.fail = c.err
		for _, p := range [][2]string{{"GET", "/links"}, {"POST", "/links/reload"}, {"GET", "/links/candidates?sender=x"}, {"GET", "/links/I/A:1/B:1"}, {"GET", "/outputs?device=I/X"}, {"GET", "/outputs/I/X:1"}, {"GET", "/links/pending?device=I/X"}} {
			if status, _ := e.do(p[0], p[1], nil); status != c.status {
				t.Errorf("%v %s: %d", c.err, p[1], status)
			}
		}
	}
}

func TestDeviceData(t *testing.T) {
	www := t.TempDir()
	dir := filepath.Join(www, "hdc", "profiles")
	_ = os.MkdirAll(dir, 0o755)
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = zw.Write([]byte(`{"packed":true}`))
	_ = zw.Close()
	_ = os.WriteFile(filepath.Join(dir, "SWITCH.json.gz"), b.Bytes(), 0o644)
	_ = os.WriteFile(filepath.Join(www, "hdc", "plain.json"), []byte(`{"plain":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(www, "hdc", "broken.json.gz"), []byte("no"), 0o644)
	_ = os.WriteFile(filepath.Join(www, "index.html"), []byte("<title>page</title>"), 0o644)
	srv := newServer(t, Options{WWW: www, Version: "9"})
	base := srv.URL + "/addons/logic/hdc/"
	ask := func(name string, hdr map[string]string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", base+name, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		tr := &http.Transport{DisableCompression: true}
		res, err := (&http.Client{Transport: tr}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res, string(body)
	}
	res, body := ask("profiles/SWITCH.json", map[string]string{"Accept-Encoding": "gzip"})
	if res.StatusCode != 200 || res.Header.Get("Content-Encoding") != "gzip" || body != b.String() {
		t.Errorf("gzip: %d %v", res.StatusCode, res.Header)
	}
	etag := res.Header.Get("ETag")
	if res, _ = ask("profiles/SWITCH.json", map[string]string{"If-None-Match": etag}); res.StatusCode != http.StatusNotModified {
		t.Errorf("etag: %d", res.StatusCode)
	}
	if res, body = ask("profiles/SWITCH.json", nil); res.StatusCode != 200 || body != `{"packed":true}` {
		t.Errorf("unpacked: %d %s", res.StatusCode, body)
	}
	if res, body = ask("plain.json", nil); res.StatusCode != 200 || body != `{"plain":true}` {
		t.Errorf("plain: %d %s", res.StatusCode, body)
	}
	if res, _ = ask("broken.json", nil); res.StatusCode != 500 {
		t.Errorf("broken: %d", res.StatusCode)
	}
	for _, bad := range []string{"missing.json", "plain.txt"} {
		if res, _ = ask(bad, nil); res.StatusCode != 404 {
			t.Errorf("%s: %d", bad, res.StatusCode)
		}
	}
	if DeviceDataFS(www) == nil {
		t.Error("DeviceDataFS")
	}
}
