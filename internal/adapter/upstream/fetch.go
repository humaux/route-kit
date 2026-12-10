package upstream

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/humaux/route-kit/internal/port"
)

const rawBase = "https://raw.githubusercontent.com"

type Fetcher struct {
	Client *http.Client
}

const defaultTimeout = 60 * time.Second

func New() *Fetcher {
	return newWithTimeout(defaultTimeout)
}

func newWithTimeout(d time.Duration) *Fetcher {
	return &Fetcher{Client: &http.Client{Timeout: d}}
}

func NewWithTransport(rt http.RoundTripper) *Fetcher {
	return &Fetcher{Client: &http.Client{Transport: rt}}
}

func (f *Fetcher) Fetch(entry port.LockEntry) ([]byte, error) {
	url := fmt.Sprintf("%s/%s/%s/%s", rawBase, entry.Repo, entry.Commit, entry.Path)
	resp, err := f.Client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("upstream %s: get: %w", entry.ID, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream %s: HTTP %d", entry.ID, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("upstream %s: read: %w", entry.ID, err)
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != entry.SHA256 {
		return nil, fmt.Errorf("upstream %s: sha256 mismatch: want %s got %s", entry.ID, entry.SHA256, got)
	}
	return data, nil
}
