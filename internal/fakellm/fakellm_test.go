package fakellm

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScriptRoutes(t *testing.T) {
	s := New(Script{})
	ts := httptest.NewServer(s)
	defer ts.Close()
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/x/fake/script", strings.NewReader(`{"rules":[{"when":"a","reply":{"text":"b"}}]}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatal(err, resp.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodPut, ts.URL+"/x/fake/script", strings.NewReader(`{`))
	if resp, _ = http.DefaultClient.Do(req); resp.StatusCode != http.StatusBadRequest {
		t.Fatal(resp.StatusCode)
	}
	if resp, _ = http.Get(ts.URL + "/x/fake/script"); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	http.Post(ts.URL+"/x/openai/chat/completions", "application/json", strings.NewReader(`{"messages":[{"role":"user","content":"a"}]}`))
	if len(s.Requests()) != 1 {
		t.Fatal("requests")
	}
	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/x/fake/requests", nil)
	http.DefaultClient.Do(req)
	if len(s.Requests()) != 0 {
		t.Fatal("reset")
	}
	if resp, _ = http.Get(ts.URL + "/x/fake/requests"); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	if resp, _ = http.Get(ts.URL + "/nothing"); resp.StatusCode != 404 {
		t.Fatal(resp.StatusCode)
	}
}

func TestLastUser(t *testing.T) {
	text, _ := lastUser([]byte(`{"messages":[{"role":"user","content":"q"},{"role":"assistant","content":"","tool_calls":[{"id":"c1","function":{"name":"t"}}]},{"role":"tool","tool_call_id":"c1","content":"r1"}]}`))
	if text != "result:t r1" {
		t.Fatalf("%q", text)
	}
	text, _ = lastUser([]byte(`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"u1","name":"n"}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"u1","content":[{"type":"text","text":"ok"}]},{"type":"text","text":"more"}]}]}`))
	if text != "result:n ok\nmore" {
		t.Fatalf("%q", text)
	}
}
