package claudeclean

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCredentialFileDeleteRemovesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".credentials.json")
	if err := os.WriteFile(path, []byte(`{"token":"secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (CredentialFileStore{}).Delete(path); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("credential file still exists: %v", err)
	}
}

func TestCredentialFileDeleteToleratesMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".credentials.json")
	if err := (CredentialFileStore{}).Delete(path); err != nil {
		t.Fatalf("deleting a missing credential file must not fail: %v", err)
	}
}
