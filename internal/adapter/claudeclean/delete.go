package claudeclean

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
)

type Remover struct{}

func (Remover) Delete(ctx context.Context, step claudeclean.Step) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path := step.Resolved
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) && !step.Scratch && !step.LegacyBackup {
			return nil
		}
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	// The user may have spent time reviewing the plan since the scan.
	if step.Scratch && !validScratchDir(path, info) {
		return fmt.Errorf("claudeclean: scratch directory no longer verified")
	}
	if step.LegacyBackup {
		stamp, ok := legacyBatchTime(filepath.Base(path), time.Now())
		if !ok || !isLegacyBackup(path, stamp) {
			return fmt.Errorf("claudeclean: old backup no longer verified")
		}
	}
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	return nil
}
