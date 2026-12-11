package claudeclean

import (
	"context"
	"fmt"
	"os"
)

type Remover struct{}

func (Remover) Delete(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", path, err)
	}
	return nil
}
