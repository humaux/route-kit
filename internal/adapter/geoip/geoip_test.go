package geoip

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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

	c := &Client{
		HTTPClient: ipwho.Client(),
		IPWhoURL:   ipwho.URL,
		IPAPIURL:   ipapi.URL,
	}
	got, err := c.Lookup(context.Background())
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d observations, want 2", len(got))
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
