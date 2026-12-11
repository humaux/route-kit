package claudeclean

import (
	"encoding/json"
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

func TestJSONEditorPrunesAnObject(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".claude.json")
	body := `{
  "theme": "dark",
  "projects": {
    "/work/a": {
      "mcpServers": {"demo": {"command": "demo"}},
      "allowedTools": ["Bash"],
      "lastCost": 12
    },
    "/work/b": {
      "mcpServers": {},
      "lastCost": 3
    },
    "/work/c": {
      "enabledMcpServers": ["computer-use"],
      "hasTrustDialogAccepted": true,
      "lastSessionId": "s1"
    },
    "/work/d": {
      "lastCost": 1
    }
  }
}
`
	if err := os.WriteFile(target, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	keep := []string{"mcpServers", "enabledMcpServers", "disabledMcpServers", "enabledMcpjsonServers", "disabledMcpjsonServers", "mcpContextUris"}
	if err := (JSONEditor{}).PruneObject(target, "projects", keep); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Theme    string                            `json:"theme"`
		Projects map[string]map[string]interface{} `json:"projects"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("result is not valid JSON: %v", err)
	}
	if got.Theme != "dark" {
		t.Fatalf("pruning one object changed theme: %q", got.Theme)
	}
	if len(got.Projects) != 2 {
		t.Fatalf("projects = %v, want the two entries that keep an MCP subkey", got.Projects)
	}
	a, ok := got.Projects["/work/a"]
	if !ok {
		t.Fatalf("the project with mcpServers was dropped")
	}
	if len(a) != 1 || a["mcpServers"] == nil {
		t.Fatalf("project a = %v, want only mcpServers", a)
	}
	c, ok := got.Projects["/work/c"]
	if !ok {
		t.Fatalf("the project with enabledMcpServers was dropped")
	}
	if len(c) != 1 || c["enabledMcpServers"] == nil {
		t.Fatalf("project c = %v, want only enabledMcpServers", c)
	}
	for _, name := range []string{"/work/b", "/work/d"} {
		if _, ok := got.Projects[name]; ok {
			t.Fatalf("%s survived although none of its kept subkeys is non-empty", name)
		}
	}
}

func TestJSONEditorPruneObjectLeavesAMissingParentAlone(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".claude.json")
	body := "{\"theme\":\"dark\"}\n"
	if err := os.WriteFile(target, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (JSONEditor{}).PruneObject(target, "projects", []string{"mcpServers"}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != body {
		t.Fatalf("target = %q, want it untouched", raw)
	}
}
