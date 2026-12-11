package claudeclean

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/humaux/route-kit/internal/port"
)

const manifestName = "manifest.json"

type BackupStore struct {
	Now func() time.Time
}

func (b BackupStore) Create(root string) (port.ClaudeBackupBatch, error) {
	now := b.time()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return port.ClaudeBackupBatch{}, fmt.Errorf("claudeclean: %s: %w", root, err)
	}
	if err := os.Chmod(root, 0o700); err != nil {
		return port.ClaudeBackupBatch{}, fmt.Errorf("claudeclean: %s: %w", root, err)
	}
	base := now.UTC().Format("20060102T150405Z")
	for i := 0; i < 100; i++ {
		dir := filepath.Join(root, base)
		if i > 0 {
			dir = fmt.Sprintf("%s.%d", dir, i)
		}
		if _, err := os.Lstat(dir); err == nil {
			continue
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			return port.ClaudeBackupBatch{}, fmt.Errorf("claudeclean: %s: %w", dir, err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return port.ClaudeBackupBatch{}, fmt.Errorf("claudeclean: %s: %w", dir, err)
		}
		manifest := port.ClaudeBackupManifest{CreatedAt: now.UTC()}
		if err := b.Save(dir, manifest); err != nil {
			return port.ClaudeBackupBatch{}, err
		}
		return port.ClaudeBackupBatch{Dir: dir, CreatedAt: now.UTC()}, nil
	}
	return port.ClaudeBackupBatch{}, fmt.Errorf("claudeclean: cannot allocate a backup batch under %s", root)
}

func (b BackupStore) List(root string) ([]port.ClaudeBackupBatch, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("claudeclean: %s: %w", root, err)
	}
	var out []port.ClaudeBackupBatch
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		dir := filepath.Join(root, ent.Name())
		manifest, err := b.Load(dir)
		if err != nil {
			continue
		}
		var bytes int64
		for _, item := range manifest.Items {
			bytes += item.Bytes
		}
		created := manifest.CreatedAt
		if created.IsZero() {
			if info, err := ent.Info(); err == nil {
				created = info.ModTime()
			}
		}
		out = append(out, port.ClaudeBackupBatch{Dir: dir, CreatedAt: created, Bytes: bytes})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (b BackupStore) Load(dir string) (port.ClaudeBackupManifest, error) {
	raw, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return port.ClaudeBackupManifest{}, fmt.Errorf("claudeclean: %s: %w", dir, err)
	}
	var manifest port.ClaudeBackupManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return port.ClaudeBackupManifest{}, fmt.Errorf("claudeclean: %s: %w", dir, err)
	}
	return manifest, nil
}

func (b BackupStore) Save(dir string, manifest port.ClaudeBackupManifest) error {
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", dir, err)
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", dir, err)
	}
	return writeAtomic(filepath.Join(dir, manifestName), raw, 0o600)
}

func (b BackupStore) Remove(dir string) error {
	clean := filepath.Clean(dir)
	if clean == "." || clean == string(filepath.Separator) || filepath.Dir(clean) == clean {
		return fmt.Errorf("claudeclean: refusing to remove %s", dir)
	}
	if _, err := os.Stat(filepath.Join(clean, manifestName)); err != nil {
		return fmt.Errorf("claudeclean: %s is not a backup batch: %w", clean, err)
	}
	return os.RemoveAll(clean)
}

func (b BackupStore) time() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}
