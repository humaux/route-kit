package claudeclean

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type JSONEditor struct{}

func (JSONEditor) Copy(path, dst string) error {
	return copyFile(path, dst)
}

func (JSONEditor) Restore(src, dst string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", src, err)
	}
	perm := os.FileMode(0o600)
	if info, err := os.Stat(dst); err == nil {
		perm = info.Mode().Perm()
	}
	return writeAtomic(dst, raw, perm)
}

func (JSONEditor) RemoveFields(path string, fields []string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	for _, f := range fields {
		delete(obj, f)
	}
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	out = append(out, '\n')
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	return writeAtomic(path, out, info.Mode().Perm())
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".route-kit-*")
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", filepath.Dir(path), err)
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("claudeclean: %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("claudeclean: %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", name, err)
	}
	if err := os.Chmod(name, perm); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", name, err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	return nil
}
