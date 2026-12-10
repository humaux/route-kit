package geoip

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/humaux/route-kit/internal/port"
)

const (
	DefaultIPWhoURL  = "https://ipwho.is/"
	DefaultIPAPIURL  = "https://ipapi.co/json/"
	DefaultIPInfoURL = "https://ipinfo.io/json"
)

type Client struct {
	HTTPClient *http.Client
	IPWhoURL   string
	IPAPIURL   string
	IPInfoURL  string
}

func New(proxyURL string) (*Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxyURL != "" {
		u, err := url.Parse(proxyURL)
		if err != nil {
			return nil, fmt.Errorf("geoip: invalid proxy url: %w", err)
		}
		transport.Proxy = http.ProxyURL(u)
	}
	return &Client{
		HTTPClient: &http.Client{
			Timeout:   15 * time.Second,
			Transport: transport,
		},
		IPWhoURL:  DefaultIPWhoURL,
		IPAPIURL:  DefaultIPAPIURL,
		IPInfoURL: DefaultIPInfoURL,
	}, nil
}

func (c *Client) Lookup(ctx context.Context) ([]port.EgressObservation, error) {
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	ipwhoURL := c.IPWhoURL
	if ipwhoURL == "" {
		ipwhoURL = DefaultIPWhoURL
	}
	ipapiURL := c.IPAPIURL
	if ipapiURL == "" {
		ipapiURL = DefaultIPAPIURL
	}
	ipinfoURL := c.IPInfoURL
	if ipinfoURL == "" {
		ipinfoURL = DefaultIPInfoURL
	}
	var out []port.EgressObservation
	if obs, err := fetchIPWho(ctx, httpClient, ipwhoURL); err == nil {
		out = append(out, obs)
	}
	if obs, err := fetchIPAPI(ctx, httpClient, ipapiURL); err == nil {
		out = append(out, obs)
	}
	if obs, err := fetchIPInfo(ctx, httpClient, ipinfoURL); err == nil {
		out = append(out, obs)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("geoip: all sources failed")
	}
	return out, nil
}

func RedactIP(raw string) string {
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return ""
	}
	bits := 24
	if addr.Is6() {
		bits = 48
	}
	prefix, err := addr.Prefix(bits)
	if err != nil {
		return ""
	}
	return prefix.String()
}

type ipwhoResponse struct {
	Success     bool   `json:"success"`
	IP          string `json:"ip"`
	CountryCode string `json:"country_code"`
	Connection  struct {
		ASN int `json:"asn"`
	} `json:"connection"`
	Timezone struct {
		ID string `json:"id"`
	} `json:"timezone"`
}

func fetchIPWho(ctx context.Context, client *http.Client, endpoint string) (port.EgressObservation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return port.EgressObservation{}, err
	}
	req.Header.Set("User-Agent", "route-kit")
	resp, err := client.Do(req)
	if err != nil {
		return port.EgressObservation{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return port.EgressObservation{}, fmt.Errorf("ipwho.is: status %d", resp.StatusCode)
	}
	var body ipwhoResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return port.EgressObservation{}, err
	}
	if !body.Success || body.IP == "" {
		return port.EgressObservation{}, fmt.Errorf("ipwho.is: unsuccessful response")
	}
	asn := ""
	if body.Connection.ASN > 0 {
		asn = "AS" + strconv.Itoa(body.Connection.ASN)
	}
	return port.EgressObservation{
		Source:   "ipwho.is",
		IP:       body.IP,
		Prefix:   RedactIP(body.IP),
		ASN:      asn,
		Country:  body.CountryCode,
		Timezone: body.Timezone.ID,
	}, nil
}

type ipapiResponse struct {
	IP          string `json:"ip"`
	CountryCode string `json:"country_code"`
	ASN         string `json:"asn"`
	Timezone    string `json:"timezone"`
}

func fetchIPAPI(ctx context.Context, client *http.Client, endpoint string) (port.EgressObservation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return port.EgressObservation{}, err
	}
	req.Header.Set("User-Agent", "route-kit")
	resp, err := client.Do(req)
	if err != nil {
		return port.EgressObservation{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return port.EgressObservation{}, fmt.Errorf("ipapi.co: status %d", resp.StatusCode)
	}
	var body ipapiResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return port.EgressObservation{}, err
	}
	if body.IP == "" {
		return port.EgressObservation{}, fmt.Errorf("ipapi.co: empty ip")
	}
	return port.EgressObservation{
		Source:   "ipapi.co",
		IP:       body.IP,
		Prefix:   RedactIP(body.IP),
		ASN:      body.ASN,
		Country:  body.CountryCode,
		Timezone: body.Timezone,
	}, nil
}

type ipinfoResponse struct {
	IP       string `json:"ip"`
	Country  string `json:"country"`
	Org      string `json:"org"`
	Timezone string `json:"timezone"`
}

func asnFromOrg(org string) string {
	if !strings.HasPrefix(org, "AS") {
		return ""
	}
	if i := strings.IndexByte(org, ' '); i > 0 {
		return org[:i]
	}
	return org
}

func fetchIPInfo(ctx context.Context, client *http.Client, endpoint string) (port.EgressObservation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return port.EgressObservation{}, err
	}
	req.Header.Set("User-Agent", "route-kit")
	resp, err := client.Do(req)
	if err != nil {
		return port.EgressObservation{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return port.EgressObservation{}, fmt.Errorf("ipinfo.io: status %d", resp.StatusCode)
	}
	var body ipinfoResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return port.EgressObservation{}, err
	}
	if body.IP == "" {
		return port.EgressObservation{}, fmt.Errorf("ipinfo.io: empty ip")
	}
	return port.EgressObservation{
		Source:   "ipinfo.io",
		IP:       body.IP,
		Prefix:   RedactIP(body.IP),
		ASN:      asnFromOrg(body.Org),
		Country:  body.Country,
		Timezone: body.Timezone,
	}, nil
}
