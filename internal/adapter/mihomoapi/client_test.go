package mihomoapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInspect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/version":
			_, _ = w.Write([]byte(`{"version":"v1.19.34"}`))
		case "/configs":
			_, _ = w.Write([]byte(`{"mode":"rule"}`))
		case "/proxies":
			_, _ = w.Write([]byte(`{"proxies":{"DIRECT":{},"PROXY":{},"REJECT":{}}}`))
		case "/rules":
			_, _ = w.Write([]byte(`{"rules":[{"type":"RuleSet","payload":"rk-ai-block","proxy":"REJECT"},{"type":"RuleSet","payload":"rk-ai","proxy":"route-kit"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(srv.URL, "test-secret")
	c.HTTPClient = srv.Client()

	got, err := c.Inspect(context.Background())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if !got.Reachable || got.Version != "v1.19.34" || got.Mode != "rule" || got.ProxyCount != 3 || got.RuleCount != 2 || !got.AIBlockPresent || !got.AIBlockBeforeAI {
		t.Fatalf("unexpected status: %+v", got)
	}
}
