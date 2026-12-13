package mihomoapi

import (
	"context"
	"encoding/json"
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

func TestInspectWebRTC(t *testing.T) {
	const guard = `{"type":"RuleSet","payload":"rk-webrtc-guard","proxy":"REJECT"}`
	const missingProxy = `{"type":"RuleSet","payload":"rk-webrtc-guard"}`
	for _, tc := range []struct {
		name, configs, rules string
		tun, listed          string
	}{
		{"enabled", `{"mode":"rule","tun":{"enable":true}}`, `{"rules":[` + guard + `]}`, "true", "true"},
		{"off", `{"tun":{"enable":false}}`, `{"rules":[]}`, "false", "false"},
		{"different action", `{}`, `{"rules":[{"type":"RuleSet","payload":"rk-webrtc-guard","proxy":"DIRECT"}]}`, "null", "false"},
		{"missing proxy", `{}`, `{"rules":[` + missingProxy + `]}`, "null", "null"},
		{"null proxy", `{}`, `{"rules":[{"type":"RuleSet","payload":"rk-webrtc-guard","proxy":null}]}`, "null", "null"},
		{"empty proxy", `{}`, `{"rules":[{"type":"RuleSet","payload":"rk-webrtc-guard","proxy":""}]}`, "null", "null"},
		{"missing before reject", `{}`, `{"rules":[` + missingProxy + `,` + guard + `]}`, "null", "true"},
		{"missing after reject", `{}`, `{"rules":[` + guard + `,` + missingProxy + `]}`, "null", "true"},
		{"different type", `{"tun":{}}`, `{"rules":[{"type":"Domain","payload":"rk-webrtc-guard","proxy":"REJECT"}]}`, "null", "false"},
		{"unknown", `{"tun":{"enable":null}}`, `{"rules":null}`, "null", "null"},
		{"unavailable", "", "", "null", "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := map[string]string{"/version": "{}", "/configs": tc.configs, "/rules": tc.rules}[r.URL.Path]
				if body == "" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()
			got, err := New(srv.URL, "").Inspect(context.Background())
			if err != nil || !got.Reachable {
				t.Fatal("partial status lost")
			}
			data, err := json.Marshal(got)
			var fields map[string]json.RawMessage
			if err != nil || json.Unmarshal(data, &fields) != nil {
				t.Fatal("invalid status JSON")
			}
			for value, want := range map[string]string{"tun_enabled": tc.tun, "webrtc_guard_listed": tc.listed} {
				if string(fields[value]) != want {
					t.Errorf("unexpected %s, want %s", value, want)
				}
			}
		})
	}
}
