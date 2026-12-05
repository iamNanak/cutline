package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iamNanak/cutline/pkg/ops/httpapi"
	"github.com/iamNanak/cutline/pkg/ops/opstest"
)

type call struct {
	method, path, body, host, origin string
}

func do(t *testing.T, c call) (int, map[string]any) {
	t.Helper()
	h := httpapi.Handler(opstest.Registry(), nil)
	req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
	req.Host = "127.0.0.1:5573"
	if c.host != "" {
		req.Host = c.host
	}
	if c.origin != "" {
		req.Header.Set("Origin", c.origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %s", rec.Body)
	}
	return rec.Code, body
}

func TestRunOperation(t *testing.T) {
	code, body := do(t, call{method: "POST", path: "/v1/ops/math.add", body: `{"a":1,"b":2}`})
	if code != http.StatusOK || body["result"].(map[string]any)["sum"].(float64) != 3 {
		t.Fatalf("code=%d body=%v", code, body)
	}
}

func TestCatalogListsEveryOperation(t *testing.T) {
	code, body := do(t, call{method: "GET", path: "/v1/ops"})
	if code != http.StatusOK || len(body["ops"].([]any)) != len(opstest.Registry().All()) {
		t.Fatalf("code=%d body=%v", code, body)
	}
}

func TestErrorsMapToStatusCodes(t *testing.T) {
	cases := []struct {
		name string
		c    call
		want int
	}{
		{"bad input", call{method: "POST", path: "/v1/ops/math.add", body: `{"a":"x"}`}, http.StatusBadRequest},
		{"unknown op", call{method: "POST", path: "/v1/ops/nope"}, http.StatusNotFound},
		{"precondition", call{method: "POST", path: "/v1/ops/math.add", body: `{"a":-5,"b":1,"strict":true}`}, http.StatusConflict},
		{"missing dependency", call{method: "POST", path: "/v1/ops/fail.missing"}, http.StatusServiceUnavailable},
		{"internal", call{method: "POST", path: "/v1/ops/fail.bug"}, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, body := do(t, tc.c)
			if code != tc.want {
				t.Fatalf("code=%d want %d body=%v", code, tc.want, body)
			}
			if strings.Contains(stringify(body), "secret internal detail") {
				t.Fatal("internal details leaked")
			}
		})
	}
}

func TestRejectsNonLocalCallers(t *testing.T) {
	cases := map[string]call{
		"dns rebinding host": {method: "GET", path: "/v1/ops", host: "evil.example:5573"},
		"foreign origin":     {method: "POST", path: "/v1/ops/math.add", body: `{}`, origin: "https://evil.example"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if code, _ := do(t, c); code != http.StatusForbidden {
				t.Fatalf("code=%d, want 403", code)
			}
		})
	}
	if code, _ := do(t, call{method: "GET", path: "/healthz", host: "localhost:5573", origin: "http://localhost:5174"}); code != http.StatusOK {
		t.Fatalf("local origin should pass, got %d", code)
	}
}

func stringify(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
