package claudeclean

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	PathsFile     = "claude-paths.json"
	ProtectedFile = "claude-protected.json"
	DomainsFile   = "claude-browser-domains.json"
)

type PathEntry struct {
	Platform       string   `json:"platform"`
	Layer          string   `json:"layer"`
	Kind           string   `json:"kind"`
	Path           string   `json:"path"`
	Root           string   `json:"root"`
	Field          string   `json:"field"`
	KeepSubfields  []string `json:"keep_subfields"`
	KnownSubfields []string `json:"known_subfields"`
	Reason         string   `json:"reason"`
	Source         string   `json:"source"`
	Verified       string   `json:"verified"`
	SettingsURL    string   `json:"settings_url"`
	MenuPath       string   `json:"menu_path"`
}

type ProtectedEntry struct {
	Platform string `json:"platform"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Reason   string `json:"reason"`
	Source   string `json:"source"`
	Verified string `json:"verified"`
}

type DomainEntry struct {
	Value    string `json:"value"`
	Reason   string `json:"reason"`
	Source   string `json:"source"`
	Verified string `json:"verified"`
}

type Data struct {
	Paths     []PathEntry
	Protected []ProtectedEntry
	Domains   []DomainEntry
}

func LoadData(dir string) (Data, error) {
	var d Data
	if err := decodeFile(filepath.Join(dir, PathsFile), &d.Paths); err != nil {
		return Data{}, err
	}
	if err := decodeFile(filepath.Join(dir, ProtectedFile), &d.Protected); err != nil {
		return Data{}, err
	}
	if err := decodeFile(filepath.Join(dir, DomainsFile), &d.Domains); err != nil {
		return Data{}, err
	}
	if len(d.Paths) == 0 {
		return Data{}, fmt.Errorf("claudeclean: %s has no entries", PathsFile)
	}
	if len(d.Protected) == 0 {
		return Data{}, fmt.Errorf("claudeclean: %s has no entries", ProtectedFile)
	}
	return d, nil
}

func decodeFile(path string, out any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("claudeclean: read %s: %w", path, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("claudeclean: parse %s: %w", path, err)
	}
	return nil
}
