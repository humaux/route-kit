package claudeclean

import (
	"os"
	"path/filepath"
	"testing"
)

func TestJSONEditorRestoreOverwritesExistingTarget(t *testing.T) {
	dir := t.TempDir()
	backup := filepath.Join(dir, "backup.json")
	target := filepath.Join(dir, "target.json")
	original := "{\"userID\":\"u\",\"machineID\":\"m\"}\n"
	if err := os.WriteFile(backup, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("{\"left\":true}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (JSONEditor{}).Restore(backup, target); err != nil {
		t.Fatalf("restore into an existing file must overwrite: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("target = %q, want %q", got, original)
	}
}

func TestJSONEditorRestoreCreatesMissingTarget(t *testing.T) {
	dir := t.TempDir()
	backup := filepath.Join(dir, "backup.json")
	target := filepath.Join(dir, "missing.json")
	if err := os.WriteFile(backup, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (JSONEditor{}).Restore(backup, target); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("target was not created: %v", err)
	}
}

func TestJSONEditorCopyRefusesExistingTarget(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.json")
	dst := filepath.Join(dir, "dst.json")
	for _, p := range []string{src, dst} {
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := (JSONEditor{}).Copy(src, dst); err == nil {
		t.Fatalf("copy must not silently overwrite an existing backup")
	}
}

func TestJSONEditorRestoreReportsMissingSource(t *testing.T) {
	dir := t.TempDir()
	err := (JSONEditor{}).Restore(filepath.Join(dir, "nope.json"), filepath.Join(dir, "t.json"))
	if err == nil {
		t.Fatalf("restore from a missing backup must fail")
	}
}
