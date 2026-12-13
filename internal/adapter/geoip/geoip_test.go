package geoip

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/humaux/route-kit/internal/domain/posture"
)

func TestRedactIP(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "198.51.100.42", want: "198.51.100.0/24"},
		{in: "2001:db8:abcd:1234::1", want: "2001:db8:abcd::/48"},
		{in: "not-an-ip", want: ""},
	}
	for _, tc := range cases {
		if got := RedactIP(tc.in); got != tc.want {
			t.Fatalf("RedactIP(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLookupDualSource(t *testing.T) {
	ipwho := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"ip":"198.51.100.42","country_code":"US","connection":{"asn":64512},"timezone":{"id":"America/Los_Angeles"}}`))
	}))
	defer ipwho.Close()

	ipapi := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ip":"198.51.100.42","country_code":"US","asn":"AS64512","timezone":"America/Los_Angeles"}`))
	}))
	defer ipapi.Close()

	ipinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ip":"198.51.100.42","country":"US","org":"AS64512 Example Org","timezone":"America/Los_Angeles"}`))
	}))
	defer ipinfo.Close()

	c := &Client{
		HTTPClient: ipwho.Client(),
		IPWhoURL:   ipwho.URL,
		IPAPIURL:   ipapi.URL,
		IPInfoURL:  ipinfo.URL,
	}
	got, err := c.Lookup(context.Background())
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d observations, want 3", len(got))
	}
	for _, obs := range got {
		if obs.Prefix != "198.51.100.0/24" {
			t.Fatalf("%s prefix = %q, want 198.51.100.0/24", obs.Source, obs.Prefix)
		}
		if obs.Timezone != "America/Los_Angeles" {
			t.Fatalf("%s timezone = %q, want America/Los_Angeles", obs.Source, obs.Timezone)
		}
		if obs.ASN != "AS64512" {
			t.Fatalf("%s asn = %q, want AS64512", obs.Source, obs.ASN)
		}
	}
}

func TestLookupToleratesOneRateLimitedSource(t *testing.T) {
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}))
	defer limited.Close()

	ipapi := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ip":"198.51.100.42","country_code":"US","asn":"AS64512","timezone":"America/Los_Angeles"}`))
	}))
	defer ipapi.Close()

	ipinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ip":"198.51.100.42","country":"US","org":"AS64512 Example Org","timezone":"America/Los_Angeles"}`))
	}))
	defer ipinfo.Close()

	c := &Client{
		HTTPClient: limited.Client(),
		IPWhoURL:   limited.URL,
		IPAPIURL:   ipapi.URL,
		IPInfoURL:  ipinfo.URL,
	}
	got, err := c.Lookup(context.Background())
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d observations, want 2 after one 429", len(got))
	}
	zones := make([]string, 0, len(got))
	for _, obs := range got {
		zones = append(zones, obs.Timezone)
	}
	plan, err := posture.NewPlan(posture.Observation{EgressZones: zones, SystemZone: "America/Los_Angeles"})
	if err != nil {
		t.Fatalf("NewPlan with two agreeing sources: %v", err)
	}
	if plan.Target != "America/Los_Angeles" {
		t.Fatalf("plan target = %q, want America/Los_Angeles", plan.Target)
	}
}

func TestLookupThreeSourcesConflictIsReported(t *testing.T) {
	ipwho := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"ip":"198.51.100.42","country_code":"US","connection":{"asn":64512},"timezone":{"id":"America/Los_Angeles"}}`))
	}))
	defer ipwho.Close()

	ipapi := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ip":"198.51.100.42","country_code":"US","asn":"AS64512","timezone":"America/Los_Angeles"}`))
	}))
	defer ipapi.Close()

	ipinfo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ip":"198.51.100.42","country":"US","org":"AS64512 Example Org","timezone":"America/New_York"}`))
	}))
	defer ipinfo.Close()

	c := &Client{
		HTTPClient: ipwho.Client(),
		IPWhoURL:   ipwho.URL,
		IPAPIURL:   ipapi.URL,
		IPInfoURL:  ipinfo.URL,
	}
	got, err := c.Lookup(context.Background())
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d observations, want 3", len(got))
	}
	zones := make([]string, 0, len(got))
	for _, obs := range got {
		zones = append(zones, obs.Timezone)
	}
	_, err = posture.NewPlan(posture.Observation{EgressZones: zones, SystemZone: "America/Los_Angeles"})
	if !errors.Is(err, posture.ErrEgressConflict) {
		t.Fatalf("NewPlan error = %v, want ErrEgressConflict", err)
	}
}

func TestMalformedProxyDoesNotEchoInput(t *testing.T) {
	_, err := New("http://sample-user:sample-pass@proxy.example.invalid:%zz")
	if err == nil || err.Error() != "invalid --proxy URL" {
		t.Fatal("malformed proxy must produce a fixed error without the supplied URL")
	}
}
