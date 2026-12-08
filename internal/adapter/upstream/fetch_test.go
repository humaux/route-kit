package upstream

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
