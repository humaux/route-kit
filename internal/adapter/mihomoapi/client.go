package mihomoapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/humaux/route-kit/internal/port"
)

const DefaultBaseURL = "http://127.0.0.1:9090"

type Client struct {
	BaseURL    string
	Secret     string
	HTTPClient *http.Client
}

func New(baseURL string, secret string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Secret:  secret,
		HTTPClient: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

func (c *Client) Inspect(ctx context.Context) (port.MihomoStatus, error) {
	var ver struct {
		Version string `json:"version"`
	}
	if err := c.getJSON(ctx, "/version", &ver); err != nil {
		return port.MihomoStatus{Reachable: false}, err
	}
	status := port.MihomoStatus{
		Reachable: true,
		Version:   ver.Version,
	}
	var cfg struct {
		Mode string `json:"mode"`
		Tun  struct {
			Enable *bool `json:"enable"`
		} `json:"tun"`
	}
	if err := c.getJSON(ctx, "/configs", &cfg); err == nil {
		status.Mode = cfg.Mode
		status.TUNEnabled = cfg.Tun.Enable
	}
	var proxies struct {
		Proxies map[string]json.RawMessage `json:"proxies"`
	}
	if err := c.getJSON(ctx, "/proxies", &proxies); err == nil {
		status.ProxyCount = len(proxies.Proxies)
	}
	var rules struct {
		Rules []struct {
			Type    string `json:"type"`
			Payload string `json:"payload"`
			Proxy   string `json:"proxy"`
		} `json:"rules"`
	}
	if err := c.getJSON(ctx, "/rules", &rules); err == nil {
		status.RuleCount = len(rules.Rules)
		guardListed := false
		guardIncomplete := rules.Rules == nil
		aiBlockIdx := -1
		aiIdx := -1
		for i, r := range rules.Rules {
			if r.Type == "RuleSet" && r.Payload == "rk-webrtc-guard" {
				switch r.Proxy {
				case "REJECT":
					guardListed = true
				case "":
					guardIncomplete = true
				}
			}
			if r.Payload == "rk-ai-block" && aiBlockIdx == -1 {
				aiBlockIdx = i
			}
			if r.Payload == "rk-ai" && aiIdx == -1 {
				aiIdx = i
			}
		}
		// A listed rule does not prove a packet reached it.
		if guardListed || !guardIncomplete {
			status.WebRTCGuardListed = &guardListed
		}
		status.AIBlockPresent = aiBlockIdx >= 0
		status.AIBlockBeforeAI = aiBlockIdx >= 0 && aiIdx >= 0 && aiBlockIdx < aiIdx
	}
	return status, nil
}

func (c *Client) getJSON(ctx context.Context, path string, dst any) error {
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mihomoapi %s: status %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}
