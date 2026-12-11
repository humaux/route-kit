package claudeclean

import (
	"bytes"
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
	return writeObject(path, obj)
}

func (JSONEditor) PruneObject(path, field string, keep []string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	parent, ok := obj[field]
	if !ok {
		return nil
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(parent, &entries); err != nil {
		return fmt.Errorf("claudeclean: %s: %s is not a JSON object: %w", path, field, err)
	}
	allowed := make(map[string]struct{}, len(keep))
	for _, k := range keep {
		allowed[k] = struct{}{}
	}
	pruned := make(map[string]json.RawMessage, len(entries))
	for name, entry := range entries {
		var sub map[string]json.RawMessage
		if err := json.Unmarshal(entry, &sub); err != nil {
			continue
		}
		kept := make(map[string]json.RawMessage, len(allowed))
		empty := true
		for k, v := range sub {
			if _, ok := allowed[k]; !ok {
				continue
			}
			kept[k] = v
			if !emptyJSONValue(v) {
				empty = false
			}
		}
		if empty {
			continue
		}
		next, err := json.Marshal(kept)
		if err != nil {
			return fmt.Errorf("claudeclean: %s: %s: %w", path, name, err)
		}
		pruned[name] = next
	}
	out, err := json.Marshal(pruned)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %s: %w", path, field, err)
	}
	obj[field] = out
	return writeObject(path, obj)
}

func writeObject(path string, obj map[string]json.RawMessage) error {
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

func emptyJSONValue(raw json.RawMessage) bool {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return false
	}
	switch compact.String() {
	case "null", "{}", "[]", `""`:
		return true
	}
	return false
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
