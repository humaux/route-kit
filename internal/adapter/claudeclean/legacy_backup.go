package claudeclean

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const legacyBatchLayout = "20060102T150405Z"
const legacyManifestName = "manifest.json"

func legacyBatchTime(name string, now time.Time) (time.Time, bool) {
	base, suffix, hasSuffix := strings.Cut(name, ".")
	if hasSuffix {
		n, err := strconv.Atoi(suffix)
		if err != nil || n < 1 || n > 99 || strconv.Itoa(n) != suffix {
			return time.Time{}, false
		}
	}
	stamp, err := time.Parse(legacyBatchLayout, base)
	return stamp, err == nil && stamp.Unix() >= 0 && !stamp.After(now) && stamp.Format(legacyBatchLayout) == base
}

type legacyBackupItem struct {
	Action   string  `json:"action"`
	Path     string  `json:"path"`
	Resolved string  `json:"resolved"`
	Backup   *string `json:"backup"`
	Field    string  `json:"field"`
	Bytes    *int64  `json:"bytes"`
}

func isLegacyBackup(dir string, stamp time.Time) bool {
	root := filepath.Dir(dir)
	info, err := os.Lstat(root)
	if err != nil || info.Mode().Type() != os.ModeDir {
		return false
	}
	parent, err := os.OpenRoot(root)
	if err != nil {
		return false
	}
	defer func() { _ = parent.Close() }()
	name := filepath.Base(dir)
	expectedDir, err := parent.Lstat(name)
	if err != nil || expectedDir.Mode().Type() != os.ModeDir {
		return false
	}
	batch, err := parent.OpenRoot(name)
	if err != nil {
		return false
	}
	defer func() { _ = batch.Close() }()
	openedDir, err := batch.Stat(".")
	if err != nil || !os.SameFile(expectedDir, openedDir) {
		return false
	}
	items, ok := legacyManifestItems(batch, stamp)
	if !ok {
		return false
	}

	// b72dfcd recorded each completed step. Any unrecorded payload makes the
	// batch ambiguous, including an interrupted write before a manifest save.
	payloads := make(map[string]legacyBackupItem)
	for i, item := range items {
		if item.Path == "" || item.Resolved == "" || item.Backup == nil || item.Bytes == nil || *item.Bytes < 0 {
			return false
		}
		switch item.Action {
		case "delete-credential":
			if *item.Backup != "" || item.Field != "" || *item.Bytes != 0 {
				return false
			}
			continue
		case "move":
			if item.Field != "" {
				return false
			}
		case "remove-json-field", "prune-json-object":
			if item.Field == "" {
				return false
			}
		default:
			return false
		}
		payload, ok := legacyPayloadName(name, i+1, item.Resolved, *item.Backup)
		if !ok {
			return false
		}
		payloads[payload] = item
	}
	entries, err := fs.ReadDir(batch.FS(), ".")
	if err != nil || len(entries) != len(payloads)+1 {
		return false
	}
	for _, ent := range entries {
		if ent.Name() == legacyManifestName {
			continue
		}
		item, ok := payloads[ent.Name()]
		if !ok || !validLegacyPayload(batch, ent, item) {
			return false
		}
	}
	currentDir, err := parent.Lstat(name)
	return err == nil && currentDir.Mode().Type() == os.ModeDir && os.SameFile(openedDir, currentDir)
}

func validLegacyPayload(batch *os.Root, ent fs.DirEntry, item legacyBackupItem) bool {
	// Only move recorded a comparable size. JSON steps copied the entire file.
	if ent.Type().IsRegular() {
		info, err := batch.Lstat(ent.Name())
		return err == nil && info.Mode().IsRegular() && (item.Action != "move" || info.Size() == *item.Bytes)
	}
	if ent.Type() != os.ModeDir || item.Action != "move" {
		return false
	}
	remaining := *item.Bytes
	err := fs.WalkDir(batch.FS(), ent.Name(), func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > remaining {
			return fs.ErrInvalid
		}
		remaining -= info.Size()
		return nil
	})
	return err == nil && remaining == 0
}

func legacyManifestItems(batch *os.Root, stamp time.Time) ([]legacyBackupItem, bool) {
	expected, err := batch.Lstat(legacyManifestName)
	if err != nil || !expected.Mode().IsRegular() {
		return nil, false
	}
	f, err := batch.Open(legacyManifestName)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(expected, opened) {
		return nil, false
	}
	var manifest struct {
		CreatedAt    string          `json:"created_at"`
		RetainDays   *int            `json:"retain_days"`
		ProcessCheck *string         `json:"process_check"`
		Items        json.RawMessage `json:"items"`
	}
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&manifest) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF ||
		manifest.RetainDays == nil || manifest.ProcessCheck == nil {
		return nil, false
	}
	created, err := time.Parse(time.RFC3339Nano, manifest.CreatedAt)
	if err != nil || !strings.HasSuffix(manifest.CreatedAt, "Z") || !created.Truncate(time.Second).Equal(stamp) {
		return nil, false
	}
	var items []legacyBackupItem
	if err := json.Unmarshal(manifest.Items, &items); err != nil {
		return nil, false
	}
	// BackupStore.Create wrote the zero-value metadata with items:null.
	if items == nil {
		return nil, *manifest.RetainDays == 0 && *manifest.ProcessCheck == ""
	}
	switch *manifest.ProcessCheck {
	case "ps", "lsof", "ps+lsof", "skipped":
		return items, *manifest.RetainDays >= 1
	default:
		return nil, false
	}
}

func legacyPayloadName(batch string, index int, resolved, backup string) (string, bool) {
	// Old batches may have been moved or copied from a different OS. Interpret
	// paths as labels only, using the original writer's numbered basename.
	for _, sep := range []string{"/", "\\"} {
		src := strings.ReplaceAll(resolved, sep, "/")
		dst := strings.ReplaceAll(backup, sep, "/")
		name := fmt.Sprintf("%04d-%s", index, path.Base(src))
		if path.Base(dst) == name && path.Base(path.Dir(dst)) == batch {
			return name, true
		}
	}
	return "", false
}
