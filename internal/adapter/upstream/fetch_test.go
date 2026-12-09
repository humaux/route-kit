package upstream

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/humaux/route-kit/internal/port"
)

func newTestServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.WriteString(w, body); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}))
}

func TestFetchSHA256Match(t *testing.T) {
	body := "example.com\nfull:sub.example.com\n"
	sum := sha256.Sum256([]byte(body))
	goodHash := hex.EncodeToString(sum[:])

	srv := newTestServer(t, body)
	defer srv.Close()

	f := NewWithTransport(&redirectTransport{base: srv.URL})
	entry := port.LockEntry{
		ID:     "test",
		Repo:   "owner/repo",
		Commit: "abc123",
		Path:   "file.txt",
		SHA256: goodHash,
	}
	data, err := f.Fetch(entry)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != body {
		t.Fatalf("body mismatch")
	}
}

func TestFetchSHA256Mismatch(t *testing.T) {
	body := "example.com\n"
	srv := newTestServer(t, body)
	defer srv.Close()

	f := NewWithTransport(&redirectTransport{base: srv.URL})
	entry := port.LockEntry{
		ID:     "test",
		Repo:   "owner/repo",
		Commit: "abc123",
		Path:   "file.txt",
		SHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	}
	_, err := f.Fetch(entry)
	if err == nil {
		t.Fatal("expected error on sha256 mismatch")
	}
	if !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("error should mention sha256 mismatch: %v", err)
	}
	if !strings.Contains(err.Error(), "test") {
		t.Fatalf("error should mention entry id: %v", err)
	}
}

type redirectTransport struct {
	base string
}

func (rt *redirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req2 := req.Clone(req.Context())
	req2.URL.Scheme = "http"
	req2.URL.Host = strings.TrimPrefix(rt.base, "http://")
	req2.URL.Path = "/"
	return http.DefaultTransport.RoundTrip(req2)
}

type redirectTransport struct {
	target string
}

func (r redirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	u, err := url.Parse(r.target)
	if err != nil {
		return nil, err
	}
	req = req.Clone(req.Context())
	req.URL.Scheme = u.Scheme
	req.URL.Host = u.Host
	return http.DefaultTransport.RoundTrip(req)
}

func TestFetchTimesOutOnSilentServer(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-block
	}))
	defer srv.Close()
	defer close(block)

	f := newWithTimeout(200 * time.Millisecond)
	f.Client.Transport = redirectTransport{target: srv.URL}
	_, err := f.Fetch(port.LockEntry{ID: "reject", Repo: "r", Commit: "c", Path: "p", SHA256: "x"})
	if err == nil {
		t.Fatal("Fetch against a silent server returned no error")
	}
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("Fetch error = %v, want a timeout", err)
	}
}
