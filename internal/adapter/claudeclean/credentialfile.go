package claudeclean

import (
	"errors"
	"fmt"
	"os"
)

type CredentialFileStore struct{}

func (CredentialFileStore) Delete(path string) error {
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("claudeclean: delete credential file %s: %w", path, err)
	}
	return nil
}
