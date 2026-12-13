package netprobe

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/humaux/route-kit/internal/adapter/geoip"
	"github.com/humaux/route-kit/internal/port"
)

const DefaultIPv6URL = "https://api6.ipify.org"

var fakeIPPrefix = netip.MustParsePrefix("198.18.0.0/15")

type Client struct {
	HTTPClient *http.Client
	IPv6URL    string
	LookupHost func(ctx context.Context, host string) ([]string, error)
}

func New(proxyURL string) (*Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxyURL != "" {
		u, err := url.Parse(proxyURL)
		if err != nil {
			return nil, errors.New("invalid --proxy URL")
		}
		transport.Proxy = http.ProxyURL(u)
	}
	return &Client{
		HTTPClient: &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
		},
		IPv6URL:    DefaultIPv6URL,
		LookupHost: net.DefaultResolver.LookupHost,
	}, nil
}

func (c *Client) CheckDNS(ctx context.Context, host string) port.DNSCheck {
	lookup := c.LookupHost
	if lookup == nil {
		lookup = net.DefaultResolver.LookupHost
	}
	addrs, err := lookup(ctx, host)
	if err != nil {
		return port.DNSCheck{Host: host, Error: err.Error()}
	}
	fake := false
	for _, a := range addrs {
		if addr, err := netip.ParseAddr(a); err == nil && fakeIPPrefix.Contains(addr) {
			fake = true
		}
	}
	return port.DNSCheck{
		Host:      host,
		Addresses: addrs,
		FakeIP:    fake,
	}
}

func (c *Client) CheckIPv6(ctx context.Context) port.IPv6Check {
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	endpoint := c.IPv6URL
	if endpoint == "" {
		endpoint = DefaultIPv6URL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return port.IPv6Check{Error: err.Error()}
	}
	req.Header.Set("User-Agent", "route-kit")
	resp, err := httpClient.Do(req)
	if err != nil {
		return port.IPv6Check{Reachable: false, Error: err.Error()}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return port.IPv6Check{Reachable: false, Error: resp.Status}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	if err != nil {
		return port.IPv6Check{Reachable: false, Error: err.Error()}
	}
	rawIP := strings.TrimSpace(string(body))
	addr, err := netip.ParseAddr(rawIP)
	if err != nil || !addr.Is6() {
		return port.IPv6Check{Reachable: false, Error: "non-ipv6 response"}
	}
	return port.IPv6Check{
		Reachable: true,
		IP:        rawIP,
		Prefix:    geoip.RedactIP(rawIP),
	}
}
