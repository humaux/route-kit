package netprobe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckDNSDetectsFakeIP(t *testing.T) {
	c := &Client{
		LookupHost: func(_ context.Context, _ string) ([]string, error) {
			return []string{"198.18.0.10"}, nil
		},
	}
	got := c.CheckDNS(context.Background(), "statsig.anthropic.com")
	if !got.FakeIP || len(got.Addresses) != 1 || got.Error != "" {
		t.Fatalf("expected fake-ip detection, got %+v", got)
	}

	c2 := &Client{
		LookupHost: func(_ context.Context, _ string) ([]string, error) {
			return []string{"198.51.100.5"}, nil
		},
	}
	got2 := c2.CheckDNS(context.Background(), "example.com")
	if got2.FakeIP || got2.Error != "" {
		t.Fatalf("expected non-fake-ip, got %+v", got2)
	}
}

func TestCheckIPv6(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("2001:db8:abcd:1234::1"))
	}))
	defer srv.Close()

	c := &Client{
		HTTPClient: srv.Client(),
		IPv6URL:    srv.URL,
	}
	got := c.CheckIPv6(context.Background())
	if !got.Reachable || got.Prefix != "2001:db8:abcd::/48" || got.IP != "2001:db8:abcd:1234::1" {
		t.Fatalf("unexpected ipv6 check: %+v", got)
	}
}

func TestMalformedProxyDoesNotEchoInput(t *testing.T) {
	_, err := New("http://sample-user:sample-pass@proxy.example.invalid:%zz")
	if err == nil || err.Error() != "invalid --proxy URL" {
		t.Fatal("malformed proxy must produce a fixed error without the supplied URL")
	}
}
