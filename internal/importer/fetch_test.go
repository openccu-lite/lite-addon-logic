package importer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFetchSystem(t *testing.T) {
	body, err := os.ReadFile("../regadom/testdata/fixture.regadom")
	if err != nil {
		t.Fatal(err)
	}
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != SystemPath || r.Method != http.MethodGet {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if status != http.StatusOK {
			http.Error(w, `{"error":{"code":"x"}}`, status)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	src, err := FetchSystem(context.Background(), srv.Client(), srv.URL+"/")
	if err != nil || src.Kind != "regadom" || len(src.DB.Programs) != 20 {
		t.Fatalf("%+v %v", src, err)
	}
	// the kept database is this system's own: its serial number is the one this system says,
	// the SGTIN before the radio module's serial number
	if src.Serial != "" {
		t.Errorf("a serial number where the system has no file: %q", src.Serial)
	}
	dir := t.TempDir()
	defer func(was []string) { SerialFiles = was }(SerialFiles)
	SerialFiles = []string{filepath.Join(dir, "board_sgtin"), filepath.Join(dir, "board_serial")}
	for _, c := range []struct{ sgtin, serial, want string }{
		{"", "", ""},
		{"", "NEQ1234567\n", "NEQ1234567"},
		{" \n", "NEQ1234567", "NEQ1234567"},
		{"3014F711A0001F58A9B2C3D4\n", "58A9B2C3D4\n", "3014F711A0001F58A9B2C3D4"},
	} {
		for i, text := range []string{c.sgtin, c.serial} {
			_ = os.Remove(SerialFiles[i])
			if text != "" {
				if err := os.WriteFile(SerialFiles[i], []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		if src, err := FetchSystem(context.Background(), srv.Client(), srv.URL); err != nil || src.Serial != c.want {
			t.Errorf("%+v: %q %v", c, src.Serial, err)
		}
	}
	status = http.StatusNotFound
	if _, err := FetchSystem(context.Background(), srv.Client(), srv.URL); !errors.Is(err, ErrNoSystemDatabase) {
		t.Errorf("none kept: %v", err)
	}
	status = http.StatusForbidden
	if _, err := FetchSystem(context.Background(), srv.Client(), srv.URL); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("refused: %v", err)
	}
	srv.Close()
	if _, err := FetchSystem(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Error("an unreachable system")
	}
	if _, err := FetchSystem(context.Background(), srv.Client(), "http://bad host\x7f"); err == nil {
		t.Error("a URL that is none")
	}
}
